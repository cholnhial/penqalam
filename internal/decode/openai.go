package decode

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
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

// DefaultModel is the recommended model (see design.md for the comparison).
const DefaultModel = "gpt-5.5"

// Fallback is offered when OpenAI can't be asked which models a key can use.
var Fallback = []string{"gpt-5.5", "gpt-5.4-mini", "gpt-4.1"}

var (
	gptModel = regexp.MustCompile(`^gpt-(\d+(?:\.\d+)*)`)
	oModel   = regexp.MustCompile(`^o(\d+)`)
	snapshot = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}$`)
	// Models that can't read a photo, answer in the page's JSON, or finish within the timeout.
	notForPages = []string{"audio", "realtime", "tts", "transcribe", "search", "image", "embedding",
		"moderation", "-chat", "-pro", "codex", "deep-research"}
)

// PhotoModel says whether a model from GET /v1/models can read a page: GPT-4.1, GPT-4o and every
// later GPT, and o3/o4 and later, without dated snapshots or models made for something else.
func PhotoModel(id string) bool {
	if snapshot.MatchString(id) || id == "o3-mini" {
		return false
	}
	for _, s := range notForPages {
		if strings.Contains(id, s) {
			return false
		}
	}
	if m := gptModel.FindStringSubmatch(id); m != nil {
		v := version(m[1])
		return slices.Compare(v, []int{4, 1}) >= 0 || strings.HasPrefix(id, "gpt-4o")
	}
	if m := oModel.FindStringSubmatch(id); m != nil {
		return version(m[1])[0] >= 3
	}
	return false
}

func version(s string) []int {
	var v []int
	for _, p := range strings.Split(s, ".") {
		n := 0
		fmt.Sscanf(p, "%d", &n)
		v = append(v, n)
	}
	return v
}

// sortModels puts DefaultModel first, then GPT models newest first, then o-series newest
// first; within one version the plain name comes before its variants (gpt-5.4, gpt-5.4-mini).
func sortModels(ids []string) {
	rank := func(id string) (def bool, gpt bool, v []int) {
		if m := gptModel.FindStringSubmatch(id); m != nil {
			return id == DefaultModel, true, version(m[1])
		}
		if m := oModel.FindStringSubmatch(id); m != nil {
			return id == DefaultModel, false, version(m[1])
		}
		return id == DefaultModel, false, nil
	}
	slices.SortStableFunc(ids, func(a, b string) int {
		da, ga, va := rank(a)
		db, gb, vb := rank(b)
		switch {
		case da != db:
			if da {
				return -1
			}
			return 1
		case ga != gb:
			if ga {
				return -1
			}
			return 1
		}
		if c := slices.Compare(vb, va); c != 0 {
			return c
		}
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
}

// OpenAI decodes pages with OpenAI's Responses API, using the reader's own key.
type OpenAI struct {
	BaseURL string // e.g. https://api.openai.com; tests point it at a fake
	HTTP    *http.Client
	Timeout time.Duration
	// Detail is the image detail sent to OpenAI ("high"; tests may try others).
	Detail string
}

func NewOpenAI(baseURL string) *OpenAI {
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	return &OpenAI{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: &http.Client{}, Timeout: 55 * time.Second, Detail: "high"}
}

func (o *OpenAI) Name() string { return "openai" }

// reasoning models take an effort; reading a page needs little. Every model after GPT-4 reasons;
// one that turns the setting down is asked again without it (see Decode).
func reasoning(model string) bool {
	return !strings.HasPrefix(model, "gpt-4")
}

// errNoReasoning: the model doesn't take a reasoning effort.
var errNoReasoning = errors.New("decode: model takes no reasoning effort")

func (o *OpenAI) Decode(ctx context.Context, jpeg []byte, opts Options) (*Page, error) {
	model := opts.Model
	if model == "" {
		model = DefaultModel
	}
	body := map[string]any{
		"model":        model,
		"instructions": Prompt,
		"input": []any{map[string]any{
			"role": "user",
			"content": []any{
				map[string]any{"type": "input_text", "text": "Transcribe this page."},
				map[string]any{"type": "input_image", "detail": o.Detail, "image_url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)},
			},
		}},
		"text":              map[string]any{"format": map[string]any{"type": "json_schema", "name": "page", "strict": true, "schema": schema}},
		"max_output_tokens": 16000,
		"store":             false,
	}
	if reasoning(model) {
		body["reasoning"] = map[string]any{"effort": "low"}
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	var resp struct {
		Status            string `json:"status"`
		IncompleteDetails *struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Refusal string `json:"refusal"`
			} `json:"content"`
		} `json:"output"`
	}
	send := func() error {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		return o.call(ctx, http.MethodPost, "/v1/responses", opts.Key, raw, &resp)
	}
	err := send()
	if errors.Is(err, errNoReasoning) && body["reasoning"] != nil {
		delete(body, "reasoning")
		err = send()
	}
	if errors.Is(err, errNoReasoning) {
		err = fmt.Errorf("%w: OpenAI answered 400 (reasoning)", ErrFailed)
	}
	if err != nil {
		return nil, err
	}
	if resp.Status == "incomplete" {
		reason := ""
		if resp.IncompleteDetails != nil {
			reason = resp.IncompleteDetails.Reason
		}
		if reason == "content_filter" {
			return nil, ErrFiltered
		}
		return nil, fmt.Errorf("%w: answer cut short (%s)", ErrFailed, reason)
	}
	var text string
	for _, item := range resp.Output {
		if item.Type != "message" {
			continue
		}
		for _, c := range item.Content {
			switch c.Type {
			case "output_text":
				text += c.Text
			case "refusal":
				return nil, fmt.Errorf("%w: refused", ErrFailed)
			}
		}
	}
	var mp modelPage
	if err := json.Unmarshal([]byte(text), &mp); err != nil {
		return nil, fmt.Errorf("%w: unreadable answer", ErrFailed)
	}
	return mp.page(model), nil
}

func (mp *modelPage) page(model string) *Page {
	p := &Page{Rotation: mp.Rotation, Engine: "openai", Model: model, Blocks: []Block{}}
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
	brokenWord = regexp.MustCompile(`(\p{L})[-\x{00AD}\x{2010}]\s*\n\s*(\p{Ll})`)
	lineBreak  = regexp.MustCompile(`[ \t]*\n\s*`)
)

// unwrap undoes printed line breaks the model kept: a word hyphenated at a line end is joined
// ("sci-\nence" → "science"), and other line breaks become spaces.
func unwrap(s string) string {
	s = brokenWord.ReplaceAllString(s, "$1$2")
	return lineBreak.ReplaceAllString(s, " ")
}

func plain(b Block) string {
	var s strings.Builder
	for _, r := range b.Runs {
		s.WriteString(r.Text)
	}
	return s.String()
}

// CheckKey asks OpenAI which models the key can use: ErrKeyInvalid when it's refused.
// Returns the models the key has that can read a page (PhotoModel), DefaultModel first.
func (o *OpenAI) CheckKey(ctx context.Context, key string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := o.call(ctx, http.MethodGet, "/v1/models", key, nil, &resp); err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, m := range resp.Data {
		have[m.ID] = true
	}
	out := []string{}
	for id := range have {
		if PhotoModel(id) {
			out = append(out, id)
		}
	}
	sortModels(out)
	return out, nil
}

// call sends a request with the key and decodes the JSON answer into v. Errors never include
// the key, the request or the answer's text.
func (o *OpenAI) call(ctx context.Context, method, path, key string, body []byte, v any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, o.BaseURL+path, rd)
	if err != nil {
		return fmt.Errorf("%w: request", ErrFailed)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := o.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ErrTimeout
		}
		return fmt.Errorf("%w: couldn't reach OpenAI", ErrFailed)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ErrTimeout
		}
		return fmt.Errorf("%w: reading the answer", ErrFailed)
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Code  string `json:"code"`
				Type  string `json:"type"`
				Param string `json:"param"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		switch {
		case res.StatusCode == http.StatusBadRequest && strings.HasPrefix(e.Error.Param, "reasoning"):
			return errNoReasoning
		case res.StatusCode == http.StatusUnauthorized:
			return ErrKeyInvalid
		case res.StatusCode == http.StatusTooManyRequests:
			return ErrQuota
		case e.Error.Code == "model_not_found" || res.StatusCode == http.StatusNotFound:
			return ErrModel
		default:
			return fmt.Errorf("%w: OpenAI answered %d (%s)", ErrFailed, res.StatusCode, e.Error.Code)
		}
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: unreadable answer", ErrFailed)
	}
	return nil
}
