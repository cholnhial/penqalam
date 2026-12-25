package settings

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/cholnhial/penqalam/internal/decode"
)

var question = decode.Question{System: "s", User: "a private answer", Name: "mark", Schema: map[string]any{"type": "object"}, MaxTokens: 100}

func TestReviewCallsCountApart(t *testing.T) {
	h, _ := newCommunityHarness(t)
	c := h.signIn("a@example.com")
	for i := range 30 {
		if _, err := h.svc.Ask(t.Context(), 1, question); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	reads := h.ai.commReads()
	if _, err := h.svc.Ask(t.Context(), 1, question); !errors.Is(err, ErrReviewLimit) {
		t.Fatalf("31st call: %v", err)
	}
	if h.ai.commReads() != reads {
		t.Fatal("a call past the limit reached OpenRouter")
	}
	if left := h.do("GET", "/api/settings/decoding", nil, c).community()["left"]; left != float64(30) {
		t.Fatalf("free pages left: %v", left)
	}
	if strings.Contains(h.logs.String(), "private answer") {
		t.Fatal("the reader's text was logged")
	}
}

func TestReviewCallsClaimedOnce(t *testing.T) {
	h, _ := newCommunityHarness(t)
	h.signIn("a@example.com")
	for range 29 {
		if _, err := h.svc.Ask(t.Context(), 1, question); err != nil {
			t.Fatal(err)
		}
	}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = h.svc.Ask(t.Context(), 1, question) })
	}
	wg.Wait()
	if errors.Is(errs[0], ErrReviewLimit) == errors.Is(errs[1], ErrReviewLimit) {
		t.Fatalf("one of two should win the last call: %v, %v", errs[0], errs[1])
	}
}

func TestReviewLeavesTheLastCreditForPages(t *testing.T) {
	h, _ := newCommunityHarness(t)
	c := h.signIn("a@example.com")
	h.ai.set(func(f *fakeRouter) { f.credits = 1.99 })
	if _, err := h.svc.Ask(t.Context(), 1, question); !errors.Is(err, ErrReviewUnavailable) {
		t.Fatalf("under $2, no key: %v", err)
	}
	expect(t, h.do("POST", "/api/decode", photo(jpeg), c), 200, "")

	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")
	if _, err := h.svc.Ask(t.Context(), 1, question); err != nil {
		t.Fatal(err)
	}
	if got := h.ai.reqAuths[len(h.ai.reqAuths)-1]; got != "Bearer "+goodKey {
		t.Fatal("not asked with the reader's own key")
	}
}

func TestReviewFallsBackToOwnKey(t *testing.T) {
	h, _ := newCommunityHarness(t)
	c := h.signIn("a@example.com")
	h.ai.set(func(f *fakeRouter) {
		f.commStatus, f.commErrBody = 503, `{"error":{"code":503,"message":"No available provider"}}`
	})
	if _, err := h.svc.Ask(t.Context(), 1, question); !errors.Is(err, decode.ErrNoProvider) {
		t.Fatalf("no key of their own: %v", err)
	}
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"key": goodKey}, c), 200, "")
	expect(t, h.do("PUT", "/api/settings/decoding", map[string]string{"model": "google/gemini-3.5-flash"}, c), 200, "")
	a, err := h.svc.Ask(t.Context(), 1, question)
	if err != nil || a.Model != "google/gemini-3.5-flash" {
		t.Fatalf("own key: %+v, %v", a, err)
	}
}

// With no community key and none of their own, there is nobody to ask.
func TestReviewWithNoKey(t *testing.T) {
	h := newHarness(t)
	h.signIn("a@example.com")
	if _, err := h.svc.Ask(t.Context(), 1, question); !errors.Is(err, ErrReviewUnavailable) {
		t.Fatalf("no keys: %v", err)
	}
}
