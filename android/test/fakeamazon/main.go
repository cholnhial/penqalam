// A made-up Amazon Kindle notebook, for trying the Android app without a real account. It copies
// the structure of Amazon's pages, with invented books. See android/README.md.
//
//	GET /control?mode=ok|refuse|refusebooks|badpage|unknown|empty|down   what the site does next
//	GET /control?expire=1       end the session
//	GET /control?new=1          a new highlight in book 2, made today
//	GET /control?slow=200       milliseconds each book page takes
package main

import (
	"fmt"
	img "image"
	"image/jpeg"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const books = 25

var (
	mu      sync.Mutex
	mode    = "ok"
	session = 1
	extra   int
	slow    time.Duration
	failed  bool
)

func page(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><meta name="viewport" content="width=device-width"><body>`+body)
}

func main() {
	m := http.NewServeMux()
	m.HandleFunc("GET /control", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		q := r.URL.Query()
		if v := q.Get("mode"); v != "" {
			mode = v
		}
		if q.Has("expire") {
			session++
		}
		if q.Has("new") {
			extra++
		}
		if v := q.Get("slow"); v != "" {
			n, _ := strconv.Atoi(v)
			slow = time.Duration(n) * time.Millisecond
		}
	})
	m.HandleFunc("GET /ap/signin", func(w http.ResponseWriter, r *http.Request) {
		page(w, `<h1>Made-up Amazon</h1><form method="post"><input name="email" type="email" autofocus><button id="go">Sign in</button></form>`)
	})
	m.HandleFunc("POST /ap/signin", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "session", Value: strconv.Itoa(session), Path: "/", MaxAge: 86400})
		http.Redirect(w, r, "/notebook", http.StatusSeeOther)
	})
	m.HandleFunc("GET /gp/flex/sign-out.html", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		session++
		page(w, "Signed out")
	})
	m.HandleFunc("GET /notebook", notebook)
	m.HandleFunc("GET /images/{name}", image)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+os.Args[1], http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Println(r.Method, r.URL)
		m.ServeHTTP(w, r)
	})))
}

func notebook(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	mode, session, extra, slow := mode, session, extra, slow
	mu.Unlock()
	if c, err := r.Cookie("session"); err != nil || c.Value != strconv.Itoa(session) {
		http.Redirect(w, r, "/ap/signin", http.StatusFound)
		return
	}
	q := r.URL.Query()
	switch {
	case mode == "refuse":
		page(w, "Continued access by an unauthorized AI agent violates Amazon's Conditions of Use")
	case mode == "unknown":
		page(w, "<h1>A page nobody expected</h1>")
	case mode == "empty":
		page(w, `<div id="kp-notebook-library"></div>`)
	case mode == "refusebooks" && q.Has("asin"):
		w.WriteHeader(http.StatusForbidden)
		page(w, "Continued access by an unauthorized AI agent violates Amazon's Conditions of Use")
	case mode == "badpage" && q.Get("token") == "1": // the second page of book 3
		page(w, "<h1>Type the characters you see</h1>")
	case q.Has("asin"):
		time.Sleep(slow)
		if mode == "down" {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		n, _ := strconv.Atoi(strings.TrimPrefix(q.Get("asin"), "B0FAKE"))
		highlights(w, n, q.Get("token"), extra)
	case q.Get("library") == "list": // the second page of the library
		list(w, 16, books, "", extra)
	default:
		page(w, `<div id="kp-notebook-library">`)
		list(w, 1, 15, "page2", extra)
	}
}

func list(w http.ResponseWriter, from, to int, next string, extra int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for n := from; n <= to; n++ {
		date := "Monday March 3, 2025"
		if n == 2 && extra > 0 {
			date = time.Now().Format("Monday January 2, 2006")
		}
		fmt.Fprintf(w, `<div id="B0FAKE%d" class="a-row kp-notebook-library-each-book"><h2 class="a-size-base kp-notebook-searchable">Made-up Book %d: A Subtitle</h2><p class="kp-notebook-searchable">By: Writer Number%d</p>%s<input type="hidden" id="kp-notebook-annotated-date-B0FAKE%d" value="%s"></div>`, n, n, n, cover(n), n, date)
	}
	fmt.Fprintf(w, `<input type="hidden" class="kp-notebook-library-next-page-start" value="%s">`, next)
}

// cover is a book's cover on the page. Book 4 has none, book 6's is Amazon's single pixel, book 7's
// is on a site the app mustn't ask, book 8's is missing, and book 9's comes in one size only.
func cover(n int) string {
	src := fmt.Sprintf("/images/%d._SY160.jpg", n)
	switch n {
	case 4:
		return ""
	case 7:
		src = "http://127.0.0.1:" + os.Args[1] + "/images/forbidden.jpg"
	}
	return `<img class="kp-notebook-cover-image" src="` + src + `">`
}

func image(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Cookie") != "" && r.Header.Get("Sec-Fetch-Dest") == "" && !strings.Contains(r.UserAgent(), "Mozilla") {
		log.Println("PROBLEM: the app sent cookies for a cover")
	}
	id, size, _ := strings.Cut(r.PathValue("name"), ".")
	n, _ := strconv.Atoi(id)
	wide, high := 107, 160
	switch {
	case n == 6:
		wide, high = 1, 1
	case n == 8, n == 9 && !strings.HasPrefix(size, "_SY160."):
		http.NotFound(w, r)
		return
	case !strings.HasPrefix(size, "_SY160."):
		wide, high = 640, 960
	}
	m := img.NewRGBA(img.Rect(0, 0, wide, high))
	for i := range m.Pix {
		m.Pix[i] = byte(255 - n*9*(i%4)) // each book its own colour
		if i%4 == 3 {
			m.Pix[i] = 255
		}
	}
	_ = jpeg.Encode(w, m, nil)
}

// highlights writes one page of a book. Book 3 has three pages, book 4 is empty, book 5 fails the
// first time it is asked for, and the rest have a few highlights.
func highlights(w http.ResponseWriter, n int, token string, extra int) {
	if n == 5 {
		mu.Lock()
		first := !failed
		failed = true
		mu.Unlock()
		if first {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
	}
	from, to, next := 1, 10, ""
	switch {
	case n == 3:
		p, _ := strconv.Atoi(token)
		from, to = p*100+1, p*100+100
		if p < 2 {
			next = strconv.Itoa(p + 1)
		}
	case n == 4:
		to = 0
	case n == 2:
		to += extra
	}
	page(w, `<div class="kp-notebook-metadata">Your Kindle Notes For:</div><div id="kp-notebook-annotations">`)
	for i := from; i <= to; i++ {
		head, note, text := fmt.Sprintf("Yellow highlight | Location: %d,%03d", 1, i), "", fmt.Sprintf("Invented sentence %d of book %d, “quoted” &amp; plain.", i, n)
		if i%3 == 0 {
			head = fmt.Sprintf("Yellow highlight | Page: %d", i)
		}
		if i%5 == 0 {
			note = "First line<br>second line"
		}
		if n == 6 && i == 1 { // hidden by the book's export limit
			text = ""
		}
		fmt.Fprintf(w, `<div id="QID%d-%d" class="a-row a-spacing-base"><span id="annotationHighlightHeader">%s</span><input type="hidden" id="kp-annotation-location" value="%d"><div class="kp-notebook-highlight"><span id="highlight">%s</span></div><div class="kp-notebook-note"><span id="note">%s</span></div></div>`, n, i, head, 1000+i, text, note)
	}
	fmt.Fprintf(w, `</div><input type="hidden" class="kp-notebook-annotations-next-page-start" value="%s"><input type="hidden" class="kp-notebook-content-limit-state" value="">`, next)
}
