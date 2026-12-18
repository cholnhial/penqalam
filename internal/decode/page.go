package decode

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PromptVersion changes whenever Prompt does, so results can be compared across versions.
const PromptVersion = 2

// Prompt asks for the page as rich text in the book's own format and style.
const Prompt = `You transcribe a photographed page of a printed book into digital text, as it would appear in an ebook of the same book.

The photo is as taken: it may show the table, fingers, shadows, a curved page, and part or all of the facing page. Read only the page most in view (the one the photo is centred on), all of it, top to bottom, including text in shadow or near the edges.

Transcribe the printed text of that page exactly as printed: the same words, spelling and punctuation, in reading order. Do not correct, modernise, summarise, translate or add anything.

Keep the book's format and style:
- One block per paragraph, heading, block quotation, verse stanza, list item or footnote. A paragraph that starts with a first-line indent has indent true. A paragraph continuing from the previous page (no indent, at the top) has indent false.
- Keep italic, bold and small capitals as runs with those flags. Footnote markers (small raised numbers or symbols) are their own run with sup true.
- Curly quotes, apostrophes, dashes and ellipses as printed.
- Words broken with a hyphen at the end of a line are joined into one word ("sci-" + "ence" = "science"). Hyphens that belong to the word stay ("two-hundred-year").
- The running head (the book or chapter title printed at the top) and the page number go in running_head and page_number, not in the blocks.

Leave out: the facing page or any other page, text showing through from the other side of the paper, fingers, the table, handwriting, and highlighter or pen marks (transcribe the printed words under them as normal).

If no printed text can be read, return no blocks.

rotation: how many degrees the photo must be turned clockwise for the text to be upright (0, 90, 180 or 270).`

// schema is the strict JSON schema the model answers in.
var schema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"running_head", "page_number", "rotation", "blocks"},
	"properties": map[string]any{
		"running_head": map[string]any{"type": []string{"string", "null"}},
		"page_number":  map[string]any{"type": []string{"string", "null"}},
		"rotation":     map[string]any{"type": "integer", "enum": []int{0, 90, 180, 270}},
		"blocks": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"kind", "align", "indent", "runs"},
				"properties": map[string]any{
					"kind":   map[string]any{"type": "string", "enum": Kinds},
					"align":  map[string]any{"type": "string", "enum": []string{"left", "center"}},
					"indent": map[string]any{"type": "boolean"},
					"runs": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []string{"text", "italic", "bold", "small_caps", "sup"},
							"properties": map[string]any{
								"text":       map[string]any{"type": "string"},
								"italic":     map[string]any{"type": "boolean"},
								"bold":       map[string]any{"type": "boolean"},
								"small_caps": map[string]any{"type": "boolean"},
								"sup":        map[string]any{"type": "boolean"},
							},
						},
					},
				},
			},
		},
	},
}

// modelPage is the model's answer, in the schema's names.
type modelPage struct {
	RunningHead *string `json:"running_head"`
	PageNumber  *string `json:"page_number"`
	Rotation    int     `json:"rotation"`
	Blocks      []struct {
		Kind   string `json:"kind"`
		Align  string `json:"align"`
		Indent bool   `json:"indent"`
		Runs   []struct {
			Text      string `json:"text"`
			Italic    bool   `json:"italic"`
			Bold      bool   `json:"bold"`
			SmallCaps bool   `json:"small_caps"`
			Sup       bool   `json:"sup"`
		} `json:"runs"`
	} `json:"blocks"`
}

func (mp *modelPage) page(model string) *Page {
	p := &Page{Rotation: mp.Rotation, Engine: "openrouter", Model: model, Blocks: []Block{}}
	if mp.RunningHead != nil {
		p.RunningHead = strings.TrimSpace(*mp.RunningHead)
	}
	if mp.PageNumber != nil {
		p.PageNumber = strings.TrimSpace(*mp.PageNumber)
	}
	if !slices.Contains([]int{0, 90, 180, 270}, p.Rotation) {
		p.Rotation = 0
	}
	for _, b := range mp.Blocks {
		blk := Block{Kind: b.Kind, Indent: b.Indent}
		prev := ' ' // the character before the run, so quotes curl the right way across runs
		if !slices.Contains(Kinds, blk.Kind) {
			blk.Kind = Paragraph
		}
		if b.Align == "center" {
			blk.Align = "center"
		}
		for _, r := range b.Runs {
			text := r.Text
			if blk.Kind != Verse {
				text = unwrap(text)
			}
			if text == "" {
				continue
			}
			text = curl(text, prev)
			prev, _ = utf8.DecodeLastRuneInString(text)
			blk.Runs = append(blk.Runs, Run{Text: text, Italic: r.Italic, Bold: r.Bold, SmallCaps: r.SmallCaps, Sup: r.Sup})
		}
		if len(blk.Runs) == 0 {
			continue
		}
		// Some models repeat the running head as the first block.
		if len(p.Blocks) == 0 && p.RunningHead != "" && strings.EqualFold(strings.TrimSpace(plain(blk)), p.RunningHead) {
			continue
		}
		p.Blocks = append(p.Blocks, blk)
	}
	return p
}

var (
	spaces     = regexp.MustCompile(` {2,}`)
	brokenWord = regexp.MustCompile(`(\p{L})[-\x{00AD}\x{2010}]\s*\n\s*(\p{Ll})`)
	lineBreak  = regexp.MustCompile(`[ \t]*\n\s*`)
)

// unwrap undoes printed line breaks the model kept: a word hyphenated at a line end is joined
// ("sci-\nence" → "science"), and other line breaks become spaces.
func unwrap(s string) string {
	s = brokenWord.ReplaceAllString(s, "$1$2")
	return spaces.ReplaceAllString(lineBreak.ReplaceAllString(s, " "), " ")
}

// curl turns typewriter quotes into the book's curly ones, as some models type them straight:
// an apostrophe or a quote after a letter, digit or punctuation closes (’ ”), and one after a
// space, an opening bracket or a dash opens (‘ “). prev is the character before s.
func curl(s string, prev rune) string {
	if !strings.ContainsAny(s, `'"`) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		opens := unicode.IsSpace(prev) || strings.ContainsRune("([{—–‘“", prev)
		switch {
		case r == '\'' && opens:
			r = '‘'
		case r == '\'':
			r = '’'
		case r == '"' && opens:
			r = '“'
		case r == '"':
			r = '”'
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

func plain(b Block) string {
	var s strings.Builder
	for _, r := range b.Runs {
		s.WriteString(r.Text)
	}
	return s.String()
}
