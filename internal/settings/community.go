package settings

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

// Balancer tells how many dollars an OpenRouter key can still spend.
type Balancer interface {
	Balance(ctx context.Context, key string) (float64, error)
}

// Community is the community reader (Stage 6): Penqalam's shared OpenRouter key
// (OPENROUTER_COMMUNITY_API_KEY), which reads pages before a reader's own key, with
// decode.CommunityModel, up to a daily number of pages per reader. Before each read it checks
// that the key's account has enough credit left.
type Community struct {
	key     string
	model   string
	daily   int     // pages per reader per day (UTC)
	reserve float64 // dollars kept back: below this, the community key isn't used
	every   time.Duration
	bal     Balancer
	now     func() time.Time

	mu      sync.Mutex
	left    float64 // dollars, as last asked, less the cost of reads since
	known   bool
	checked time.Time
	empty   bool // OpenRouter said the credit is gone; until the next check
}

// NewCommunity returns the community reader, or nil (off) when there is no key.
func NewCommunity(key string, bal Balancer) *Community {
	if key == "" {
		return nil
	}
	return &Community{
		key: key, model: decode.CommunityModel, daily: decode.CommunityDailyPages,
		reserve: 0.10, every: time.Minute, bal: bal, now: time.Now,
	}
}

var (
	errCommunityLimit = errors.New("community: today's free pages are used up")
	errCommunityEmpty = errors.New("community: not enough credit")
)

// hasCredit reports whether the community key has enough credit for a read. The balance is
// asked for at most once a minute; in between, each read's cost is taken off. When it can't be
// asked, the last answer stands, and with none yet the read goes ahead (a 402 is the backstop).
func (c *Community) hasCredit(ctx context.Context) bool { return c.hasAtLeast(ctx, c.reserve) }

// hasAtLeast is hasCredit with another floor.
func (c *Community) hasAtLeast(ctx context.Context, dollars float64) bool {
	c.mu.Lock()
	due := c.checked.IsZero() || c.now().Sub(c.checked) >= c.every
	if due {
		c.checked = c.now() // one asker at a time; the others use the last answer
	}
	c.mu.Unlock()
	if due {
		left, err := c.bal.Balance(ctx, c.key)
		c.mu.Lock()
		if err != nil {
			log.Printf("community: balance: %v", err)
		} else {
			c.left, c.known, c.empty = left, true, false
			if left < c.reserve {
				log.Printf("community: credit low: $%.2f left", left)
			}
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.empty && (!c.known || c.left >= dollars)
}

// lowAt is the balance, in dollars, under which health reports the free reader's credit as low:
// about 800 Haiku pages, time to top up before readers fall back to the phone.
const lowAt = 2.0

// status is the free reader's credit for /api/health: "ok", "low" (under $2), "empty" (under the
// reserve, so pages go to readers' own keys or phones) or "unknown" (the balance can't be had).
func (c *Community) status(ctx context.Context) string {
	ok := c.hasCredit(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case !ok:
		return "empty"
	case !c.known:
		return "unknown"
	case c.left < lowAt:
		return "low"
	default:
		return "ok"
	}
}

// Health reports the free reader for /api/health, so an uptime monitor can watch its credit.
func (s *Service) Health(ctx context.Context) map[string]string {
	if s.community == nil {
		return map[string]string{"community": "off"}
	}
	return map[string]string{"community": s.community.status(ctx)}
}

// spent takes a read's cost off the balance.
func (c *Community) spent(cost float64) {
	c.mu.Lock()
	c.left -= cost
	c.mu.Unlock()
}

// ranOut marks the credit gone until the next check.
func (c *Community) ranOut() {
	c.mu.Lock()
	c.empty = true
	c.mu.Unlock()
}

// communityView is what the app is told about the community reader.
type communityView struct {
	On        bool   `json:"on"`
	Model     string `json:"model,omitempty"`
	ModelName string `json:"modelName,omitempty"`
	Daily     int    `json:"daily,omitempty"`
	Left      int    `json:"left"`
	// Available: a page read now would go to the community key (pages left, and credit).
	Available bool `json:"available"`
}

func (s *Service) day() string { return s.now().UTC().Format("2006-01-02") }

// communityLeft is how many community pages the reader has left today.
func (s *Service) communityLeft(ctx context.Context, userID int64) int {
	if s.community == nil {
		return 0
	}
	used, err := s.store.communityPages(ctx, userID, s.day())
	if err != nil {
		log.Printf("community: usage: %v", err)
		return 0
	}
	return max(s.community.daily-used, 0)
}

func (s *Service) communityView(ctx context.Context, userID int64) communityView {
	c := s.community
	if c == nil {
		return communityView{}
	}
	v := communityView{On: true, Model: c.model, ModelName: c.model, Daily: c.daily, Left: s.communityLeft(ctx, userID)}
	for _, m := range decode.Models {
		if m.ID == c.model {
			v.ModelName = m.Name
		}
	}
	v.Available = v.Left > 0 && c.hasCredit(ctx)
	return v
}

// readCommunity reads the page with the community key, when the reader has pages left today
// and the key has credit. Every read that reaches OpenRouter counts, as a failed one costs too.
func (s *Service) readCommunity(ctx context.Context, userID int64, img []byte, highlights bool) (*decode.Page, error) {
	c := s.community
	if !c.hasCredit(ctx) {
		return nil, errCommunityEmpty
	}
	ok, err := s.store.claimCommunityPage(ctx, userID, s.day(), c.daily)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errCommunityLimit
	}
	dec := s.decoders["openrouter"]
	start := s.now()
	page, err := dec.Decode(ctx, img, decode.Options{Key: c.key, Model: c.model, Highlights: highlights})
	took := time.Since(start).Round(100 * time.Millisecond)
	if err != nil {
		_, code, _ := explainCommunity(err)
		log.Printf("decode: user %d, community %s: %s after %v (%v)", userID, c.model, code, took, err)
		if errors.Is(err, decode.ErrCredit) || errors.Is(err, decode.ErrKeyInvalid) {
			c.ranOut()
			if errors.Is(err, decode.ErrKeyInvalid) {
				log.Printf("community: OpenRouter refused the community key; check OPENROUTER_COMMUNITY_API_KEY")
			}
		}
		return nil, err
	}
	c.spent(page.Cost)
	page.Source = "community"
	log.Printf("decode: user %d, community %s: %d blocks in %v, $%.5f (%d in, %d out tokens)",
		userID, page.Model, len(page.Blocks), took, page.Cost, page.InputTokens, page.OutputTokens)
	return page, nil
}

// explainCommunity explains a community read that failed, for a reader with no key of their
// own: the community key's troubles are Penqalam's, never "your key".
func explainCommunity(err error) (int, string, string) {
	switch {
	case errors.Is(err, errCommunityLimit):
		return 409, "community_limit", "You’ve read today’s free pages. Add your own OpenRouter key in Settings to read more."
	case errors.Is(err, errCommunityEmpty), errors.Is(err, decode.ErrCredit), errors.Is(err, decode.ErrKeyInvalid):
		return 409, "community_empty", "The free reader’s credit has run out for now."
	case errors.Is(err, decode.ErrFiltered), errors.Is(err, decode.ErrQuota), errors.Is(err, decode.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return explain(err)
	default:
		return 502, "decode_failed", "The model couldn't read the page."
	}
}
