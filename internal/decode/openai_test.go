package decode

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestPhotoModel(t *testing.T) {
	keep := []string{"gpt-6.3-astra", "gpt-5.5", "gpt-5.4-mini", "gpt-5-nano", "gpt-4.1", "gpt-4.1-mini", "gpt-4o", "gpt-4o-mini", "o3", "o4-mini"}
	drop := []string{"whisper-1", "gpt-4o-audio-preview", "gpt-image-1", "gpt-5.5-2026-04-23", "gpt-4o-mini-2024-07-18",
		"text-embedding-3-large", "gpt-realtime", "gpt-4o-mini-tts", "gpt-4o-transcribe", "gpt-4o-search-preview",
		"gpt-5-chat-latest", "gpt-5.5-pro", "o3-pro", "gpt-5.1-codex", "o3-deep-research", "o3-mini", "o1",
		"gpt-4", "gpt-4-turbo", "gpt-3.5-turbo", "gpt-oss-120b", "dall-e-3", "omni-moderation-latest", "chatgpt-4o-latest"}
	for _, id := range keep {
		if !PhotoModel(id) {
			t.Errorf("%s should be offered", id)
		}
	}
	for _, id := range drop {
		if PhotoModel(id) {
			t.Errorf("%s shouldn't be offered", id)
		}
	}
}

func TestSortModels(t *testing.T) {
	got := []string{"gpt-4.1", "o4-mini", "gpt-5.4-mini", "gpt-6.3-astra", "gpt-4o", "gpt-5.5", "o3", "gpt-5.4", "gpt-5.10"}
	sortModels(got)
	want := []string{"gpt-5.5", "gpt-6.3-astra", "gpt-5.10", "gpt-5.4", "gpt-5.4-mini", "gpt-4.1", "gpt-4o", "o4-mini", "o3"}
	if !slices.Equal(got, want) {
		t.Fatalf("order:\n got %v\nwant %v", got, want)
	}
}

func TestCheckKeyFilters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"whisper-1"},{"id":"gpt-4.1"},{"id":"gpt-6.3-astra"},{"id":"gpt-5.5"},{"id":"gpt-image-1"},{"id":"gpt-5.5-2026-04-23"}]}`)
	}))
	defer srv.Close()
	got, err := NewOpenAI(srv.URL).CheckKey(context.Background(), "sk-test")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"gpt-5.5", "gpt-6.3-astra", "gpt-4.1"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A model that turns down a reasoning effort is asked again without one.
func TestDecodeRetriesWithoutReasoning(t *testing.T) {
	var efforts []bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, has := body["reasoning"]
		efforts = append(efforts, has)
		if has {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"code":"unsupported_parameter","param":"reasoning.effort"}}`)
			return
		}
		page := `{"running_head":null,"page_number":"7","rotation":0,"blocks":[{"kind":"paragraph","align":"left","indent":false,"runs":[{"text":"Hello.","italic":false,"bold":false,"small_caps":false,"sup":false}]}]}`
		out, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{
			map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": page}}},
		}})
		w.Write(out)
	}))
	defer srv.Close()
	p, err := NewOpenAI(srv.URL).Decode(context.Background(), []byte{0xff, 0xd8}, Options{Key: "sk-test", Model: "gpt-7-new"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(efforts, []bool{true, false}) || p.PageNumber != "7" || p.Model != "gpt-7-new" {
		t.Fatalf("efforts %v, page %+v", efforts, p)
	}
	// gpt-4 models are never sent an effort.
	efforts = nil
	if _, err := NewOpenAI(srv.URL).Decode(context.Background(), []byte{0xff, 0xd8}, Options{Key: "sk-test", Model: "gpt-4.1"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(efforts, []bool{false}) {
		t.Fatalf("gpt-4.1 efforts %v", efforts)
	}
}
