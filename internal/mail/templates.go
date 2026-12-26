package mail

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"io/fs"
	"path"
	"strings"
	texttemplate "text/template"
	"time"
)

// Each email is two files in templates/:
//
//	<name>.txt   text/template; must define "subject" and "text" (the plain-text body)
//	<name>.html  html/template; must define "title" and "content" (placed inside layout.html)
//
// layout.html is the shared branded frame for every HTML email, plus reusable pieces
// ("heading", "button" via dict "URL" "Label", "fallback-link"). An email may also define
// "preview" (hidden text the inbox shows beside the subject) and "reason" (why it was sent, in
// the footer). Templates receive a View:
// {{.Site.Name}}, {{.Site.URL}}, {{.Year}} and the email's own data as {{.Data}}.
//
//go:embed templates/*
var templateFS embed.FS

// Site is the sender identity every template can use.
type Site struct {
	Name string
	URL  string
}

// View is what each template is executed with.
type View struct {
	Site Site
	Year int
	Data any
}

// Rendered is one email, ready to be turned into a MIME message.
type Rendered struct {
	Subject string
	Text    string
	HTML    string
}

// Templates holds every parsed email. Parsing happens once at startup, so a broken template
// stops the server from starting instead of failing when the first email is sent.
type Templates struct {
	site  Site
	text  map[string]*texttemplate.Template
	html  map[string]*htmltemplate.Template
	names []string
}

// LoadTemplates parses every email in the embedded templates directory.
func LoadTemplates(baseURL string) (*Templates, error) {
	return loadTemplates(templateFS, "templates", Site{Name: "Penqalam", URL: strings.TrimRight(baseURL, "/")})
}

func loadTemplates(fsys fs.FS, dir string, site Site) (*Templates, error) {
	layout, err := htmltemplate.New("layout.html").Funcs(htmltemplate.FuncMap{"dict": dict, "outlook": outlook}).ParseFS(fsys, path.Join(dir, "layout.html"))
	if err != nil {
		return nil, fmt.Errorf("mail layout: %w", err)
	}

	t := &Templates{site: site, text: map[string]*texttemplate.Template{}, html: map[string]*htmltemplate.Template{}}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".txt")
		if !ok {
			continue
		}
		txt, err := texttemplate.New(e.Name()).Option("missingkey=error").ParseFS(fsys, path.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("mail %s: %w", name, err)
		}
		for _, block := range []string{"subject", "text"} {
			if txt.Lookup(block) == nil {
				return nil, fmt.Errorf("mail %s: %s.txt must define %q", name, name, block)
			}
		}
		html, err := htmltemplate.Must(layout.Clone()).Option("missingkey=error").ParseFS(fsys, path.Join(dir, name+".html"))
		if err != nil {
			return nil, fmt.Errorf("mail %s: %w", name, err)
		}
		for _, block := range []string{"title", "content"} {
			if html.Lookup(block) == nil {
				return nil, fmt.Errorf("mail %s: %s.html must define %q", name, name, block)
			}
		}
		t.text[name], t.html[name] = txt, html
		t.names = append(t.names, name)
	}
	return t, nil
}

// Names lists the available emails.
func (t *Templates) Names() []string { return t.names }

// Render executes one email with its data.
func (t *Templates) Render(name string, data any) (Rendered, error) {
	txt, ok := t.text[name]
	if !ok {
		return Rendered{}, fmt.Errorf("mail: no template %q", name)
	}
	v := View{Site: t.site, Year: time.Now().Year(), Data: data}

	var subject, text, html bytes.Buffer
	if err := txt.ExecuteTemplate(&subject, "subject", v); err != nil {
		return Rendered{}, fmt.Errorf("mail %s subject: %w", name, err)
	}
	if err := txt.ExecuteTemplate(&text, "text", v); err != nil {
		return Rendered{}, fmt.Errorf("mail %s text: %w", name, err)
	}
	if err := t.html[name].ExecuteTemplate(&html, "layout", v); err != nil {
		return Rendered{}, fmt.Errorf("mail %s html: %w", name, err)
	}
	return Rendered{
		Subject: strings.Join(strings.Fields(subject.String()), " "),
		Text:    strings.TrimSpace(text.String()) + "\n",
		HTML:    html.String(),
	}, nil
}

// outlook wraps fixed markup so that only Outlook for Windows reads it: it ignores max-width, so
// it needs a table with a width. html/template drops comments written in a template.
func outlook(markup string) (htmltemplate.HTML, error) {
	switch markup {
	case "open":
		return `<!--[if mso]><table role="presentation" width="520" cellpadding="0" cellspacing="0" border="0"><tr><td><![endif]-->`, nil
	case "close":
		return `<!--[if mso]></td></tr></table><![endif]-->`, nil
	}
	return "", fmt.Errorf("outlook: %q", markup)
}

// dict builds a map from alternating keys and values, so a template can pass several
// values to a sub-template: {{template "button" (dict "URL" .Data.URL "Label" "Confirm")}}.
func dict(kv ...any) (map[string]any, error) {
	if len(kv)%2 != 0 {
		return nil, fmt.Errorf("dict: odd number of arguments")
	}
	m := make(map[string]any, len(kv)/2)
	for i := 0; i < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: key %v is not a string", kv[i])
		}
		m[k] = kv[i+1]
	}
	return m, nil
}
