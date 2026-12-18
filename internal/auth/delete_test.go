package auth

import (
	"net/http"
	"testing"
)

func TestDeleteAccount(t *testing.T) {
	h := newHarness(t)
	registerConfirmed(t, h, "gone@example.com", "a password")
	registerConfirmed(t, h, "kept@example.com", "a password")
	gone := h.do("POST", "/api/auth/login", creds("gone@example.com", "a password"), nil).cookie
	kept := h.do("POST", "/api/auth/login", creds("kept@example.com", "a password"), nil).cookie
	other := h.do("POST", "/api/auth/login", creds("gone@example.com", "a password"), nil).cookie // a second device

	// Give both readers a book, a highlight and settings, straight into the tables.
	for _, email := range []string{"gone@example.com", "kept@example.com"} {
		var id int64
		if err := h.db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		res, err := h.db.Exec(`INSERT INTO books (user_id, title, source, cover_color, created_at, updated_at) VALUES (?, 'A Book', 'manual', 'navy', 1, 1)`, id)
		if err != nil {
			t.Fatal(err)
		}
		book, _ := res.LastInsertId()
		if _, err := h.db.Exec(`INSERT INTO highlights (user_id, book_id, text, created_at, updated_at) VALUES (?, ?, 'x', 1, 1)`, id, book); err != nil {
			t.Fatal(err)
		}
		if _, err := h.db.Exec(`INSERT INTO user_settings (user_id, updated_at) VALUES (?, 1)`, id); err != nil {
			t.Fatal(err)
		}
	}

	expect(t, h.do("POST", "/api/auth/delete-account", map[string]string{"email": "gone@example.com"}, nil), http.StatusUnauthorized, "unauthenticated")
	expect(t, h.do("POST", "/api/auth/delete-account", map[string]string{"email": "gone@example.com"}, gone, "Origin", "https://evil.example"), http.StatusForbidden, "bad_origin")
	expect(t, h.do("POST", "/api/auth/delete-account", map[string]string{"email": "kept@example.com"}, gone), http.StatusBadRequest, "email_mismatch")
	expect(t, h.do("POST", "/api/auth/delete-account", map[string]string{"email": "nope"}, gone), http.StatusBadRequest, "email_mismatch")

	r := h.do("POST", "/api/auth/delete-account", map[string]string{"email": " Gone@Example.com "}, gone)
	if r.code != http.StatusNoContent || r.cookie == nil || r.cookie.MaxAge >= 0 {
		t.Fatalf("delete: %d, cookie %v", r.code, r.cookie)
	}
	// Every session ends, on every device.
	expect(t, h.do("GET", "/api/auth/me", nil, gone), http.StatusUnauthorized, "unauthenticated")
	expect(t, h.do("GET", "/api/auth/me", nil, other), http.StatusUnauthorized, "unauthenticated")
	expect(t, h.do("POST", "/api/auth/login", creds("gone@example.com", "a password"), nil), http.StatusUnauthorized, "invalid_credentials")

	for table, want := range map[string]int{"users": 1, "sessions": 1, "books": 1, "highlights": 1, "user_settings": 1, "email_tokens": 0} {
		var n int
		if err := h.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d rows (%v), want %d", table, n, err, want)
		}
	}
	expect(t, h.do("GET", "/api/auth/me", nil, kept), http.StatusOK, "")
}
