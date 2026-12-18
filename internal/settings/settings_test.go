package settings

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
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
	goodKey  = "sk-test-good-0123456789abcdWXYZ"
	poorKey  = "sk-test-poor-0123456789abcdPOOR" // valid, but has no offered model
	otherKey = "sk-test-othr-0123456789abcdOTHR"
)

// fakeOpenAI answers /v1/models and /v1/responses like OpenAI does.
type fakeOpenAI struct {
	mu       sync.Mutex
	status   int    // when set, /v1/responses fails with it
	filtered bool   // when set, /v1/responses is cut short by OpenAI's content filter
	code     string // error code sent with status
	delay    time.Duration
	requests []map[string]any // /v1/responses bodies
	auths    []string
}

func (f *fakeOpenAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	status, code, delay, filtered := f.status, f.code, f.delay, f.filtered
	f.auths = append(f.auths, r.Header.Get("Authorization"))
	f.mu.Unlock()
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if key != goodKey && key != poorKey && key != otherKey {
		w.WriteHeader(401)
		io.WriteString(w, `{"error":{"code":"invalid_api_key","message":"Incorrect API key provided: `+key+`"}}`)
		return
	}
	switch r.URL.Path {
	case "/v1/models":
		ids := `{"id":"gpt-5.4-mini"},{"id":"whisper-1"},{"id":"gpt-6.3-astra"},{"id":"gpt-image-1"},{"id":"gpt-5.5"},{"id":"gpt-5.5-2026-04-23"}`
		if key == poorKey {
			ids = `{"id":"whisper-1"}`
		}
		io.WriteString(w, `{"object":"list","data":[`+ids+`]}`)
	case "/v1/responses":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.requests = append(f.requests, body)
		f.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if status != 0 {
			w.WriteHeader(status)
			io.WriteString(w, `{"error":{"code":"`+code+`"}}`)
			return
		}
		if filtered {
			// What OpenAI sends when its filter stops the answer: a partial, unparseable page.
			io.WriteString(w, `{"status":"incomplete","incomplete_details":{"reason":"content_filter"},"output":[{"type":"message","content":[{"type":"output_text","text":"{\"running_head\":\"The Righteous"}]}]}`)
			return
		}
		page := `{"running_head":"Taste Buds of the Righteous Mind","page_number":"135","rotation":90,"blocks":[` +
			`{"kind":"paragraph","align":"left","indent":true,"runs":[{"text":"There's nothing tran-\nscendental about them.","italic":false,"bold":false,"small_caps":false,"sup":false},` +
			`{"text":"9","italic":false,"bold":false,"small_caps":false,"sup":true}]}]}`
		out, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{
			map[string]any{"type": "reasoning"},
			map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": page}}},
		}})
		w.Write(out)
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeOpenAI) set(fn func(f *fakeOpenAI)) { f.mu.Lock(); fn(f); f.mu.Unlock() }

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
	ai     *fakeOpenAI
	box    *mailbox
	logs   *bytes.Buffer
	openai *decode.OpenAI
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
	ai := &fakeOpenAI{}
	srv := httptest.NewServer(ai)
	t.Cleanup(srv.Close)
	sealer, err := secret.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	openai := decode.NewOpenAI(srv.URL)
	decoders := decode.Registry{}
	decoders.Add(openai)
	svc := New(d, sealer, decoders, openai, a)
	mux := http.NewServeMux()
	a.Routes(mux)
	svc.Routes(mux)

	logs := &bytes.Buffer{}
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })
	return &harness{t: t, h: mux, svc: svc, ai: ai, box: mb, logs: logs, openai: openai}
}

type resp struct {
	code int
	body map[string]any
	raw  *httptest.ResponseRecorder
}

func (r resp) errCode() string { s, _ := r.body["error"].(string); return s }
func (r resp) openai() map[string]any {
	o, _ := r.body["openai"].(map[string]any)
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
	for _, s := range []string{goodKey, otherKey, "nothing tran", base64.StdEncoding.EncodeToString(jpeg)[:40]} {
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
	expect(t, h.do("DELETE", "/api/settings/openai-key", nil, nil), 401, "unauthenticated")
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
	if o := r.openai(); o["hasKey"] != false || o["model"] != decode.DefaultModel {
		t.Fatalf("openai defaults: %v", o)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "no_openai_key")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": "openai"}, c), 400, "no_openai_key")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": "carrier-pigeon"}, c), 400, "bad_decoder")
	// Without a key only the default can be chosen.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "gpt-6.3-astra"}, c), 400, "bad_model")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": decode.DefaultModel}, c), 200, "")
}

func TestSaveKeyAndDecode(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")

	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": "sk-nope-0123456789abcdefgh"}, c), 400, "openai_key_invalid")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": "short"}, c), 400, "openai_key_invalid")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": poorKey}, c), 400, "openai_no_models")

	r := h.do("PUT", "/api/settings/decoding", map[string]string{"key": "  " + goodKey + "\n"}, c)
	expect(t, r, 200, "")
	if r.body["decoder"] != "openai" {
		t.Fatalf("saving a key should switch to openai: %v", r.body)
	}
	o := r.openai()
	if o["hasKey"] != true || o["hint"] != "WXYZ" || o["model"] != "gpt-5.5" {
		t.Fatalf("after save: %v", o)
	}
	if m := r.body["models"].([]any); len(m) != 3 || m[0] != "gpt-5.5" || m[1] != "gpt-6.3-astra" || m[2] != "gpt-5.4-mini" {
		t.Fatalf("models: %v", m)
	}
	h.noSecrets("PUT", r.raw.Body.String())

	// The key is sealed at rest.
	var sealed []byte
	if err := h.svc.store.db.QueryRow(`SELECT openai_key FROM user_settings`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte(goodKey)) || len(sealed) == 0 {
		t.Fatal("key stored in the clear")
	}

	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "gpt-9"}, c), 400, "bad_model")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "gpt-image-1"}, c), 400, "bad_model")
	// Any page-reading model the key can use may be chosen, not only a fixed few.
	r = h.do("PUT", "/api/settings/decoding", map[string]string{"model": "gpt-6.3-astra"}, c)
	expect(t, r, 200, "")
	if r.openai()["model"] != "gpt-6.3-astra" {
		t.Fatalf("model: %v", r.body)
	}
	r = h.do("POST", "/api/decode", photo(jpeg), c)
	expect(t, r, 200, "")
	h.ai.mu.Lock()
	sent := h.ai.requests[len(h.ai.requests)-1]
	h.ai.mu.Unlock()
	if r.body["model"] != "gpt-6.3-astra" || sent["model"] != "gpt-6.3-astra" || sent["reasoning"] == nil {
		t.Fatalf("astra: page model %v, sent %v, reasoning %v", r.body["model"], sent["model"], sent["reasoning"])
	}
	r = h.do("PUT", "/api/settings/decoding", map[string]string{"model": "gpt-5.4-mini"}, c)
	expect(t, r, 200, "")
	if r.openai()["model"] != "gpt-5.4-mini" {
		t.Fatalf("model: %v", r.body)
	}

	r = h.do("POST", "/api/decode", photo(jpeg), c)
	expect(t, r, 200, "")
	if r.body["engine"] != "openai" || r.body["model"] != "gpt-5.4-mini" || r.body["runningHead"] != "Taste Buds of the Righteous Mind" ||
		r.body["pageNumber"] != "135" || r.body["rotation"] != float64(90) {
		t.Fatalf("page: %v", r.body)
	}
	blocks := r.body["blocks"].([]any)
	runs := blocks[0].(map[string]any)["runs"].([]any)
	if runs[0].(map[string]any)["text"] != "There's nothing transcendental about them." || runs[1].(map[string]any)["sup"] != true {
		t.Fatalf("runs: %v", runs)
	}

	// What reached OpenAI: the stored key, the chosen model, the photo, strict schema, not stored.
	h.ai.mu.Lock()
	req := h.ai.requests[len(h.ai.requests)-1]
	auth := h.ai.auths[len(h.ai.auths)-1]
	h.ai.mu.Unlock()
	if auth != "Bearer "+goodKey || req["model"] != "gpt-5.4-mini" || req["store"] != false {
		t.Fatalf("request: model %v store %v", req["model"], req["store"])
	}
	format := req["text"].(map[string]any)["format"].(map[string]any)
	if format["type"] != "json_schema" || format["strict"] != true {
		t.Fatalf("format: %v", format)
	}
	content := req["input"].([]any)[0].(map[string]any)["content"].([]any)
	img := content[1].(map[string]any)
	if img["detail"] != "high" || img["image_url"] != "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(jpeg) {
		t.Fatal("image not sent as a high-detail data URL")
	}
	if !strings.Contains(req["instructions"].(string), "Transcribe") {
		t.Fatal("prompt missing")
	}
	h.noSecrets("decode logs")
	if !strings.Contains(h.logs.String(), "decode: user") {
		t.Fatal("decode not logged at all")
	}

	// The GET never returns the key.
	r = h.do("GET", "/api/settings/decoding", nil, c)
	h.noSecrets("GET", r.raw.Body.String())

	// Back to the phone keeps the key; removing it forgets it.
	r = h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": Device}, c)
	if r.body["decoder"] != Device || r.openai()["hasKey"] != true {
		t.Fatalf("device: %v", r.body)
	}
	r = h.do("DELETE", "/api/settings/openai-key", nil, c)
	expect(t, r, 200, "")
	if r.body["decoder"] != Device || r.openai()["hasKey"] != false || r.openai()["hint"] != nil {
		t.Fatalf("after delete: %v", r.body)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "no_openai_key")
}

func TestKeysAreKeptApart(t *testing.T) {
	h := newHarness(t)
	a := h.signIn("a@example.com")
	b := h.signIn("b@example.com")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, a), 200, "")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), b), 409, "no_openai_key")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": otherKey}, b), 200, "")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), b), 200, "")
	if got := h.ai.auths[len(h.ai.auths)-1]; got != "Bearer "+otherKey {
		t.Fatal("b's photo went with the wrong key")
	}

	// A's sealed key copied onto B's row doesn't open: it's bound to the reader.
	if _, err := h.svc.store.db.Exec(`UPDATE user_settings SET openai_key = (SELECT openai_key FROM user_settings WHERE user_id = 1) WHERE user_id = 2`); err != nil {
		t.Fatal(err)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), b), 409, "openai_key_lost")
	r := h.do("GET", "/api/settings/decoding", nil, b)
	if r.openai()["keyLost"] != true || r.openai()["hasKey"] != false || r.body["decoder"] != Device {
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
		code   string
		want   int
		err    string
	}{
		{401, "invalid_api_key", 502, "openai_key_invalid"},
		{429, "insufficient_quota", 502, "openai_quota"},
		{404, "model_not_found", 502, "openai_model"},
		{500, "server_error", 502, "decode_failed"},
	} {
		h.ai.set(func(f *fakeOpenAI) { f.status, f.code = tc.status, tc.code })
		expect(t, h.do("POST", "/api/decode", photo(jpeg), c), tc.want, tc.err)
	}
	// OpenAI's safety filter stopping on a page's text is told apart from other failures.
	h.ai.set(func(f *fakeOpenAI) { f.status = 0; f.filtered = true })
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 502, "openai_content_filter")
	h.ai.set(func(f *fakeOpenAI) { f.filtered = false })
	h.ai.set(func(f *fakeOpenAI) { f.status = 0; f.delay = time.Second })
	h.openai.Timeout = 50 * time.Millisecond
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
	expect(t, h.do("POST", "/api/decode", photo(jpeg), other), 409, "no_openai_key")
}
