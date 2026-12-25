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
	"strings"
	"time"
)

// Model is one model offered in Settings.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// Models offered in Settings, in this order. Each read p. 164 of The Righteous Mind in full
// (the page OpenAI's filter stops on) and p. 135 exactly, in time; see design.md, Stage 3d.
var Models = []Model{
	{ID: "anthropic/claude-sonnet-5.5", Name: "Claude Sonnet 5.5"},
	{ID: "google/gemini-3.5-flash", Name: "Gemini 3.5 Flash", Note: "fast, low cost"},
	{ID: "anthropic/claude-haiku-5.5", Name: "Claude Haiku 5.5", Note: "lowest cost"},
	{ID: "google/gemini-4-hydrogen", Name: "Gemini 4 Hydrogen"},
	{ID: "anthropic/claude-opus-5.5", Name: "Claude Opus 5.5", Note: "most careful, costs more"},
}

// The community reader: Penqalam's shared OpenRouter key (OPENROUTER_COMMUNITY_API_KEY) reads
// pages first, with this model, up to CommunityDailyPages a reader a day. Haiku read both test
// pages word for word as Sonnet did, for about a tenth of the cost ($0.002 a page against
// $0.023 for p. 164; Stage 6).
const (
	CommunityModel      = "anthropic/claude-haiku-5.5"
	CommunityDailyPages = 30
)

// DefaultModel is the recommended model: as accurate as any in the benchmark, and the fastest.
const DefaultModel = "anthropic/claude-sonnet-5.5"

// ModelIDs lists the offered models' IDs, in order.
func ModelIDs() []string {
	ids := make([]string, len(Models))
	for i, m := range Models {
		ids[i] = m.ID
	}
	return ids
}

// OpenRouter decodes pages through OpenRouter's chat completions API, using the reader's own key.
// Only providers that don't store or train on the page are used (data_collection: deny).
type OpenRouter struct {
	BaseURL string // e.g. https://openrouter.ai; tests point it at a fake
	HTTP    *http.Client
	Timeout time.Duration
}

func NewOpenRouter(baseURL string) *OpenRouter {
	if baseURL == "" {
		baseURL = "https://openrouter.ai"
	}
	return &OpenRouter{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: &http.Client{}, Timeout: 55 * time.Second}
}

func (o *OpenRouter) Name() string { return "openrouter" }

// errNoReasoning: the model doesn't take a reasoning effort; Decode asks again without one.
var errNoReasoning = errors.New("decode: model takes no reasoning effort")

func (o *OpenRouter) Decode(ctx context.Context, jpeg []byte, opts Options) (*Page, error) {
	model := opts.Model
	if model == "" {
		model = DefaultModel
	}
	prompt, ask := Prompt, "Transcribe this page."
	if opts.Highlights {
		prompt, ask = HighlightPrompt, "Transcribe this page and report its highlighter marks."
	}
	a, err := o.complete(ctx, opts.Key, model, prompt, []any{
		map[string]any{"type": "text", "text": ask},
		map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)}},
	}, "page", pageSchema(opts.Highlights), 16000)
	if err != nil {
		return nil, err
	}
	mp, err := parsePage(a.Content)
	if err != nil {
		return nil, err
	}
	p := mp.page(model)
	p.Cost, p.InputTokens, p.OutputTokens = a.Cost, a.InputTokens, a.OutputTokens
	return p, nil
}

// Question asks a model for JSON about some text.
type Question struct {
	System, User string
	Name         string // the schema's name
	Schema       map[string]any
	MaxTokens    int
}

// Answer is a model's reply, with its usage as OpenRouter reported it.
type Answer struct {
	Content      string
	Model        string
	Cost         float64 // US dollars
	InputTokens  int
	OutputTokens int
}

// Ask puts a question about text to a model, under the same terms as a page.
func (o *OpenRouter) Ask(ctx context.Context, key, model string, q Question) (*Answer, error) {
	return o.complete(ctx, key, model, q.System, q.User, q.Name, q.Schema, q.MaxTokens)
}

// complete sends one chat completion that must answer in the schema. content is the user's
// message: text, or a list of parts.
func (o *OpenRouter) complete(ctx context.Context, key, model, system string, content any, name string, schema map[string]any, maxTokens int) (*Answer, error) {
	body := map[string]any{
		"model": model,
		"messages": []any{
			map[string]any{"role": "system", "content": system},
			map[string]any{"role": "user", "content": content},
		},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": name, "strict": true, "schema": schema}},
		// Never a provider that keeps or trains on the text, and only those that honour the schema.
		"provider":   map[string]any{"data_collection": "deny", "require_parameters": true},
		"reasoning":  map[string]any{"effort": "low"}, // reading a page needs little
		"max_tokens": maxTokens,
		"usage":      map[string]any{"include": true}, // the cost, for logs and the community budget
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	var resp struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int     `json:"prompt_tokens"`
			CompletionTokens int     `json:"completion_tokens"`
			Cost             float64 `json:"cost"`
		} `json:"usage"`
		Error *apiError `json:"error"`
	}
	send := func() error {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		return o.call(ctx, http.MethodPost, "/api/v1/chat/completions", key, raw, &resp)
	}
	err := send()
	if errors.Is(err, errNoReasoning) {
		delete(body, "reasoning")
		err = send()
		if errors.Is(err, errNoReasoning) {
			err = fmt.Errorf("%w: OpenRouter answered 400 (reasoning)", ErrFailed)
		}
	}
	if err != nil {
		return nil, err
	}
	if resp.Error != nil { // a provider error reported inside a 200
		return nil, resp.Error.err(resp.Error.Code)
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("%w: no answer", ErrFailed)
	}
	c := resp.Choices[0]
	switch {
	case c.FinishReason == "content_filter" || c.Message.Refusal != "":
		return nil, ErrFiltered
	case c.FinishReason == "length":
		return nil, fmt.Errorf("%w: answer cut short (length)", ErrFailed)
	case c.FinishReason == "error":
		return nil, fmt.Errorf("%w: the provider failed partway", ErrFailed)
	}
	return &Answer{Content: c.Message.Content, Model: model, Cost: resp.Usage.Cost,
		InputTokens: resp.Usage.PromptTokens, OutputTokens: resp.Usage.CompletionTokens}, nil
}

// parsePage reads the model's JSON, forgiving a code fence or a one-item array around it.
func parsePage(text string) (*modelPage, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	var mp modelPage
	if err := json.Unmarshal([]byte(text), &mp); err == nil {
		return &mp, nil
	}
	var list []modelPage
	if err := json.Unmarshal([]byte(text), &list); err == nil && len(list) == 1 {
		return &list[0], nil
	}
	return nil, fmt.Errorf("%w: unreadable answer", ErrFailed)
}

// CheckKey asks OpenRouter whether the key works (ErrKeyInvalid when it's refused) and which of
// the offered models it can use, in Models order. When the model list can't be had, every
// offered model is assumed.
func (o *OpenRouter) CheckKey(ctx context.Context, key string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var info struct {
		Data json.RawMessage `json:"data"`
	}
	if err := o.call(ctx, http.MethodGet, "/api/v1/key", key, nil, &info); err != nil {
		return nil, err
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := o.call(ctx, http.MethodGet, "/api/v1/models/user", key, nil, &list); err != nil {
		if errors.Is(err, ErrKeyInvalid) {
			return nil, err
		}
		return ModelIDs(), nil
	}
	have := map[string]bool{}
	for _, m := range list.Data {
		have[m.ID] = true
	}
	out := []string{}
	for _, m := range Models {
		if have[m.ID] {
			out = append(out, m.ID)
		}
	}
	return out, nil
}

// Balance is how many dollars the key can still spend: the account's credit left, or the key's
// own limit or budget when that is lower. It can be negative when the account is overdrawn.
func (o *OpenRouter) Balance(ctx context.Context, key string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var credits struct {
		Data struct {
			TotalCredits float64 `json:"total_credits"`
			TotalUsage   float64 `json:"total_usage"`
		} `json:"data"`
	}
	if err := o.call(ctx, http.MethodGet, "/api/v1/credits", key, nil, &credits); err != nil {
		return 0, err
	}
	left := credits.Data.TotalCredits - credits.Data.TotalUsage
	var info struct {
		Data struct {
			LimitRemaining  *float64 `json:"limit_remaining"`
			EffectiveBudget *struct {
				RemainingUSD *float64 `json:"remaining_usd"`
			} `json:"effective_budget"`
		} `json:"data"`
	}
	if err := o.call(ctx, http.MethodGet, "/api/v1/key", key, nil, &info); err != nil {
		return 0, err
	}
	if l := info.Data.LimitRemaining; l != nil && *l < left {
		left = *l
	}
	if b := info.Data.EffectiveBudget; b != nil && b.RemainingUSD != nil && *b.RemainingUSD < left {
		left = *b.RemainingUSD
	}
	return left, nil
}

// apiError is OpenRouter's error body: {"error":{"code":403,"message":"…","metadata":{…}}}.
type apiError struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	Metadata struct {
		Reasons     []string `json:"reasons"`
		ErrorType   string   `json:"error_type"`
		LimitSource string   `json:"limit_source"`
		Raw         any      `json:"raw"`
	} `json:"metadata"`
}

// err maps an error to the decode errors. It never includes the message text, which can quote
// the request.
func (e *apiError) err(status int) error {
	msg := strings.ToLower(e.Message + " " + fmt.Sprint(e.Metadata.Raw))
	switch {
	case status == http.StatusUnauthorized:
		return ErrKeyInvalid
	case status == http.StatusPaymentRequired:
		return ErrCredit
	case status == http.StatusForbidden && e.Metadata.LimitSource != "":
		return ErrCredit
	case status == http.StatusForbidden && (len(e.Metadata.Reasons) > 0 || e.Metadata.ErrorType == "content_policy_violation" ||
		e.Metadata.ErrorType == "refusal" || strings.Contains(msg, "moderation") || strings.Contains(msg, "flagged")):
		return ErrFiltered
	case e.Metadata.ErrorType == "content_policy_violation" || e.Metadata.ErrorType == "refusal":
		return ErrFiltered
	case status == http.StatusRequestTimeout:
		return ErrTimeout
	case status == http.StatusTooManyRequests:
		return ErrQuota
	case status == http.StatusServiceUnavailable, status == http.StatusNotFound && strings.Contains(msg, "no endpoints"):
		return ErrNoProvider
	case status == http.StatusNotFound:
		return ErrModel
	case status == http.StatusBadRequest && strings.Contains(msg, "reasoning"):
		return errNoReasoning
	case status == http.StatusBadRequest && strings.Contains(msg, "model") &&
		(strings.Contains(msg, "not a valid") || strings.Contains(msg, "not found") || strings.Contains(msg, "does not exist")):
		return ErrModel
	default:
		return fmt.Errorf("%w: OpenRouter answered %d (%s)", ErrFailed, status, e.Metadata.ErrorType)
	}
}

// call sends a request with the key and decodes the JSON answer into v. Errors never include
// the key, the request or the answer's text.
func (o *OpenRouter) call(ctx context.Context, method, path, key string, body []byte, v any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, o.BaseURL+path, rd)
	if err != nil {
		return fmt.Errorf("%w: request", ErrFailed)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("HTTP-Referer", "https://penqalam.com")
	req.Header.Set("X-OpenRouter-Title", "Penqalam")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := o.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ErrTimeout
		}
		return fmt.Errorf("%w: couldn't reach OpenRouter", ErrFailed)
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
			Error apiError `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return e.Error.err(res.StatusCode)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: unreadable answer", ErrFailed)
	}
	return nil
}
