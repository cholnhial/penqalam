package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxCoverBytes = 2 << 20

var (
	olIDPattern = regexp.MustCompile(`^[0-9]{1,12}$`)
	gbIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{6,24}$`)
	// ErrBadCover is returned for a cover key or size that isn't allowed.
	ErrBadCover = errors.New("catalog: bad cover reference")
)

func validCoverID(src, id string) bool {
	switch src {
	case "ol":
		return olIDPattern.MatchString(id)
	case "gb":
		return gbIDPattern.MatchString(id)
	}
	return false
}

// ValidCoverKey reports whether key looks like "ol:<digits>" or "gb:<volume id>".
func ValidCoverKey(key string) bool {
	src, id, ok := strings.Cut(key, ":")
	return ok && validCoverID(src, id)
}

// Cover returns a cover image (bytes and content type), from the disk cache or fetched from
// the catalog that owns it. A missing cover is ErrNotFound; a failed fetch is ErrUnavailable.
func (c *Client) Cover(ctx context.Context, src, id, size string) ([]byte, string, error) {
	if size != "S" && size != "M" && size != "L" {
		return nil, "", ErrBadCover
	}
	s, ok := c.bySrc[src]
	if !ok || !validCoverID(src, id) {
		return nil, "", ErrBadCover
	}

	path := ""
	if c.covers != "" {
		// Safe as a file name: src and id are checked against strict patterns above.
		path = filepath.Join(c.covers, fmt.Sprintf("%s-%s-%s", src, id, size))
		if data, err := os.ReadFile(path); err == nil {
			return data, http.DetectContentType(data), nil
		}
	}

	req, err := s.cover(ctx, id, size)
	if err != nil {
		return nil, "", err
	}
	if c.ua != "" {
		req.Header.Set("User-Agent", c.ua)
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, "", ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: cover HTTP %d", ErrUnavailable, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if len(data) > maxCoverBytes {
		return nil, "", fmt.Errorf("%w: cover larger than %d bytes", ErrUnavailable, maxCoverBytes)
	}
	ct := http.DetectContentType(data)
	if !strings.HasPrefix(ct, "image/") {
		return nil, "", fmt.Errorf("%w: cover is %s", ErrUnavailable, ct)
	}

	if path != "" {
		// Write to a temporary file and rename, so readers never see half an image.
		if err := os.MkdirAll(c.covers, 0o750); err == nil {
			if tmp, err := os.CreateTemp(c.covers, ".tmp-*"); err == nil {
				_, werr := tmp.Write(data)
				cerr := tmp.Close()
				if werr == nil && cerr == nil {
					_ = os.Rename(tmp.Name(), path)
				} else {
					_ = os.Remove(tmp.Name())
				}
			}
		}
	}
	return data, ct, nil
}
