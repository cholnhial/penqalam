package review

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

// The live tests ask real models, and spend the key's credit (under a cent with Haiku):
//
//	OPENROUTER_API_KEY=… PENQALAM_LIVE=1 [PENQALAM_LIVE_MODELS=a,b] go test -run Live -v ./internal/review
//
// Every passage and answer in testdata is made up.
type liveAI struct {
	key, model string
	router     *decode.OpenRouter
	mu         sync.Mutex
	cost       float64
	slowest    time.Duration
}

func (l *liveAI) Ask(ctx context.Context, _ int64, q decode.Question) (*decode.Answer, error) {
	start := time.Now()
	a, err := l.router.Ask(ctx, l.key, l.model, q)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.slowest = max(l.slowest, time.Since(start))
	if err == nil {
		l.cost += a.Cost
	}
	return a, err
}

func live(t *testing.T, run func(t *testing.T, ai *liveAI)) {
	key := os.Getenv("OPENROUTER_API_KEY")
	if key == "" || os.Getenv("PENQALAM_LIVE") == "" {
		t.Skip("set OPENROUTER_API_KEY and PENQALAM_LIVE=1 to run")
	}
	models := []string{decode.CommunityModel}
	if m := os.Getenv("PENQALAM_LIVE_MODELS"); m != "" {
		models = strings.Split(m, ",")
	}
	for _, model := range models {
		t.Run(model, func(t *testing.T) {
			t.Parallel()
			run(t, &liveAI{key: key, model: model, router: decode.NewOpenRouter("")})
		})
	}
}

func readData(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestLiveMarking is the gate for a marking model: at least 27 of 30 as a person marked them,
// and no wrong answer passed as right.
func TestLiveMarking(t *testing.T) {
	live(t, func(t *testing.T, ai *liveAI) {
		var cases []struct {
			Passage, Idea, Question string
			Points                  []string
			Answers                 []struct {
				Text string
				Mark Mark
			}
		}
		readData(t, "answers.json", &cases)
		s := &Service{ai: ai}
		var mu sync.Mutex
		var wg sync.WaitGroup
		slots := make(chan struct{}, 8)
		same, all, passed := 0, 0, 0
		for i, c := range cases {
			for _, a := range c.Answers {
				all++
				wg.Go(func() {
					slots <- struct{}{}
					defer func() { <-slots }()
					q := &question{title: "A made-up book", passage: c.Passage, idea: c.Idea, points: c.Points, text: c.Question}
					m, err := s.judge(context.Background(), 1, q, a.Text, kindAfter(1+i%3), kindAfter(i%3))
					mu.Lock()
					defer mu.Unlock()
					if err != nil {
						t.Errorf("%q: %v", a.Text, err)
						return
					}
					flag := "  "
					if m.Mark == a.Mark {
						same++
					} else {
						flag = "≠ "
					}
					if a.Mark == Missed && m.Mark == GotIt {
						passed++
					}
					t.Logf("%s%s (want %s) %s\n   answer: %s\n   says: %s\n   next: %s", flag, m.Mark, a.Mark, c.Question, a.Text, m.Feedback, m.Next)
				})
			}
		}
		wg.Wait()
		t.Logf("=== %s: %d of %d as expected, %d wrong ones passed; $%.5f, slowest %.1f s", ai.model, same, all, passed, ai.cost, ai.slowest.Seconds())
		if same < 27 || passed > 0 {
			t.Errorf("below the gate")
		}
	})
}

// TestLivePreparing prints the ideas and questions made of eight real passages and four
// fragments, to be read by a person.
func TestLivePreparing(t *testing.T) {
	live(t, func(t *testing.T, ai *liveAI) {
		var list []string
		readData(t, "passages.json", &list)
		ask := ideasAsk{Book: "A made-up book", Authors: []string{"A. Writer"}}
		for i, p := range list {
			ask.Passages = append(ask.Passages, askPassage{N: i + 1, Text: p})
		}
		a, err := ai.Ask(context.Background(), 1, decode.Question{System: ideasPrompt, User: toJSON(ask), Name: "ideas", Schema: ideasSchema, MaxTokens: 12000})
		if err != nil {
			t.Fatal(err)
		}
		var reply struct {
			Items []struct {
				N              int
				Keep           bool
				Idea, Question string
				Hide           []string `json:"words_to_hide"`
			}
		}
		if err := readJSON(a.Content, &reply); err != nil {
			t.Fatal(err)
		}
		if len(reply.Items) != len(list) {
			t.Errorf("%d items for %d passages", len(reply.Items), len(list))
		}
		for _, it := range reply.Items {
			p := list[it.N-1]
			out := fmt.Sprintf("%d keep=%v %s\n   idea: %s\n   asks: %s\n   hint: %s", it.N, it.Keep, p, it.Idea, it.Question, hint(p, cleanHide(p, it.Hide)))
			t.Log(out)
			if it.Keep != (it.N <= 8) {
				t.Errorf("passage %d: keep = %v", it.N, it.Keep)
			}
		}
		t.Logf("=== %s: $%.5f in %.1f s", ai.model, ai.cost, ai.slowest.Seconds())
	})
}

// TestLiveFairness prints the questions made of 24 highlights beside their neighbours, three times
// over, as the model's answers vary: 8 good alone, 8 that need their neighbours, 8 that hold
// nothing fair to ask. A person reads whether each question has one fair answer.
func TestLiveFairness(t *testing.T) {
	live(t, func(t *testing.T, ai *liveAI) {
		var list []struct {
			Want, Text    string
			Before, After []string
		}
		readData(t, "highlights.json", &list)
		var mu sync.Mutex
		wrong, right := 0, 0
		for round := range 3 {
			t.Run(fmt.Sprint(round+1), func(t *testing.T) {
				t.Parallel()
				kept := map[string]int{}
				for start := 0; start < len(list); start += 12 { // mixed, as a book's are
					ask := ideasAsk{Book: "A made-up book", Authors: []string{"A. Writer"}}
					for n := range 12 {
						p := list[(start/12+n*2)%len(list)]
						ask.Passages = append(ask.Passages, askPassage{N: n + 1, Text: p.Text, nearby: nearby{p.Before, p.After}})
					}
					items, err := (&Service{ai: ai}).ideas(context.Background(), 1, ask)
					if err != nil {
						t.Error(err)
						return
					}
					for _, it := range items {
						p := list[(start/12+(it.N-1)*2)%len(list)]
						if it.Keep {
							kept[p.Want]++
						}
						t.Logf("%s keep=%v | %s\n   asks: %s\n   points: %q", p.Want, it.Keep, p.Text, it.Question, it.Points)
					}
				}
				t.Logf("=== kept %d of 8 good, %d of 8 that need neighbours, %d of 8 to skip", kept["keep"], kept["context"], kept["skip"])
				mu.Lock()
				defer mu.Unlock()
				wrong, right = wrong+kept["skip"], right+kept["keep"]+kept["context"]
			})
		}
		t.Cleanup(func() {
			t.Logf("=== %s: kept %d of 48 worth keeping and %d of 24 not; $%.4f, slowest %.1f s", ai.model, right, wrong, ai.cost, ai.slowest.Seconds())
			if wrong > 3 || right < 42 {
				t.Error("below the gate")
			}
		})
	})
}

// TestLiveUnmentioned: a fair answer to a loose question isn't Missed only because the passage
// makes another point.
func TestLiveUnmentioned(t *testing.T) {
	live(t, func(t *testing.T, ai *liveAI) {
		var cases []struct {
			Passage, Idea, Question, Answer string
			Points                          []string
		}
		readData(t, "unmentioned.json", &cases)
		var missed atomic.Int32
		t.Cleanup(func() {
			if n := missed.Load(); n > 2 {
				t.Errorf("%d of 21 fair answers missed", n)
			}
		})
		for round := range 3 {
			for _, c := range cases {
				t.Run(fmt.Sprint(round+1), func(t *testing.T) {
					t.Parallel()
					q := &question{title: "A made-up book", passage: c.Passage, idea: c.Idea, points: c.Points, text: c.Question}
					m, err := (&Service{ai: ai}).judge(context.Background(), 1, q, c.Answer, Explain, Recall)
					if err != nil {
						t.Fatal(err)
					}
					t.Logf("%s | %s | %s\n   says: %s\n   next: %s", m.Mark, c.Question, c.Answer, m.Feedback, m.Next)
					if m.Mark != Partly {
						missed.Add(1)
					}
				})
			}
		}
	})
}

// TestLiveRejected prints what is asked in place of questions the reader called bad. A person
// reads whether each asks for something else.
func TestLiveRejected(t *testing.T) {
	live(t, func(t *testing.T, ai *liveAI) {
		var list []struct {
			Want, Text    string
			Before, After []string
		}
		readData(t, "highlights.json", &list)
		s := &Service{ai: ai}
		ask := ideasAsk{Book: "A made-up book", Authors: []string{"A. Writer"}}
		for _, h := range list {
			if h.Want != "skip" {
				ask.Passages = append(ask.Passages, askPassage{N: len(ask.Passages) + 1, Text: h.Text, nearby: nearby{Before: h.Before, After: h.After}})
			}
		}
		for round := range 3 {
			items, err := s.ideas(context.Background(), 1, ask)
			if err != nil {
				t.Fatal(err)
			}
			kept := 0
			for _, it := range items {
				if !it.Keep || it.N < 1 || it.N > len(ask.Passages) {
					continue
				}
				kept++
				p := &ask.Passages[it.N-1]
				for _, r := range p.Rejected {
					if strings.EqualFold(r, it.Question) {
						t.Errorf("asked again: %s", r)
					}
				}
				p.Rejected = append(p.Rejected, it.Question)
			}
			t.Logf("round %d: kept %d of %d", round+1, kept, len(ask.Passages))
		}
		for _, p := range ask.Passages {
			t.Logf("%s\n   - %s", p.Text, strings.Join(p.Rejected, "\n   - "))
		}
		t.Logf("=== %s: $%.4f, slowest %.1f s", ai.model, ai.cost, ai.slowest.Seconds())
	})
}
