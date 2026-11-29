package fake

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/starrhorne/mgml"
)

// writeCase writes a minimal error case (the fake does not read goldens of
// error cases).
func writeCase(t *testing.T, root, id, input, manifest string) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "input.mjml"), []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "case.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

const dupInput = "<mjml><mj-body><mj-include /></mj-body></mjml>"

// Two cases with the same input and loader but disagreeing error manifests
// must be reported, and the shared input must not be answered from either
// case's manifest.
func TestDuplicateInputDisagreeingErrors(t *testing.T) {
	root := t.TempDir()
	writeCase(t, root, "a/one", dupInput, `{"expect":"error","error":{"kind":"missing-attribute","origin":{"include":false},"span":[17,27],"attribute":"path"}}`)
	writeCase(t, root, "a/two", dupInput, `{"expect":"error","error":{"kind":"missing-attribute","origin":{"include":false},"span":[18,28],"attribute":"path"}}`)
	c, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Skipped()) != 1 || !strings.Contains(c.Skipped()[0].Error(), "a/two") || !strings.Contains(c.Skipped()[0].Error(), "span") {
		t.Fatalf("Skipped() = %v, want one conflict naming a/two and the span", c.Skipped())
	}
	_, _, err = c.Parse(dupInput, mgml.ParseOptions{})
	var pe *mgml.ParseError
	if err == nil || errors.As(err, &pe) || !strings.Contains(err.Error(), "disagree") {
		t.Fatalf("Parse of a conflicting input: got %v, want a plain conflict error", err)
	}
}

// Two duplicates with identical error manifests share one entry.
func TestDuplicateInputAgreeingErrors(t *testing.T) {
	root := t.TempDir()
	manifest := `{"expect":"error","error":{"kind":"missing-attribute","origin":{"include":false},"span":[17,27],"attribute":"path"}}`
	writeCase(t, root, "a/one", dupInput, manifest)
	writeCase(t, root, "a/two", dupInput, manifest)
	c, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Skipped()) != 0 {
		t.Fatalf("Skipped() = %v, want none", c.Skipped())
	}
	_, _, err = c.Parse(dupInput, mgml.ParseOptions{})
	var pe *mgml.ParseError
	if !errors.As(err, &pe) || pe.Span == nil || *pe.Span != (mgml.Span{Start: 17, End: 27}) {
		t.Fatalf("Parse: got %v, want a ParseError with span [17,27]", err)
	}
}

// A span given by only one of two duplicates is a disagreement.
func TestDuplicateInputSpanOnlyInOne(t *testing.T) {
	root := t.TempDir()
	writeCase(t, root, "a/one", dupInput, `{"expect":"error","error":{"kind":"missing-attribute","origin":{"include":false},"attribute":"path"}}`)
	writeCase(t, root, "a/two", dupInput, `{"expect":"error","error":{"kind":"missing-attribute","origin":{"include":false},"span":[17,27],"attribute":"path"}}`)
	c, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Skipped()) != 1 || !strings.Contains(c.Skipped()[0].Error(), "span") {
		t.Fatalf("Skipped() = %v, want one span conflict", c.Skipped())
	}
}
