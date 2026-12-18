// Package settings keeps a reader's decoding settings (which decoder reads their page photos,
// and their own OpenAI key, sealed) and runs server-side decoding with them.
package settings

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/decode"
	"github.com/cholnhial/penqalam/internal/httpx"
	"github.com/cholnhial/penqalam/internal/secret"
)

// Device is the on-device decoder (Tesseract, in the web app).
const Device = "device"

// MaxPhoto caps a page photo sent for decoding (the JPEG, before base64). Base64 makes it a
// third bigger, which keeps the request under nginx's 2 MB client_max_body_size: the deploy
// installs the nginx block only once, so the live limits are the ones it already has. The
// app sends 2200 px at JPEG quality 0.85 (usually 300–800 KB) and steps down when it's bigger.
const MaxPhoto = 1_400_000

// KeyChecker checks a reader's key and lists the offered models it can use.
type KeyChecker interface {
	CheckKey(ctx context.Context, key string) ([]string, error)
}

type Service struct {
	store    store
	box      *secret.Box
	decoders decode.Registry
	keys     KeyChecker
	auth     *auth.Service
	limits   *httpx.Limiter
	now      func() time.Time

	mu     sync.Mutex
	models map[int64]cachedModels // per reader: models their key can use
}

type cachedModels struct {
	list []string
	at   time.Time
}

func New(db *sql.DB, box *secret.Box, decoders decode.Registry, keys KeyChecker, authSvc *auth.Service) *Service {
	return &Service{
		store: store{db: db}, box: box, decoders: decoders, keys: keys, auth: authSvc,
		limits: httpx.NewLimiter(), now: time.Now, models: map[int64]cachedModels{},
	}
}

func (s *Service) Routes(mux *http.ServeMux) {
	user := s.auth.RequireUser
	write := func(h http.HandlerFunc) http.HandlerFunc { return httpx.Guard(s.auth.Origin(), user(h)) }
	// base64 makes the photo a third bigger; the rest of the JSON is tiny.
	photo := func(h http.HandlerFunc) http.HandlerFunc {
		return httpx.GuardLimit(s.auth.Origin(), MaxPhoto*4/3+4096, user(h))
	}
	mux.HandleFunc("GET /api/settings/decoding", user(s.handleGet))
	mux.HandleFunc("PUT /api/settings/decoding", write(s.handlePut))
	mux.HandleFunc("DELETE /api/settings/openai-key", write(s.handleDeleteKey))
	mux.HandleFunc("POST /api/decode", photo(s.handleDecode))
}

// RunCleanup forgets idle rate-limit buckets until ctx ends.
func (s *Service) RunCleanup(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.limits.Prune(s.now().Add(-time.Hour))
		}
	}
}

// view is what the app sees. The key itself is never sent back.
type view struct {
	Decoder string     `json:"decoder"`
	OpenAI  openAIView `json:"openai"`
	Models  []string   `json:"models"`
	Default string     `json:"defaultModel"`
}

type openAIView struct {
	HasKey bool   `json:"hasKey"`
	Hint   string `json:"hint,omitempty"`
	Model  string `json:"model"`
	// KeyLost: a key is stored but can't be opened (the database was restored without its
	// secret.key); the reader has to enter it again.
	KeyLost bool `json:"keyLost,omitempty"`
}

func keyContext(userID int64) string { return fmt.Sprintf("openai|%d", userID) }

// key opens the reader's stored key: "" when there is none.
func (s *Service) key(userID int64, row *row) (string, error) {
	if row == nil || len(row.openaiKey) == 0 {
		return "", nil
	}
	plain, err := s.box.Open(row.openaiKey, keyContext(userID))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Service) view(ctx context.Context, userID int64, row *row) view {
	v := view{Decoder: Device, Default: decode.DefaultModel, OpenAI: openAIView{Model: decode.DefaultModel}, Models: []string{}}
	if row == nil {
		return v
	}
	v.Decoder = row.decoder
	if row.openaiModel != "" {
		v.OpenAI.Model = row.openaiModel
	}
	key, err := s.key(userID, row)
	switch {
	case errors.Is(err, secret.ErrOpen):
		v.OpenAI.KeyLost = true
		v.Decoder = Device
	case key != "":
		v.OpenAI.HasKey = true
		v.OpenAI.Hint = row.openaiKeyHint
		v.Models = s.modelsFor(ctx, userID, key)
	}
	if !v.OpenAI.HasKey && v.Decoder != Device {
		v.Decoder = Device
	}
	return v
}

// modelsFor lists the models the reader's key can use to read a page, cached for an hour. When
// OpenAI can't be asked, the fallback list is offered.
func (s *Service) modelsFor(ctx context.Context, userID int64, key string) []string {
	s.mu.Lock()
	c, ok := s.models[userID]
	s.mu.Unlock()
	if ok && s.now().Sub(c.at) < time.Hour {
		return c.list
	}
	list, err := s.keys.CheckKey(ctx, key)
	if err != nil || len(list) == 0 {
		return decode.Fallback
	}
	s.remember(userID, list)
	return list
}

func (s *Service) remember(userID int64, list []string) {
	s.mu.Lock()
	s.models[userID] = cachedModels{list: list, at: s.now()}
	s.mu.Unlock()
}

// allowed lists the models a reader may choose: those their key can use, or only the default
// while they have no key that opens.
func (s *Service) allowed(ctx context.Context, userID int64, next row) []string {
	if len(next.openaiKey) == 0 {
		return []string{decode.DefaultModel}
	}
	key, err := s.key(userID, &next)
	if err != nil || key == "" {
		return []string{decode.DefaultModel}
	}
	return s.modelsFor(ctx, userID, key)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	row, err := s.store.get(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, "settings: get", err)
		return
	}
	httpx.JSON(w, http.StatusOK, s.view(r.Context(), u.ID, row))
}

type putRequest struct {
	Decoder *string `json:"decoder"`
	Model   *string `json:"model"`
	Key     *string `json:"key"`
}

func (s *Service) handlePut(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in putRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	row, err := s.store.get(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, "settings: get", err)
		return
	}
	next := row.orDefault()

	if in.Key != nil {
		if !s.limits.Allow(fmt.Sprintf("key|%d", u.ID), time.Minute, 5, s.now()) {
			httpx.TooMany(w)
			return
		}
		key := strings.TrimSpace(*in.Key)
		if len(key) < 20 || len(key) > 400 || strings.ContainsAny(key, " \t\r\n") {
			httpx.Error(w, http.StatusBadRequest, "openai_key_invalid", "That doesn't look like an OpenAI key. It starts with “sk-”.")
			return
		}
		models, err := s.keys.CheckKey(r.Context(), key)
		switch {
		case errors.Is(err, decode.ErrKeyInvalid):
			httpx.Error(w, http.StatusBadRequest, "openai_key_invalid", "OpenAI didn't accept that key. Check it and try again.")
			return
		case err != nil:
			log.Printf("settings: checking a key: %v", err)
			httpx.Error(w, http.StatusBadGateway, "openai_unreachable", "Couldn't reach OpenAI to check the key. Try again in a moment.")
			return
		case len(models) == 0:
			httpx.Error(w, http.StatusBadRequest, "openai_no_models", "That key can't use any of the models Penqalam reads pages with.")
			return
		}
		sealed, err := s.box.Seal([]byte(key), keyContext(u.ID))
		if err != nil {
			httpx.Internal(w, "settings: seal", err)
			return
		}
		next.openaiKey = sealed
		next.openaiKeyHint = key[len(key)-4:]
		s.remember(u.ID, models)
		if !slices.Contains(models, next.openaiModel) {
			next.openaiModel = models[0]
		}
		if in.Decoder == nil {
			next.decoder = "openai" // a new key means they want it used
		}
	}
	if in.Model != nil {
		if !slices.Contains(s.allowed(r.Context(), u.ID, next), *in.Model) {
			httpx.Error(w, http.StatusBadRequest, "bad_model", "Choose one of the listed models.")
			return
		}
		next.openaiModel = *in.Model
	}
	if in.Decoder != nil {
		d := *in.Decoder
		if d != Device && s.decoders[d] == nil {
			httpx.Error(w, http.StatusBadRequest, "bad_decoder", "Choose how pages are read.")
			return
		}
		if d == "openai" && len(next.openaiKey) == 0 {
			httpx.Error(w, http.StatusBadRequest, "no_openai_key", "Add your OpenAI key first.")
			return
		}
		next.decoder = d
	}
	next.updatedAt = s.now().Unix()
	if err := s.store.put(r.Context(), u.ID, next); err != nil {
		httpx.Internal(w, "settings: put", err)
		return
	}
	httpx.JSON(w, http.StatusOK, s.view(r.Context(), u.ID, &next))
}

func (s *Service) handleDeleteKey(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	row, err := s.store.get(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, "settings: get", err)
		return
	}
	next := row.orDefault()
	next.openaiKey = nil
	next.openaiKeyHint = ""
	next.decoder = Device
	next.updatedAt = s.now().Unix()
	if err := s.store.put(r.Context(), u.ID, next); err != nil {
		httpx.Internal(w, "settings: put", err)
		return
	}
	s.mu.Lock()
	delete(s.models, u.ID)
	s.mu.Unlock()
	httpx.JSON(w, http.StatusOK, s.view(r.Context(), u.ID, &next))
}

type decodeRequest struct {
	Image string `json:"image"` // base64 JPEG
}

// handleDecode reads a page photo with the reader's server decoder and own key. The photo is
// held in memory only: it isn't stored, and neither it nor the text is logged.
func (s *Service) handleDecode(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !s.limits.Allow(fmt.Sprintf("decode|%d", u.ID), 3*time.Second, 20, s.now()) {
		httpx.Error(w, http.StatusTooManyRequests, "too_many_requests", "That's a lot of pages at once. Wait a minute and try again.")
		return
	}
	var in decodeRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	img, err := base64.StdEncoding.DecodeString(in.Image)
	if err != nil || len(img) < 4 || img[0] != 0xFF || img[1] != 0xD8 {
		httpx.Error(w, http.StatusBadRequest, "bad_image", "Send the page as a JPEG.")
		return
	}
	if len(img) > MaxPhoto {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "image_too_large", "The photo is too large.")
		return
	}
	row, err := s.store.get(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, "settings: get", err)
		return
	}
	key, err := s.key(u.ID, row)
	if errors.Is(err, secret.ErrOpen) {
		httpx.Error(w, http.StatusConflict, "openai_key_lost", "Your saved OpenAI key can't be read any more. Enter it again in Settings.")
		return
	}
	if key == "" {
		httpx.Error(w, http.StatusConflict, "no_openai_key", "Add your OpenAI key in Settings to read pages with OpenAI.")
		return
	}
	dec := s.decoders["openai"]
	if row.decoder != Device && s.decoders[row.decoder] != nil {
		dec = s.decoders[row.decoder]
	}
	start := s.now()
	page, err := dec.Decode(r.Context(), img, decode.Options{Key: key, Model: row.orDefault().openaiModel})
	took := time.Since(start).Round(100 * time.Millisecond)
	if err != nil {
		status, code, msg := explain(err)
		log.Printf("decode: user %d, %s: %s after %v (%v)", u.ID, dec.Name(), code, took, err)
		httpx.Error(w, status, code, msg)
		return
	}
	log.Printf("decode: user %d, %s %s: %d blocks in %v", u.ID, dec.Name(), page.Model, len(page.Blocks), took)
	httpx.JSON(w, http.StatusOK, page)
}

// explain turns a decoder's error into a status, a code and words for the reader.
func explain(err error) (int, string, string) {
	switch {
	case errors.Is(err, decode.ErrKeyInvalid):
		return http.StatusBadGateway, "openai_key_invalid", "OpenAI refused your key."
	case errors.Is(err, decode.ErrQuota):
		return http.StatusBadGateway, "openai_quota", "Your OpenAI account is out of credit or busy."
	case errors.Is(err, decode.ErrModel):
		return http.StatusBadGateway, "openai_model", "Your OpenAI key can't use the chosen model."
	case errors.Is(err, decode.ErrFiltered):
		return http.StatusBadGateway, "openai_content_filter", "OpenAI's safety filter stopped on some of this page's text."
	case errors.Is(err, decode.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "decode_timeout", "OpenAI didn't answer in time."
	default:
		return http.StatusBadGateway, "decode_failed", "OpenAI couldn't read the page."
	}
}
