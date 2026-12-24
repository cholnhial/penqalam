package kindle

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cholnhial/penqalam/internal/books"
	"github.com/cholnhial/penqalam/internal/catalog"
)

const sendCover = "/api/kindle/app/covers"

func picture(w, h int, noisy bool) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = 200
		if noisy {
			m.Pix[i] = byte(rand.IntN(256))
		}
	}
	m.Set(0, 0, color.White)
	return m
}

func jpegOf(w, h int, noisy bool) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, picture(w, h, noisy), &jpeg.Options{Quality: 95})
	return b.Bytes()
}

func cover(asin string, image []byte) map[string]any {
	return map[string]any{"asin": asin, "image": image}
}

func num(v any) string { return strconv.Itoa(int(v.(float64))) }

func strs(v any) []string {
	out := []string{}
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestPlanAsksForCovers(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	list := map[string]any{"books": []map[string]any{
		{"asin": "B01", "annotated": "Monday March 3, 2025"}, {"asin": "B02", "annotated": "Monday March 3, 2025"}, {"asin": "B03", "annotated": "Monday March 3, 2025"}}}
	plan := func(read, covers string) {
		t.Helper()
		r := h.want(h.do("POST", "/api/kindle/app/plan", list, token), 200, "")
		if got := strings.Join(strs(r.body["read"]), " "); got != read {
			t.Errorf("read %q, want %q", got, read)
		}
		if got := strings.Join(strs(r.body["covers"]), " "); got != covers {
			t.Errorf("covers %q, want %q", got, covers)
		}
	}
	plan("B01 B02 B03", "B01 B02 B03")
	for asin, title := range map[string]string{"B01": "Deep Work", "B02": "Grit", "B03": "Chaos"} {
		b := book(asin, title, h1("One", ""))
		b["annotated"] = "Monday March 3, 2025"
		h.want(h.do("POST", send, b, token), 200, "")
	}
	// Imported by an app without covers: nothing to read, but the covers are still wanted.
	plan("", "B01 B02 B03")
	h.want(h.do("POST", sendCover, cover("B01", jpegOf(300, 450, false)), token), 204, "")
	plan("", "B02 B03")
	for _, b := range h.library(c) {
		if m := b.(map[string]any); m["title"] == "Grit" {
			h.want(h.do("DELETE", "/api/books/"+num(m["id"]), nil, c), 204, "")
		}
	}
	plan("", "B03")
	list["all"] = true
	plan("B01 B02 B03", "B01 B02 B03")
}

func TestCoverFromKindle(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	h.want(h.do("POST", send, book("B01", "Deep Work", h1("One", "")), token), 200, "")
	img := jpegOf(300, 450, false)
	h.want(h.do("POST", sendCover, cover("B01", img), token), 204, "")

	b := h.library(c)[0].(map[string]any)
	key, _ := b["coverKey"].(string)
	id, ok := strings.CutPrefix(key, "kd:")
	if !ok || b["infoMissing"] != false {
		t.Fatalf("the cover should be Kindle's, with no alert: %v", b)
	}
	r := h.do("GET", "/api/covers/kd/"+id+"?size=M", nil, c)
	if r.code != 200 || r.rec.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(r.rec.Body.Bytes(), img) {
		t.Fatalf("cover: %d %s", r.code, r.rec.Header())
	}
	h.want(h.do("GET", "/api/covers/kd/"+id+"?size=M", nil, nil), 401, "unauthenticated")
	h.want(h.do("GET", "/api/covers/kd/"+strings.Repeat("0", 64), nil, c), 404, "not_found")

	// A newer cover replaces it.
	h.want(h.do("POST", sendCover, cover("B01", jpegOf(320, 480, false)), token), 204, "")
	if now := h.library(c)[0].(map[string]any)["coverKey"]; now == key || !strings.HasPrefix(now.(string), "kd:") {
		t.Errorf("not replaced: %v", now)
	}
	// Its image goes with the book.
	h.want(h.do("DELETE", "/api/books/"+num(b["id"]), nil, c), 204, "")
	var n int
	if err := h.db.QueryRow("SELECT COUNT(*) FROM kindle_covers").Scan(&n); err != nil || n != 0 {
		t.Errorf("%d covers left, %v", n, err)
	}
}

func TestCoverRefused(t *testing.T) {
	h := newHarness(t, "*")
	a, b := h.signIn("a@example.com"), h.signIn("b@example.com")
	token, other := h.link(a), h.link(b)
	h.want(h.do("POST", send, book("B01", "Deep Work", h1("One", "")), token), 200, "")
	good := jpegOf(300, 450, false)
	var p bytes.Buffer
	_ = png.Encode(&p, picture(300, 450, false))
	big := jpegOf(700, 900, true)
	if len(big) <= maxCover {
		t.Fatalf("the big one is only %d bytes", len(big))
	}
	for name, img := range map[string][]byte{"empty": nil, "text": []byte("<html>"), "png": p.Bytes(), "1x1": jpegOf(1, 1, false),
		"too many bytes": big, "too wide": jpegOf(1300, 400, false), "cut short": good[:len(good)/2]} {
		if r := h.do("POST", sendCover, cover("B01", img), token); r.code != 400 {
			t.Errorf("%s: %d %v", name, r.code, r.body)
		}
	}
	h.want(h.do("POST", sendCover, cover("B01", good), other), 404, "not_found")
	h.want(h.do("POST", sendCover, cover("B02", good), token), 404, "not_found")
	h.want(h.do("POST", sendCover, cover("B01", good), nil), 401, "not_linked")
	h.want(h.do("POST", sendCover, cover("B01", good), a), 401, "not_linked")
	if key := h.library(a)[0].(map[string]any)["coverKey"]; key != "" {
		t.Errorf("cover set: %v", key)
	}
}

type oneBook struct{ info catalog.Info }

func (o oneBook) ByISBN(context.Context, string) (*catalog.Info, error) { i := o.info; return &i, nil }
func (o oneBook) Search(context.Context, string) ([]catalog.Info, error) {
	return []catalog.Info{o.info}, nil
}
func (o oneBook) Cover(context.Context, string, string, string) ([]byte, string, error) {
	return nil, "", catalog.ErrNotFound
}

// The catalogs add details to a Kindle book, whichever comes first, and never take its cover.
func TestKindleCoverOutlivesLookup(t *testing.T) {
	for _, coverFirst := range []bool{true, false} {
		h := newHarness(t, "*")
		c := h.signIn("a@example.com")
		token := h.link(c)
		h.want(h.do("POST", send, book("B01", "Deep Work", h1("One", "")), token), 200, "")
		svc := books.New(h.db, oneBook{catalog.Info{Title: "Deep Work", Authors: []string{"Cal Newport"}, PageCount: 296,
			Source: "openlibrary", SourceID: "OL1M", CoverKey: "ol:1"}}, h.svc.auth)
		steps := []func(){
			func() { h.want(h.do("POST", sendCover, cover("B01", jpegOf(300, 450, false)), token), 204, "") },
			func() {
				var user, id int64
				if err := h.db.QueryRow("SELECT user_id, id FROM books").Scan(&user, &id); err != nil {
					t.Fatal(err)
				}
				if err := svc.FillInfo(context.Background(), user, id); err != nil {
					t.Fatal(err)
				}
			},
		}
		if !coverFirst {
			slices.Reverse(steps)
		}
		for _, s := range steps {
			s()
		}
		b := h.library(c)[0].(map[string]any)
		if !strings.HasPrefix(b["coverKey"].(string), "kd:") || b["pageCount"] != 296.0 {
			t.Errorf("cover first %v: %v", coverFirst, b)
		}
	}
}
