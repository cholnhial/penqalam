package decode

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const okPage = `{"running_head":"The Righteous Mind","page_number":"164","rotation":0,"blocks":[` +
	`{"kind":"paragraph","align":"left","indent":true,"runs":[{"text":"he \"shall certainly roast them at a Fire; ","italic":false,"bold":false,"small_caps":false,"sup":false},` +
	`{"text":"The Inferno","italic":true,"bold":false,"small_caps":false,"sup":false},{"text":"\",  one's","italic":false,"bold":false,"small_caps":false,"sup":false},` +
	`{"text":"25","italic":false,"bold":false,"small_caps":false,"sup":true}]}]}`

func completion(content, finish string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": finish, "message": map[string]any{"content": content}}}})
	return string(b)
}

// fake answers like OpenRouter, recording what was asked.
func fake(t *testing.T, handle func(w http.ResponseWriter, body map[string]any)) (*OpenRouter, *[]map[string]any, *[]*http.Request) {
	t.Helper()
	var bodies []map[string]any
	var reqs []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		reqs = append(reqs, r)
		handle(w, body)
	}))
	t.Cleanup(srv.Close)
	return NewOpenRouter(srv.URL), &bodies, &reqs
}

func TestDecodeRequestAndPage(t *testing.T) {
	o, bodies, reqs := fake(t, func(w http.ResponseWriter, _ map[string]any) { io.WriteString(w, completion(okPage, "stop")) })
	p, err := o.Decode(context.Background(), []byte{0xff, 0xd8}, Options{Key: "sk-or-test", Model: "google/gemini-3.5-flash"})
	if err != nil {
		t.Fatal(err)
	}
	r, body := (*reqs)[0], (*bodies)[0]
	if r.URL.Path != "/api/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-or-test" || r.Header.Get("X-OpenRouter-Title") != "Penqalam" {
		t.Fatalf("request: %s %v", r.URL.Path, r.Header)
	}
	provider := body["provider"].(map[string]any)
	if body["model"] != "google/gemini-3.5-flash" || provider["data_collection"] != "deny" || provider["require_parameters"] != true {
		t.Fatalf("model %v provider %v", body["model"], provider)
	}
	if _, kept := body["store"]; kept {
		t.Fatal("store is an OpenAI field")
	}
	rf := body["response_format"].(map[string]any)
	if rf["type"] != "json_schema" || rf["json_schema"].(map[string]any)["strict"] != true {
		t.Fatalf("response_format: %v", rf)
	}
	msgs := body["messages"].([]any)
	if !strings.Contains(msgs[0].(map[string]any)["content"].(string), "Transcribe") {
		t.Fatal("prompt missing")
	}
	img := msgs[1].(map[string]any)["content"].([]any)[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	if img != "data:image/jpeg;base64,/9g=" {
		t.Fatalf("image: %q", img)
	}
	if body["reasoning"].(map[string]any)["effort"] != "low" {
		t.Fatal("reasoning effort")
	}
	// Straight quotes curled across runs, double spaces closed up.
	got := plain(p.Blocks[0])
	if want := "he “shall certainly roast them at a Fire; The Inferno”, one’s25"; got != want || p.Model != "google/gemini-3.5-flash" || p.Engine != "openrouter" {
		t.Fatalf("page text %q (want %q), model %q", got, want, p.Model)
	}
}

func TestCurl(t *testing.T) {
	for in, want := range map[string]string{
		`"Hello," she said. 'Hi.'`:   "“Hello,” she said. ‘Hi.’",
		`one's family's (“"quoted")`: "one’s family’s (““quoted”)",
		`—"Yes"`:                     "—“Yes”",
		`no quotes`:                  "no quotes",
	} {
		if got := curl(in, ' '); got != want {
			t.Errorf("curl(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParsePageForgives(t *testing.T) {
	for _, s := range []string{okPage, "```json\n" + okPage + "\n```", "[" + okPage + "]"} {
		if _, err := parsePage(s); err != nil {
			t.Errorf("%.20q: %v", s, err)
		}
	}
	if _, err := parsePage(`{"running_head":"The Righ`); !errors.Is(err, ErrFailed) {
		t.Fatalf("partial: %v", err)
	}
}

func TestDecodeErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"bad key", 401, `{"error":{"code":401,"message":"No auth credentials found"}}`, ErrKeyInvalid},
		{"no credit", 402, `{"error":{"code":402,"message":"Insufficient credits"}}`, ErrCredit},
		{"key limit", 403, `{"error":{"code":403,"message":"Key limit exceeded","metadata":{"limit_source":"openrouter_key_limit"}}}`, ErrCredit},
		{"moderation", 403, `{"error":{"code":403,"message":"Input was flagged","metadata":{"reasons":["violence"],"flagged_input":"…"}}}`, ErrFiltered},
		{"policy", 403, `{"error":{"code":403,"message":"blocked","metadata":{"error_type":"content_policy_violation"}}}`, ErrFiltered},
		{"timeout", 408, `{"error":{"code":408,"message":"timed out"}}`, ErrTimeout},
		{"rate", 429, `{"error":{"code":429,"message":"slow down"}}`, ErrQuota},
		{"no provider", 503, `{"error":{"code":503,"message":"No available provider"}}`, ErrNoProvider},
		{"no endpoints", 404, `{"error":{"code":404,"message":"No endpoints found that can handle the requested parameters."}}`, ErrNoProvider},
		{"bad model", 400, `{"error":{"code":400,"message":"foo/bar is not a valid model ID"}}`, ErrModel},
		{"down", 502, `{"error":{"code":502,"message":"upstream error"}}`, ErrFailed},
	} {
		o, _, _ := fake(t, func(w http.ResponseWriter, _ map[string]any) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) })
		_, err := o.Decode(context.Background(), []byte{0xff, 0xd8}, Options{Key: "k", Model: "m/x"})
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "flagged") {
			t.Errorf("%s: error carries the provider's message: %v", tc.name, err)
		}
	}
	for _, tc := range []struct {
		name, answer string
		want         error
	}{
		{"content filter", completion(`{"running_head":"The Righ`, "content_filter"), ErrFiltered},
		{"refusal", `{"choices":[{"finish_reason":"stop","message":{"content":"","refusal":"I can't help with that."}}]}`, ErrFiltered},
		{"cut short", completion(`{"running_head":"The Righ`, "length"), ErrFailed},
		{"error inside 200", `{"error":{"code":502,"message":"provider died"}}`, ErrFailed},
	} {
		o, _, _ := fake(t, func(w http.ResponseWriter, _ map[string]any) { io.WriteString(w, tc.answer) })
		if _, err := o.Decode(context.Background(), []byte{0xff, 0xd8}, Options{Key: "k"}); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	o, _, _ := fake(t, func(w http.ResponseWriter, _ map[string]any) { time.Sleep(200 * time.Millisecond) })
	o.Timeout = 20 * time.Millisecond
	if _, err := o.Decode(context.Background(), []byte{0xff, 0xd8}, Options{Key: "k"}); !errors.Is(err, ErrTimeout) {
		t.Fatalf("timeout: %v", err)
	}
}

// A model that turns down a reasoning effort is asked again without one.
func TestDecodeRetriesWithoutReasoning(t *testing.T) {
	o, bodies, _ := fake(t, func(w http.ResponseWriter, body map[string]any) {
		if _, has := body["reasoning"]; has {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"code":400,"message":"Provider returned error","metadata":{"raw":"Unsupported parameter: 'reasoning.effort'"}}}`)
			return
		}
		io.WriteString(w, completion(okPage, "stop"))
	})
	p, err := o.Decode(context.Background(), []byte{0xff, 0xd8}, Options{Key: "k", Model: "new/model"})
	if err != nil || p.PageNumber != "164" || len(*bodies) != 2 {
		t.Fatalf("err %v, page %+v, calls %d", err, p, len(*bodies))
	}
	if _, has := (*bodies)[1]["reasoning"]; has {
		t.Fatal("retry still sent reasoning")
	}
}

func TestCheckKey(t *testing.T) {
	o, _, reqs := fake(t, func(w http.ResponseWriter, _ map[string]any) {})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*reqs = append(*reqs, r)
		switch {
		case r.Header.Get("Authorization") != "Bearer sk-or-good":
			w.WriteHeader(401)
			io.WriteString(w, `{"error":{"code":401,"message":"User not found."}}`)
		case r.URL.Path == "/api/v1/key":
			io.WriteString(w, `{"data":{"label":"sk-or-v1-abc...xyz","usage":0}}`)
		case r.URL.Path == "/api/v1/models/user":
			io.WriteString(w, `{"data":[{"id":"openai/gpt-5.5"},{"id":"anthropic/claude-haiku-5.5"},{"id":"google/gemini-3.5-flash"}]}`)
		}
	}))
	defer srv.Close()
	o.BaseURL = srv.URL
	got, err := o.CheckKey(context.Background(), "sk-or-good")
	if want := []string{"google/gemini-3.5-flash", "anthropic/claude-haiku-5.5"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v %v, want %v", got, err, want)
	}
	if _, err := o.CheckKey(context.Background(), "sk-or-bad"); !errors.Is(err, ErrKeyInvalid) {
		t.Fatalf("bad key: %v", err)
	}
}
