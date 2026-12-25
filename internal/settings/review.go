package settings

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

// ReviewDailyCalls is how many AI calls Review may make for a reader a day (UTC) on the community
// key. Counted apart from pages, so reviewing never uses up free pages.
const ReviewDailyCalls = 30

var (
	// ErrReviewLimit: today's community calls are used up, and the reader has no key of their own.
	ErrReviewLimit = errors.New("review: today's free AI calls are used up")
	// ErrReviewUnavailable: neither the community key nor a key of the reader's own can be used.
	ErrReviewUnavailable = errors.New("review: no key to ask with")
)

// asker is a decoder that also answers questions about text (decode.OpenRouter).
type asker interface {
	Ask(ctx context.Context, key, model string, q decode.Question) (*decode.Answer, error)
}

// Ask puts a question from Review to the AI: with the community key first, then with the reader's
// own key and model. The community key is left alone once its credit is low (lowAt), so the last
// of it reads pages. Neither the question nor the answer is logged.
func (s *Service) Ask(ctx context.Context, userID int64, q decode.Question) (*decode.Answer, error) {
	ai, ok := s.decoders["openrouter"].(asker)
	if !ok {
		return nil, ErrReviewUnavailable
	}
	why := ErrReviewUnavailable
	if c := s.community; c != nil && c.hasAtLeast(ctx, lowAt) {
		claimed, err := s.store.claimReviewCall(ctx, userID, s.day(), ReviewDailyCalls)
		if err != nil {
			return nil, err
		}
		if !claimed {
			why = ErrReviewLimit
		} else {
			a, err := s.ask(ctx, ai, "community", userID, c.key, c.model, q)
			if err == nil {
				c.spent(a.Cost)
				return a, nil
			}
			why = err
			if errors.Is(err, decode.ErrCredit) || errors.Is(err, decode.ErrKeyInvalid) {
				c.ranOut()
				why = ErrReviewUnavailable // the community key's trouble, never "your key"
			}
		}
	}
	row, err := s.store.get(ctx, userID)
	if err != nil {
		return nil, err
	}
	key, err := s.key(userID, row)
	if err != nil || key == "" {
		return nil, why
	}
	return s.ask(ctx, ai, "own", userID, key, row.orDefault().model, q)
}

func (s *Service) ask(ctx context.Context, ai asker, source string, userID int64, key, model string, q decode.Question) (*decode.Answer, error) {
	start := time.Now()
	a, err := ai.Ask(ctx, key, model, q)
	took := time.Since(start).Round(100 * time.Millisecond)
	if err != nil {
		log.Printf("review: user %d, %s %s, %s: failed after %v (%v)", userID, source, model, q.Name, took, err)
		return nil, err
	}
	log.Printf("review: user %d, %s %s, %s in %v, $%.5f (%d in, %d out tokens)",
		userID, source, model, q.Name, took, a.Cost, a.InputTokens, a.OutputTokens)
	return a, nil
}
