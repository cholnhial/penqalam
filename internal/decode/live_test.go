package decode

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveOpenRouter reads real photos through OpenRouter. It runs only when asked, as it spends
// the key's credit:
//
//	OPENROUTER_API_KEY=… PENQALAM_LIVE=1 [PENQALAM_LIVE_IMAGES=a.jpg,b.jpg] [PENQALAM_LIVE_MODELS=google/gemini-3.5-flash,…] go test -run Live -v ./internal/decode
//
// PENQALAM_LIVE_HIGHLIGHTS=1 also lifts highlighter marks, shown as ==yellow:text==. page.jpg has
// exactly one ("There’s nothing transcendental about them.") and page2.jpeg none.
//
// Images default to the repo root's page.jpg (p. 135) and page2.jpeg (p. 164, the page OpenAI's
// filter stops on), kept locally and out of git; models default to every offered one. A model
// that can't read p. 164 in full shouldn't be offered.
func TestLiveOpenRouter(t *testing.T) {
	key := os.Getenv("OPENROUTER_API_KEY")
	if key == "" || os.Getenv("PENQALAM_LIVE") == "" && os.Getenv("PENQALAM_LIVE_IMAGES") == "" {
		t.Skip("set OPENROUTER_API_KEY and PENQALAM_LIVE=1 (or PENQALAM_LIVE_IMAGES) to run")
	}
	images := []string{"../../page.jpg", "../../page2.jpeg"}
	if v := os.Getenv("PENQALAM_LIVE_IMAGES"); v != "" {
		images = strings.Split(v, ",")
	}
	models := ModelIDs()
	if m := os.Getenv("PENQALAM_LIVE_MODELS"); m != "" {
		models = strings.Split(m, ",")
	}
	o := NewOpenRouter(os.Getenv("OPENROUTER_BASE_URL"))
	o.Timeout = 3 * time.Minute
	// The reads don't depend on each other, so they run at the same time.
	for _, path := range images {
		img, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, model := range models {
			t.Run(filepath.Base(path)+"/"+model, func(t *testing.T) {
				t.Parallel()
				start := time.Now()
				p, err := o.Decode(context.Background(), img, Options{Key: key, Model: model, Highlights: os.Getenv("PENQALAM_LIVE_HIGHLIGHTS") != ""})
				if err != nil {
					t.Fatalf("%s with %s: %v", path, model, err)
				}
				t.Logf("=== %s · %s · %.1f s · $%.5f (%d in, %d out tokens) · head %q · page %q · rotation %d\n%s", path, model, time.Since(start).Seconds(),
					p.Cost, p.InputTokens, p.OutputTokens, p.RunningHead, p.PageNumber, p.Rotation, Markdown(p))
			})
		}
	}
}
