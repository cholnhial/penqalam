package settings

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

func TestCommunityOff(t *testing.T) {
	h := newHarness(t) // no OPENROUTER_COMMUNITY_API_KEY: everything as before
	c := h.signIn("a@example.com")
	r := h.do("GET", "/api/settings/decoding", nil, c)
	if r.community()["on"] != false || r.body["decoder"] != Device {
		t.Fatalf("community off: %v", r.body)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "no_reader_key")
	if NewCommunity("", h.router) != nil {
		t.Fatal("an empty key should leave the community reader off")
	}
}

func TestCommunityReadsFirst(t *testing.T) {
	h, _ := newCommunityHarness(t)
	c := h.signIn("a@example.com")

	r := h.do("GET", "/api/settings/decoding", nil, c)
	expect(t, r, 200, "")
	cm := r.community()
	if r.body["decoder"] != "openrouter" || cm["on"] != true || cm["available"] != true || cm["left"] != float64(30) ||
		cm["daily"] != float64(decode.CommunityDailyPages) || cm["model"] != decode.CommunityModel || cm["modelName"] != "Claude Haiku 5.5" {
		t.Fatalf("defaults with community: %v", r.body)
	}

	// No key of their own: the community key reads the page, with Haiku.
	r = h.do("POST", "/api/decode", photo(jpeg), c)
	expect(t, r, 200, "")
	if r.body["source"] != "community" || r.body["model"] != decode.CommunityModel || r.body["engine"] != "openrouter" {
		t.Fatalf("community page: %v", r.body)
	}
	if _, ok := r.body["cost"]; ok {
		t.Fatal("cost sent to the browser")
	}
	if got := h.ai.reqAuths[len(h.ai.reqAuths)-1]; got != "Bearer "+commKey {
		t.Fatal("not read with the community key")
	}
	if left := h.do("GET", "/api/settings/decoding", nil, c).community()["left"]; left != float64(29) {
		t.Fatalf("left after one page: %v", left)
	}
	if !strings.Contains(h.logs.String(), "decode: user 1, community anthropic/claude-haiku-5.5: 1 blocks") || !strings.Contains(h.logs.String(), "$0.00200") {
		t.Fatalf("community read not logged with its cost: %s", h.logs.String())
	}

	// With a key of their own, the community key still reads first.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "google/gemini-3.5-flash"}, c), 200, "")
	r = h.do("POST", "/api/decode", photo(jpeg), c)
	if r.body["source"] != "community" || h.ai.reqAuths[len(h.ai.reqAuths)-1] != "Bearer "+commKey {
		t.Fatalf("own key went first: %v", r.body)
	}
	if strings.Contains(r.raw.Body.String(), commKey) {
		t.Fatal("the community key reached the browser")
	}
	h.noSecrets("community", h.do("GET", "/api/settings/decoding", nil, c).raw.Body.String())
}

func TestCommunityFallsBack(t *testing.T) {
	h, _ := newCommunityHarness(t)
	c := h.signIn("a@example.com")
	h.ai.set(func(f *fakeRouter) {
		f.commStatus, f.commErrBody = 503, `{"error":{"code":503,"message":"No available provider"}}`
	})

	// No key of their own: the app is told why, and reads on the phone.
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 502, "decode_failed")

	// Their own key reads it, with their model.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "google/gemini-3.5-flash"}, c), 200, "")
	r := h.do("POST", "/api/decode", photo(jpeg), c)
	expect(t, r, 200, "")
	if r.body["source"] != "own" || r.body["model"] != "google/gemini-3.5-flash" || h.ai.reqAuths[len(h.ai.reqAuths)-1] != "Bearer "+goodKey {
		t.Fatalf("fallback: %v", r.body)
	}
	// Failed community reads still count: they cost credit.
	if left := h.do("GET", "/api/settings/decoding", nil, c).community()["left"]; left != float64(28) {
		t.Fatalf("left: %v", left)
	}
	// The community key's own error never reads as the reader's ("your key…").
	h.ai.set(func(f *fakeRouter) {
		f.commStatus, f.commErrBody = 400, `{"error":{"code":400,"message":"x/y is not a valid model ID"}}`
	})
	expect(t, h.do("DELETE", "/api/settings/key", nil, c), 200, "")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 502, "decode_failed")
	h.noSecrets("fallback")
}

func TestCommunityDailyCap(t *testing.T) {
	h, cm := newCommunityHarness(t)
	cm.daily = 2
	c := h.signIn("a@example.com")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 200, "")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 200, "")
	reads := h.ai.commReads()
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "community_limit")
	if h.ai.commReads() != reads {
		t.Fatal("a read past the cap reached OpenRouter")
	}
	r := h.do("GET", "/api/settings/decoding", nil, c)
	if r.community()["left"] != float64(0) || r.community()["available"] != false {
		t.Fatalf("after the cap: %v", r.community())
	}

	// Another reader has their own pages.
	other := h.signIn("b@example.com")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), other), 200, "")

	// Past the cap, their own key reads.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")
	if r := h.do("POST", "/api/decode", photo(jpeg), c); r.body["source"] != "own" {
		t.Fatalf("past the cap: %v", r.body)
	}

	// The count is kept in the database: a restart doesn't reset it.
	again := New(h.svc.store.db, h.svc.box, h.svc.decoders, h.router, h.svc.auth)
	fresh := NewCommunity(commKey, h.router)
	fresh.daily = 2
	again.UseCommunity(fresh)
	if n := again.communityLeft(t.Context(), 1); n != 0 {
		t.Fatalf("left after a restart: %d", n)
	}

	// A new day (UTC) starts afresh, and old days are pruned.
	tomorrow := time.Now().UTC().Add(24 * time.Hour)
	h.svc.now = func() time.Time { return tomorrow }
	if n := h.svc.communityLeft(t.Context(), 1); n != 2 {
		t.Fatalf("left tomorrow: %d", n)
	}
	h.svc.now = func() time.Time { return tomorrow.Add(48 * time.Hour) }
	h.svc.prune(t.Context())
	var rows int
	h.svc.store.db.QueryRow(`SELECT count(*) FROM community_usage`).Scan(&rows)
	if rows != 0 {
		t.Fatalf("%d old rows kept", rows)
	}
}

func TestCommunityCredit(t *testing.T) {
	h, cm := newCommunityHarness(t)
	now := time.Now()
	cm.now = func() time.Time { return now }
	c := h.signIn("a@example.com")

	// Below the reserve, the community key isn't used.
	h.ai.set(func(f *fakeRouter) { f.credits = 0.05 })
	r := h.do("GET", "/api/settings/decoding", nil, c)
	if r.community()["available"] != false || r.community()["on"] != true {
		t.Fatalf("low credit: %v", r.community())
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "community_empty")
	if h.ai.commReads() != 0 {
		t.Fatal("read with too little credit")
	}

	// The balance is asked for at most once a minute.
	h.ai.set(func(f *fakeRouter) { f.credits = 10 })
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "community_empty")
	if h.ai.balanceAsks != 1 {
		t.Fatalf("balance asked %d times", h.ai.balanceAsks)
	}
	now = now.Add(61 * time.Second)
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 200, "")

	// Each read's cost comes off the balance between checks.
	before := cm.left
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 200, "")
	if d := before - cm.left; d < 0.0019 || d > 0.0021 {
		t.Fatalf("cost taken off: %v", d)
	}

	// OpenRouter saying the credit is gone stops community reads until the next check.
	h.ai.set(func(f *fakeRouter) {
		f.commStatus, f.commErrBody = 402, `{"error":{"code":402,"message":"Insufficient credits"}}`
	})
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "community_empty")
	reads := h.ai.commReads()
	h.ai.set(func(f *fakeRouter) { f.commStatus = 0 })
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "community_empty")
	if h.ai.commReads() != reads {
		t.Fatal("read again after a 402")
	}
	now = now.Add(61 * time.Second)
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 200, "")
}

func TestCommunityChoices(t *testing.T) {
	h, _ := newCommunityHarness(t)
	c := h.signIn("a@example.com")

	// "With AI" can be chosen without a key of their own.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": Device}, c), 200, "")
	r := h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": "openrouter"}, c)
	expect(t, r, 200, "")
	if r.body["decoder"] != "openrouter" {
		t.Fatalf("choose AI: %v", r.body)
	}

	// Readers who choose the phone never use the community key.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": Device}, c), 200, "")
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 409, "no_reader_key")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey, "decoder": Device}, c), 200, "")
	if r := h.do("POST", "/api/decode", photo(jpeg), c); r.body["source"] != "own" || h.ai.commReads() != 0 {
		t.Fatalf("phone reader: %v", r.body)
	}

	// Removing their key keeps the community reader.
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"decoder": "openrouter"}, c), 200, "")
	r = h.do("DELETE", "/api/settings/key", nil, c)
	if r.body["decoder"] != "openrouter" || r.reader()["hasKey"] != false {
		t.Fatalf("after removing the key: %v", r.body)
	}
}

func TestCommunityHealth(t *testing.T) {
	off := newHarness(t)
	if got := off.svc.Health(t.Context())["community"]; got != "off" {
		t.Fatalf("off: %q", got)
	}
	h, cm := newCommunityHarness(t)
	now := time.Now()
	cm.now = func() time.Time { return now }
	for _, c := range []struct {
		credits float64
		want    string
	}{{10, "ok"}, {1.5, "low"}, {0.05, "empty"}} {
		h.ai.set(func(f *fakeRouter) { f.credits = c.credits })
		now = now.Add(time.Minute)
		if got := h.svc.Health(t.Context())["community"]; got != c.want {
			t.Errorf("$%v: %q, want %q", c.credits, got, c.want)
		}
	}
	// When the balance can't be had, health says so rather than guessing.
	blind := NewCommunity(commKey, failingBalance{})
	if got := blind.status(t.Context()); got != "unknown" {
		t.Fatalf("unknown balance: %q", got)
	}
}

type failingBalance struct{}

func (failingBalance) Balance(context.Context, string) (float64, error) {
	return 0, decode.ErrTimeout
}

// Asking for highlights reaches the model whichever key reads the page, and only when asked.
func TestDecodeAsksForHighlights(t *testing.T) {
	last := func(h *harness) string {
		h.ai.mu.Lock()
		defer h.ai.mu.Unlock()
		msgs := h.ai.requests[len(h.ai.requests)-1]["messages"].([]any)
		return msgs[0].(map[string]any)["content"].(string)
	}
	lift := map[string]any{"image": photo(jpeg)["image"], "highlights": true}

	free, _ := newCommunityHarness(t)
	own := newHarness(t)
	for name, h := range map[string]*harness{"community": free, "own": own} {
		c := h.signIn("a@example.com")
		if name == "own" {
			expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")
		}
		r := h.do("POST", "/api/decode", lift, c)
		expect(t, r, 200, "")
		if r.body["source"] != name || last(h) != decode.HighlightPrompt {
			t.Fatalf("%s: highlights not asked for (%v)", name, r.body["source"])
		}
		expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 200, "")
		if last(h) != decode.Prompt {
			t.Fatalf("%s: a plain read changed", name)
		}
	}
}
