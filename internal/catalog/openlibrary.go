package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type openLibrary struct {
	c         *Client
	base      string
	coverBase string
}

func (o *openLibrary) name() string { return "Open Library" }

var olCoverID = regexp.MustCompile(`/b/id/(\d+)-`)

// byISBN uses the Books API, which returns the edition with author names and cover in one call.
func (o *openLibrary) byISBN(ctx context.Context, isbn string) (*Info, error) {
	body, err := o.c.get(ctx, o.base+"/api/books?format=json&jscmd=data&bibkeys=ISBN:"+isbn)
	if err != nil {
		return nil, err
	}
	var res map[string]struct {
		Key      string `json:"key"`
		Title    string `json:"title"`
		Subtitle string `json:"subtitle"`
		Authors  []struct {
			Name string `json:"name"`
		} `json:"authors"`
		Publishers []struct {
			Name string `json:"name"`
		} `json:"publishers"`
		PublishDate   string `json:"publish_date"`
		NumberOfPages int    `json:"number_of_pages"`
		Cover         struct {
			Medium string `json:"medium"`
		} `json:"cover"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	b, ok := res["ISBN:"+isbn]
	if !ok || strings.TrimSpace(b.Title) == "" {
		return nil, ErrNotFound
	}
	info := &Info{
		Title:     strings.TrimSpace(b.Title),
		Subtitle:  strings.TrimSpace(b.Subtitle),
		ISBN:      isbn,
		Published: b.PublishDate,
		PageCount: b.NumberOfPages,
		Source:    "openlibrary",
		SourceID:  strings.TrimPrefix(b.Key, "/books/"),
		Authors:   []string{},
	}
	for _, a := range b.Authors {
		info.Authors = append(info.Authors, a.Name)
	}
	if len(b.Publishers) > 0 {
		info.Publisher = b.Publishers[0].Name
	}
	if m := olCoverID.FindStringSubmatch(b.Cover.Medium); m != nil {
		info.CoverKey = "ol:" + m[1]
	}
	return info, nil
}

const olSearchFields = "key,title,subtitle,author_name,first_publish_year,cover_i," +
	"editions,editions.key,editions.title,editions.language,editions.isbn,editions.cover_i,editions.publish_date,editions.publisher,editions.number_of_pages_median"

// search returns works, each described by its best-matching edition, an English one if it can.
func (o *openLibrary) search(ctx context.Context, q string) ([]Info, error) {
	u := o.base + "/search.json?limit=12&lang=en&fields=" + url.QueryEscape(olSearchFields) + "&q=" + url.QueryEscape(q)
	body, err := o.c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var res struct {
		Docs []struct {
			Key       string   `json:"key"`
			Title     string   `json:"title"`
			Subtitle  string   `json:"subtitle"`
			Authors   []string `json:"author_name"`
			FirstYear int      `json:"first_publish_year"`
			CoverID   int      `json:"cover_i"`
			Editions  struct {
				Docs []struct {
					Key         string   `json:"key"`
					Title       string   `json:"title"`
					Language    []string `json:"language"`
					ISBN        []string `json:"isbn"`
					CoverID     int      `json:"cover_i"`
					PublishDate []string `json:"publish_date"`
					Publisher   []string `json:"publisher"`
				} `json:"docs"`
			} `json:"editions"`
		} `json:"docs"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	out := []Info{}
	for _, d := range res.Docs {
		if strings.TrimSpace(d.Title) == "" {
			continue
		}
		info := Info{
			Title:    strings.TrimSpace(d.Title),
			Subtitle: strings.TrimSpace(d.Subtitle),
			Authors:  append([]string{}, d.Authors...),
			Source:   "openlibrary",
			SourceID: strings.TrimPrefix(d.Key, "/works/"),
		}
		cover := d.CoverID
		if d.FirstYear > 0 {
			info.Published = strconv.Itoa(d.FirstYear)
		}
		if len(d.Editions.Docs) > 0 {
			e := d.Editions.Docs[0]
			info.SourceID = strings.TrimPrefix(e.Key, "/books/")
			info.ISBN = firstISBN13(e.ISBN)
			info.EditionTitle = strings.TrimSpace(e.Title)
			// A translation's cover only when the work has none of its own.
			if english := len(e.Language) == 0 || slices.Contains(e.Language, "eng"); e.CoverID > 0 && (english || cover == 0) {
				cover = e.CoverID
			}
			if len(e.PublishDate) > 0 {
				info.Published = e.PublishDate[0]
			}
			if len(e.Publisher) > 0 {
				info.Publisher = e.Publisher[0]
			}
		}
		if cover > 0 {
			info.CoverKey = "ol:" + strconv.Itoa(cover)
		}
		out = append(out, info)
	}
	return out, nil
}

var olSizes = map[string]string{"S": "S", "M": "M", "L": "L"}

func (o *openLibrary) cover(ctx context.Context, id, size string) (*http.Request, error) {
	// default=false: a missing cover is a 404, not a blank placeholder image.
	return http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/b/id/%s-%s.jpg?default=false", o.coverBase, id, olSizes[size]), nil)
}
