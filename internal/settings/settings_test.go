package settings

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/db"
	"github.com/cholnhial/penqalam/internal/decode"
	"github.com/cholnhial/penqalam/internal/mail"
	"github.com/cholnhial/penqalam/internal/secret"
)

const (
	goodKey  = "sk-or-test-good-0123456789abcdWXYZ"
	poorKey  = "sk-or-test-poor-0123456789abcdPOOR" // valid, but can't use any offered model
	otherKey = "sk-or-test-othr-0123456789abcdOTHR"
	commKey  = "sk-or-test-comm-0123456789abcdCOMM" // Penqalam's community key
)

// fakeRouter answers /api/v1/key, /api/v1/models/user and /api/v1/chat/completions like
// OpenRouter does.
type fakeRouter struct {
	mu       sync.Mutex
	status   int    // when set, chat completions fail with it and errBody
	errBody  string // the error JSON sent with status
	filtered bool   // when set, the answer is cut short by the model's content filter
	delay    time.Duration
	requests []map[string]any // chat completion bodies
	auths    []string
	// The community key's account: its credit left, and a failure for its reads only.
	credits     float64
	commStatus  int
	commErrBody string
	balanceAsks int
	reqAuths    []string // the Authorization of each chat completion
}

// commReads counts chat completions sent with the community key.
func (f *fakeRouter) commReads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for i, r := range f.requests {
		if f.reqAuths[i] == "Bearer "+commKey && r != nil {
			n++
		}
	}
	return n
}

func (f *fakeRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	status, errBody, delay, filtered := f.status, f.errBody, f.delay, f.filtered
	f.auths = append(f.auths, r.Header.Get("Authorization"))
	f.mu.Unlock()
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if key != goodKey && key != poorKey && key != otherKey && key != commKey {
		w.WriteHeader(401)
		io.WriteString(w, `{"error":{"code":401,"message":"User not found for key `+key+`"}}`)
		return
	}
	switch r.URL.Path {
	case "/api/v1/key":
		io.WriteString(w, `{"data":{"label":"sk-or-v1-abc...xyz","usage":0,"limit":null,"limit_remaining":null}}`)
	case "/api/v1/credits":
		f.mu.Lock()
		f.balanceAsks++
		credits := f.credits
		f.mu.Unlock()
		fmt.Fprintf(w, `{"data":{"total_credits":%g,"total_usage":0}}`, credits)
	case "/api/v1/models/user":
		ids := `{"id":"openai/gpt-5.5"},{"id":"anthropic/claude-haiku-5.5"},{"id":"google/gemini-3.5-flash"},{"id":"anthropic/claude-sonnet-5.5"}`
		if key == poorKey {
			ids = `{"id":"openai/gpt-5.5"}`
		}
		io.WriteString(w, `{"data":[`+ids+`]}`)
	case "/api/v1/chat/completions":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.requests = append(f.requests, body)
		f.reqAuths = append(f.reqAuths, r.Header.Get("Authorization"))
		commStatus, commErrBody := f.commStatus, f.commErrBody
		f.mu.Unlock()
		if key == commKey && commStatus != 0 {
			w.WriteHeader(commStatus)
			io.WriteString(w, commErrBody)
			return
		}
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if status != 0 {
			w.WriteHeader(status)
			io.WriteString(w, errBody)
			return
		}
		finish := "stop"
		page := `{"running_head":"Taste Buds of the Righteous Mind","page_number":"135","rotation":90,"blocks":[` +
			`{"kind":"paragraph","align":"left","indent":true,"runs":[{"text":"There's nothing tran-\nscendental about them.","italic":false,"bold":false,"small_caps":false,"sup":false},` +
			`{"text":"9","italic":false,"bold":false,"small_caps":false,"sup":true}]}]}`
		if filtered {
			// What comes back when the model's filter stops the answer: a partial page.
			finish, page = "content_filter", `{"running_head":"The Righteous`
		}
		out, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"finish_reason": finish, "message": map[string]any{"content": page}}},
			"usage":   map[string]any{"prompt_tokens": 5962, "completion_tokens": 2795, "cost": 0.002},
		})
		w.Write(out)
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeRouter) set(fn func(f *fakeRouter)) { f.mu.Lock(); fn(f); f.mu.Unlock() }

type mailbox struct {
	mu   sync.Mutex
	last mail.LinkData
}

func (m *mailbox) Send(_ context.Context, _, _ string, data any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = data.(mail.LinkData)
	return nil
}

type harness struct {
	t      *testing.T
	h      http.Handler
	svc    *Service
	ai     *fakeRouter
	box    *mailbox
	logs   *bytes.Buffer
	router *decode.OpenRouter
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	mb := &mailbox{}
	a, err := auth.New(d, mb, auth.Config{
		BaseURL:  "https://penqalam.com",
		Password: auth.PasswordParams{Memory: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32},
	})
	if err != nil {
		t.Fatal(err)
	}
	ai := &fakeRouter{}
	srv := httptest.NewServer(ai)
	t.Cleanup(srv.Close)
	sealer, err := secret.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	router := decode.NewOpenRouter(srv.URL)
	decoders := decode.Registry{}
	decoders.Add(router)
	svc := New(d, sealer, decoders, router, a)
	mux := http.NewServeMux()
	a.Routes(mux)
	svc.Routes(mux)

	logs := &bytes.Buffer{}
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })
	return &harness{t: t, h: mux, svc: svc, ai: ai, box: mb, logs: logs, router: router}
}

// newCommunityHarness is a harness with the community reader on, its account holding $10.
func newCommunityHarness(t *testing.T) (*harness, *Community) {
	h := newHarness(t)
	h.ai.set(func(f *fakeRouter) { f.credits = 10 })
	c := NewCommunity(commKey, h.router)
	h.svc.UseCommunity(c)
	return h, c
}

func (r resp) community() map[string]any {
	o, _ := r.body["community"].(map[string]any)
	return o
}

type resp struct {
	code int
	body map[string]any
	raw  *httptest.ResponseRecorder
}

func (r resp) errCode() string { s, _ := r.body["error"].(string); return s }
func (r resp) reader() map[string]any {
	o, _ := r.body["reader"].(map[string]any)
	return o
}

func (h *harness) do(method, path string, body any, c *http.Cookie) resp {
	h.t.Helper()
	var rdr io.Reader = strings.NewReader("")
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.RemoteAddr = "198.51.100.7:4000"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	out := resp{code: rec.Code, body: map[string]any{}, raw: rec}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (h *harness) signIn(email string) *http.Cookie {
	h.t.Helper()
	creds := map[string]string{"email": email, "password": "a password"}
	if r := h.do("POST", "/api/auth/register", creds, nil); r.code != 201 {
		h.t.Fatalf("register: %d %v", r.code, r.body)
	}
	u, _ := url.Parse(h.box.last.URL)
	if r := h.do("POST", "/api/auth/verify", map[string]string{"token": u.Query().Get("token")}, nil); r.code != 200 {
		h.t.Fatalf("verify: %d", r.code)
	}
	r := h.do("POST", "/api/auth/login", creds, nil)
	for _, c := range r.raw.Result().Cookies() {
		if c.Name == "penqalam_session" {
			return c
		}
	}
	h.t.Fatalf("login: %d", r.code)
	return nil
}

func expect(t *testing.T, r resp, code int, errCode string) {
	t.Helper()
	if r.code != code || r.errCode() != errCode {
		t.Fatalf("got %d %q (%v), want %d %q", r.code, r.errCode(), r.body, code, errCode)
	}
}

var jpeg = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 1000)...)

func photo(b []byte) map[string]string {
	return map[string]string{"image": base64.StdEncoding.EncodeToString(b)}
}

// noSecrets fails when the key, the photo or the page's text reached the logs or a response.
func (h *harness) noSecrets(where string, texts ...string) {
	h.t.Helper()
	for _, s := range []string{goodKey, otherKey, commKey, "nothing tran", base64.StdEncoding.EncodeToString(jpeg)[:40]} {
		for _, t := range append(texts, h.logs.String()) {
			if strings.Contains(t, s) {
				h.t.Fatalf("%s leaks %q", where, s[:12])
			}
		}
	}
}

// --- tests ---

func TestSignedOut(t *testing.T) {
	h := newHarness(t)
	expect(t, h.do("GET", "/api/settings/decoding", nil, nil), 401, "unauthenticated")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, nil), 401, "unauthenticated")
	expect(t, h.do("DELETE", "/api/settings/key", nil, nil), 401, "unauthenticated")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), nil), 401, "unauthenticated")
}

func TestDefaults(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	r := h.do("GET", "/api/settings/decoding", nil, c)
	expect(t, r, 200, "")
	if r.body["decoder"] != Device || r.body["defaultModel"] != decode.DefaultModel {
		t.Fatalf("defaults: %v", r.body)
	}
	if o := r.reader(); o["hasKey"] != false || o["model"] != decode.DefaultModel {
		t.Fatalf("reader defaults: %v", o)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "no_reader_key")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": "openrouter"}, c), 400, "no_reader_key")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": "carrier-pigeon"}, c), 400, "bad_decoder")
	// Without a key only the default can be chosen.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "google/gemini-3.5-flash"}, c), 400, "bad_model")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": decode.DefaultModel}, c), 200, "")
}

func TestSaveKeyAndDecode(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")

	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": "sk-or-nope-0123456789abcdefgh"}, c), 400, "reader_key_invalid")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": "short"}, c), 400, "reader_key_invalid")
	// An OpenAI key is refused before anything is sent.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": "sk-proj-0123456789abcdefghijklmn"}, c), 400, "reader_key_invalid")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": poorKey}, c), 400, "reader_no_models")

	r := h.do("PUT", "/api/settings/decoding", map[string]string{"key": "  " + goodKey + "\n"}, c)
	expect(t, r, 200, "")
	if r.body["decoder"] != "openrouter" {
		t.Fatalf("saving a key should switch to openrouter: %v", r.body)
	}
	o := r.reader()
	if o["hasKey"] != true || o["hint"] != "WXYZ" || o["model"] != decode.DefaultModel {
		t.Fatalf("after save: %v", o)
	}
	// The offered models the key can use, in Settings order, with names and notes.
	m := r.body["models"].([]any)
	ids := []string{}
	for _, x := range m {
		ids = append(ids, x.(map[string]any)["id"].(string))
	}
	if strings.Join(ids, ",") != "anthropic/claude-sonnet-5.5,google/gemini-3.5-flash,anthropic/claude-haiku-5.5" ||
		m[1].(map[string]any)["name"] != "Gemini 3.5 Flash" || m[1].(map[string]any)["note"] != "fast, low cost" {
		t.Fatalf("models: %v", m)
	}
	h.noSecrets("PUT", r.raw.Body.String())

	// The key is sealed at rest.
	var sealed []byte
	if err := h.svc.store.db.QueryRow(`SELECT api_key FROM user_settings`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte(goodKey)) || len(sealed) == 0 {
		t.Fatal("key stored in the clear")
	}

	// Only offered models the key can use may be chosen.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "openai/gpt-5.5"}, c), 400, "bad_model")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "google/gemini-4-hydrogen"}, c), 400, "bad_model")
	r = h.do("PUT", "/api/settings/decoding", map[string]string{"model": "google/gemini-3.5-flash"}, c)
	expect(t, r, 200, "")
	if r.reader()["model"] != "google/gemini-3.5-flash" {
		t.Fatalf("model: %v", r.body)
	}

	r = h.do("POST", "/api/decode", photo(jpeg), c)
	expect(t, r, 200, "")
	if r.body["engine"] != "openrouter" || r.body["model"] != "google/gemini-3.5-flash" || r.body["runningHead"] != "Taste Buds of the Righteous Mind" ||
		r.body["pageNumber"] != "135" || r.body["rotation"] != float64(90) {
		t.Fatalf("page: %v", r.body)
	}
	blocks := r.body["blocks"].([]any)
	runs := blocks[0].(map[string]any)["runs"].([]any)
	if runs[0].(map[string]any)["text"] != "There’s nothing transcendental about them." || runs[1].(map[string]any)["sup"] != true {
		t.Fatalf("runs: %v", runs)
	}

	// What reached OpenRouter: the stored key, the chosen model, the photo, strict schema, and
	// only providers that don't keep or train on the page.
	h.ai.mu.Lock()
	req := h.ai.requests[len(h.ai.requests)-1]
	auth := h.ai.auths[len(h.ai.auths)-1]
	h.ai.mu.Unlock()
	provider, _ := req["provider"].(map[string]any)
	if auth != "Bearer "+goodKey || req["model"] != "google/gemini-3.5-flash" || provider["data_collection"] != "deny" || provider["require_parameters"] != true {
		t.Fatalf("request: model %v provider %v", req["model"], provider)
	}
	rf := req["response_format"].(map[string]any)
	if rf["type"] != "json_schema" || rf["json_schema"].(map[string]any)["strict"] != true {
		t.Fatalf("response_format: %v", rf)
	}
	msgs := req["messages"].([]any)
	img := msgs[1].(map[string]any)["content"].([]any)[1].(map[string]any)["image_url"].(map[string]any)
	if img["url"] != "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(jpeg) {
		t.Fatal("image not sent as a data URL")
	}
	if !strings.Contains(msgs[0].(map[string]any)["content"].(string), "Transcribe") {
		t.Fatal("prompt missing")
	}
	h.noSecrets("decode logs")
	if !strings.Contains(h.logs.String(), "decode: user 1, openrouter google/gemini-3.5-flash") {
		t.Fatalf("decode not logged: %s", h.logs.String())
	}

	// The GET never returns the key.
	r = h.do("GET", "/api/settings/decoding", nil, c)
	h.noSecrets("GET", r.raw.Body.String())

	// Back to the phone keeps the key; removing it forgets it.
	r = h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": Device}, c)
	if r.body["decoder"] != Device || r.reader()["hasKey"] != true {
		t.Fatalf("device: %v", r.body)
	}
	r = h.do("DELETE", "/api/settings/key", nil, c)
	expect(t, r, 200, "")
	if r.body["decoder"] != Device || r.reader()["hasKey"] != false || r.reader()["hint"] != nil {
		t.Fatalf("after delete: %v", r.body)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "no_reader_key")
}

func TestKeysAreKeptApart(t *testing.T) {
	h := newHarness(t)
	a := h.signIn("a@example.com")
	b := h.signIn("b@example.com")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, a), 200, "")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), b), 409, "no_reader_key")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": otherKey}, b), 200, "")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), b), 200, "")
	if got := h.ai.auths[len(h.ai.auths)-1]; got != "Bearer "+otherKey {
		t.Fatal("b's photo went with the wrong key")
	}

	// A's sealed key copied onto B's row doesn't open: it's bound to the reader.
	if _, err := h.svc.store.db.Exec(`UPDATE user_settings SET api_key = (SELECT api_key FROM user_settings WHERE user_id = 1) WHERE user_id = 2`); err != nil {
		t.Fatal(err)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), b), 409, "reader_key_lost")
	r := h.do("GET", "/api/settings/decoding", nil, b)
	if r.reader()["keyLost"] != true || r.reader()["hasKey"] != false || r.body["decoder"] != Device {
		t.Fatalf("lost key: %v", r.body)
	}
}

func TestDecodeErrors(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")

	expect(t, h.do("POST", "/api/decode", map[string]string{"image": "not base64!"}, c), 400, "bad_image")
	expect(t, h.do("POST", "/api/decode", photo([]byte("GIF89a not a jpeg")), c), 400, "bad_image")

	for _, tc := range []struct {
		status int
		body   string
		want   int
		err    string
	}{
		{401, `{"error":{"code":401,"message":"User not found."}}`, 502, "reader_key_invalid"},
		{402, `{"error":{"code":402,"message":"Insufficient credits"}}`, 502, "reader_credit"},
		{403, `{"error":{"code":403,"message":"flagged","metadata":{"reasons":["violence"]}}}`, 502, "reader_content_filter"},
		{429, `{"error":{"code":429,"message":"Rate limited"}}`, 502, "reader_quota"},
		{400, `{"error":{"code":400,"message":"x/y is not a valid model ID"}}`, 502, "reader_model"},
		{503, `{"error":{"code":503,"message":"No available provider"}}`, 502, "reader_no_provider"},
		{500, `{"error":{"code":500,"message":"Internal"}}`, 502, "decode_failed"},
	} {
		h.ai.set(func(f *fakeRouter) { f.status, f.errBody = tc.status, tc.body })
		expect(t, h.do("POST", "/api/decode", photo(jpeg), c), tc.want, tc.err)
	}
	// A model's safety filter stopping on a page's text is told apart from other failures.
	h.ai.set(func(f *fakeRouter) { f.status = 0; f.filtered = true })
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 502, "reader_content_filter")
	h.ai.set(func(f *fakeRouter) { f.filtered = false })
	h.ai.set(func(f *fakeRouter) { f.status = 0; f.delay = time.Second })
	h.router.Timeout = 50 * time.Millisecond
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 504, "decode_timeout")
	h.noSecrets("error logs")
}

func TestDecodeLimits(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")

	// A body over the limit is refused before it's read in full.
	big := photo(append([]byte{0xFF, 0xD8}, make([]byte, MaxPhoto+1)...))
	if r := h.do("POST", "/api/decode", big, c); r.code != 413 && r.code != 400 {
		t.Fatalf("oversized: %d %v", r.code, r.body)
	}

	// The rate limit is per reader: 20 straight away, then no more.
	other := h.signIn("b@example.com")
	limited := 0
	for range 25 {
		if h.do("POST", "/api/decode", photo(jpeg), c).code == 429 {
			limited++
		}
	}
	if limited < 4 {
		t.Fatalf("only %d of 25 limited", limited)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), other), 409, "no_reader_key")
}
