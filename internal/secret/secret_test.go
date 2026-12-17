package secret

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCreatesKeyOnceWithPrivateMode(t *testing.T) {
	dir := t.TempDir()
	a, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, keyFile))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 || st.Size() != 32 {
		t.Fatalf("key file mode %v size %d", st.Mode().Perm(), st.Size())
	}
	sealed, err := a.Seal([]byte("sk-test"), "openai|1")
	if err != nil {
		t.Fatal(err)
	}
	// Loading again reuses the same key.
	b, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := b.Open(sealed, "openai|1")
	if err != nil || string(plain) != "sk-test" {
		t.Fatalf("open: %q %v", plain, err)
	}
}

func TestSealOpen(t *testing.T) {
	box, _ := New(bytes.Repeat([]byte{7}, 32))
	sealed, err := box.Seal([]byte("sk-secret"), "openai|1")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("sk-secret")) {
		t.Fatal("sealed value contains the secret")
	}
	again, _ := box.Seal([]byte("sk-secret"), "openai|1")
	if bytes.Equal(sealed, again) {
		t.Fatal("sealing twice gave the same bytes (nonce reuse)")
	}
	// Tampered, wrong context, wrong key, too short: all refused.
	bad := append([]byte{}, sealed...)
	bad[len(bad)-1] ^= 1
	other, _ := New(bytes.Repeat([]byte{8}, 32))
	for name, try := range map[string]func() ([]byte, error){
		"tampered":      func() ([]byte, error) { return box.Open(bad, "openai|1") },
		"other context": func() ([]byte, error) { return box.Open(sealed, "openai|2") },
		"other key":     func() ([]byte, error) { return other.Open(sealed, "openai|1") },
		"short":         func() ([]byte, error) { return box.Open([]byte{1, 2}, "openai|1") },
	} {
		if _, err := try(); !errors.Is(err, ErrOpen) {
			t.Errorf("%s: got %v, want ErrOpen", name, err)
		}
	}
	if _, err := New([]byte("short")); err == nil {
		t.Error("a short key was accepted")
	}
}
