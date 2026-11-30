package mgml

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func reason(t *testing.T, err error) LoaderErrorReason {
	t.Helper()
	var le *LoaderError
	if !errors.As(err, &le) {
		t.Fatalf("not a LoaderError: %v", err)
	}
	return le.Reason
}

func TestMemoryLoader(t *testing.T) {
	l := NewMemoryLoader(map[string]string{"a.mjml": "x"})
	if s, err := l.Resolve("a.mjml"); err != nil || s != "x" {
		t.Fatalf("got %q %v", s, err)
	}
	if _, err := l.Resolve("./a.mjml"); reason(t, err) != LoaderNotFound {
		t.Fatal("want not-found")
	}
}

func TestMultiLoader(t *testing.T) {
	l := NewMultiLoader([]LoaderRoute{
		{Prefix: "mem:", Loader: NewMemoryLoader(map[string]string{"mem:a": "A"})},
		{Prefix: "nil:"},
	})
	if s, err := l.Resolve("mem:a"); err != nil || s != "A" {
		t.Fatalf("got %q %v", s, err)
	}
	if _, err := l.Resolve("nil:a"); reason(t, err) != LoaderNotFound {
		t.Fatal("want not-found")
	}
	if _, err := l.Resolve("other"); reason(t, err) != LoaderNoMatchingLoader {
		t.Fatal("want no-matching-loader")
	}
}

func TestLocalLoader(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "root", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "root", "a.mjml"), []byte("A"), 0o644)
	os.WriteFile(filepath.Join(dir, "outside.mjml"), []byte("O"), 0o644)
	os.WriteFile(filepath.Join(dir, "root", "bad.mjml"), []byte{0xff}, 0o644)
	l := NewLocalLoader(filepath.Join(dir, "root"))
	if s, err := l.Resolve("file:///file:///a.mjml"); err != nil || s != "A" {
		t.Fatalf("got %q %v", s, err)
	}
	if s, err := l.Resolve("sub/../a.mjml"); err != nil || s != "A" {
		t.Fatalf("got %q %v", s, err)
	}
	if _, err := l.Resolve("../outside.mjml"); reason(t, err) != LoaderNotFound {
		t.Fatal("want not-found for escape")
	}
	if _, err := l.Resolve("missing.mjml"); reason(t, err) != LoaderNotFound {
		t.Fatal("want not-found")
	}
	if _, err := l.Resolve("sub"); reason(t, err) != LoaderUnreadable {
		t.Fatal("want unreadable for a directory")
	}
	if _, err := l.Resolve("bad.mjml"); reason(t, err) != LoaderUnreadable {
		t.Fatal("want unreadable for invalid UTF-8")
	}
}
