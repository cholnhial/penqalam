// Package decode turns a photographed book page into a digital page: blocks of styled text, as
// in an ebook. Decoders are pluggable; each one fills the same Page. The web app also has an
// on-device decoder (Tesseract), used when the reader has no key or a decoder here fails.
package decode

import (
	"context"
	"errors"
	"fmt"
)

// Page is a decoded book page. It mirrors PageDoc in web/src/lib/capture/doc.ts.
type Page struct {
	Blocks      []Block `json:"blocks"`
	RunningHead string  `json:"runningHead,omitempty"`
	PageNumber  string  `json:"pageNumber,omitempty"`
	// Rotation is how far, clockwise in degrees, the photo must turn to be upright.
	Rotation int    `json:"rotation"`
	Engine   string `json:"engine"`
	Model    string `json:"model,omitempty"`
	// Source is whose key read the page: "community" (Penqalam's shared key) or "own".
	Source string `json:"source,omitempty"`
	// Usage as OpenRouter reported it. Kept on the server for logs; never sent to the browser.
	Cost         float64 `json:"-"` // US dollars
	InputTokens  int     `json:"-"`
	OutputTokens int     `json:"-"`
}

// Block kinds.
const (
	Heading   = "heading"
	Paragraph = "paragraph"
	Quote     = "quote"
	Verse     = "verse"
	List      = "list"
	Footnote  = "footnote"
)

var Kinds = []string{Heading, Paragraph, Quote, Verse, List, Footnote}

type Block struct {
	Kind   string `json:"kind"`
	Runs   []Run  `json:"runs"`
	Indent bool   `json:"indent,omitempty"`
	Align  string `json:"align,omitempty"` // "" (left) or "center"
}

// Run is a stretch of text in one style.
type Run struct {
	Text      string `json:"text"`
	Italic    bool   `json:"italic,omitempty"`
	Bold      bool   `json:"bold,omitempty"`
	SmallCaps bool   `json:"smallCaps,omitempty"`
	Sup       bool   `json:"sup,omitempty"`
	// Highlight is the colour of the highlighter ink over it (Colours), when asked for.
	Highlight string `json:"highlight,omitempty"`
}

// Options for one decode.
type Options struct {
	Key   string // the reader's own API key
	Model string
	// Highlights: also report the reader's highlighter marks (HighlightPrompt).
	Highlights bool
}

// Decoder reads a page photo (JPEG bytes).
type Decoder interface {
	Name() string
	Decode(ctx context.Context, jpeg []byte, opts Options) (*Page, error)
}

// Errors decoders return, so callers can explain them. Anything else is a plain failure.
var (
	ErrKeyInvalid = errors.New("the key was refused")
	ErrQuota      = errors.New("out of credit or rate-limited")
	ErrModel      = errors.New("the model isn't available to this key")
	ErrTimeout    = errors.New("no answer in time")
	ErrFailed     = errors.New("the page couldn't be read")
	ErrCredit     = errors.New("out of credit")
	// ErrCutShort: the answer ran past the length allowed. Asking the same again won't help.
	ErrCutShort = fmt.Errorf("%w: answer cut short (length)", ErrFailed)
	// ErrNoProvider: no provider can serve the model without keeping the page.
	ErrNoProvider = errors.New("no provider can read it without keeping the page")
	// ErrFiltered: the model's safety filter stopped on the page's text. OpenAI's models do this
	// on some book pages (a quotation about burning, p. 164 of The Righteous Mind; Stage 3c.1).
	ErrFiltered = errors.New("the model's safety filter stopped on the page's text")
)

// Registry holds the decoders by name.
type Registry map[string]Decoder

func (r Registry) Add(d Decoder) { r[d.Name()] = d }

// Markdown is the page as Markdown-like text: *italic*, **bold**, ^sup^, ==yellow:highlighted==, and blocks separated
// by blank lines (quotations start with "> "). For logs, tests and comparisons.
func Markdown(p *Page) string {
	var b []byte
	for i, blk := range p.Blocks {
		if i > 0 {
			b = append(b, "\n\n"...)
		}
		switch blk.Kind {
		case Quote, Verse:
			b = append(b, "> "...)
		case Heading:
			b = append(b, "## "...)
		case Footnote:
			b = append(b, "[note] "...)
		}
		for _, r := range blk.Runs {
			t := r.Text
			if r.Sup {
				t = "^" + t + "^"
			}
			if r.Italic {
				t = "*" + t + "*"
			}
			if r.Bold {
				t = "**" + t + "**"
			}
			if r.Highlight != "" {
				t = "==" + r.Highlight + ":" + t + "=="
			}
			b = append(b, t...)
		}
	}
	return string(b)
}
