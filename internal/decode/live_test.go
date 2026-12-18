package decode

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveOpenAI reads real photos with OpenAI. It runs only when asked, as it spends the key's
// credit:
//
//	OPENAI_API_KEY=… PENQALAM_LIVE_IMAGES=a.jpg,b.jpg [PENQALAM_LIVE_MODELS=gpt-5.4-mini,gpt-5.5] [PENQALAM_LIVE_DETAIL=high] go test -run Live -v ./internal/decode
func TestLiveOpenAI(t *testing.T) {
	key := os.Getenv("OPENAI_API_KEY")
	images := os.Getenv("PENQALAM_LIVE_IMAGES")
	if key == "" || images == "" {
		t.Skip("set OPENAI_API_KEY and PENQALAM_LIVE_IMAGES to run")
	}
	models := Fallback
	if m := os.Getenv("PENQALAM_LIVE_MODELS"); m != "" {
		models = strings.Split(m, ",")
	}
	o := NewOpenAI(os.Getenv("OPENAI_BASE_URL"))
	o.Timeout = 3 * time.Minute
	if d := os.Getenv("PENQALAM_LIVE_DETAIL"); d != "" {
		o.Detail = d
	}
	for _, path := range strings.Split(images, ",") {
		img, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, model := range models {
			start := time.Now()
			p, err := o.Decode(context.Background(), img, Options{Key: key, Model: model})
			if err != nil {
				t.Errorf("%s with %s: %v", path, model, err)
				continue
			}
			t.Logf("=== %s · %s · %.1f s · head %q · page %q · rotation %d\n%s", path, model, time.Since(start).Seconds(), p.RunningHead, p.PageNumber, p.Rotation, Markdown(p))
		}
	}
}
