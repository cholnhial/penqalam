package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// googleBooks is the fallback catalog. It needs an API key: the keyless quota is shared by
// everyone and is usually used up.
type googleBooks struct {
	c         *Client
	key       string
	base      string
	coverBase string
}

func (g *googleBooks) name() string { return "Google Books" }

const gbFields = "totalItems,items(id,volumeInfo(title,subtitle,authors,publisher,publishedDate,pageCount,industryIdentifiers,imageLinks))"

type gbVolumes struct {
	TotalItems int `json:"totalItems"`
	Items      []struct {
		ID         string `json:"id"`
		VolumeInfo struct {
			Title               string   `json:"title"`
			Subtitle            string   `json:"subtitle"`
			Authors             []string `json:"authors"`
			Publisher           string   `json:"publisher"`
			PublishedDate       string   `json:"publishedDate"`
			PageCount           int      `json:"pageCount"`
			IndustryIdentifiers []struct {
				Type       string `json:"type"`
				Identifier string `json:"identifier"`
			} `json:"industryIdentifiers"`
			ImageLinks *struct {
				Thumbnail string `json:"thumbnail"`
			} `json:"imageLinks"`
		} `json:"volumeInfo"`
	} `json:"items"`
}

func (g *googleBooks) volumes(ctx context.Context, q string, max int) ([]Info, error) {
	u := fmt.Sprintf("%s/books/v1/volumes?printType=books&maxResults=%d&fields=%s&key=%s&q=%s",
		g.base, max, url.QueryEscape(gbFields), url.QueryEscape(g.key), url.QueryEscape(q))
	body, err := g.c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var res gbVolumes
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	out := []Info{}
	for _, it := range res.Items {
		v := it.VolumeInfo
		if strings.TrimSpace(v.Title) == "" {
			continue
		}
		info := Info{
			Title:     strings.TrimSpace(v.Title),
			Subtitle:  strings.TrimSpace(v.Subtitle),
			Authors:   append([]string{}, v.Authors...),
			Publisher: v.Publisher,
			Published: v.PublishedDate,
			PageCount: v.PageCount,
			Source:    "googlebooks",
			SourceID:  it.ID,
		}
		var ids []string
		for _, id := range v.IndustryIdentifiers {
			if id.Type == "ISBN_13" || id.Type == "ISBN_10" {
				ids = append(ids, id.Identifier)
			}
		}
		info.ISBN = firstISBN13(ids)
		if v.ImageLinks != nil && v.ImageLinks.Thumbnail != "" && validCoverID("gb", it.ID) {
			info.CoverKey = "gb:" + it.ID
		}
		out = append(out, info)
	}
	return out, nil
}

func (g *googleBooks) byISBN(ctx context.Context, isbn string) (*Info, error) {
	res, err := g.volumes(ctx, "isbn:"+isbn, 1)
	if err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return nil, ErrNotFound
	}
	res[0].ISBN = isbn
	return &res[0], nil
}

func (g *googleBooks) search(ctx context.Context, q string) ([]Info, error) {
	return g.volumes(ctx, q, 12)
}

func (g *googleBooks) cover(ctx context.Context, id, size string) (*http.Request, error) {
	zoom := "1"
	if size == "L" {
		zoom = "2"
	}
	return http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/books/content?id=%s&printsec=frontcover&img=1&zoom=%s", g.coverBase, url.QueryEscape(id), zoom), nil)
}
