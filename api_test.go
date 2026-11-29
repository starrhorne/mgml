package mgml

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestDefaultFonts(t *testing.T) {
	m := DefaultFonts()
	want := map[string]string{
		"Open Sans":  "https://fonts.googleapis.com/css?family=Open+Sans:300,400,500,700",
		"Droid Sans": "https://fonts.googleapis.com/css?family=Droid+Sans:300,400,500,700",
		"Lato":       "https://fonts.googleapis.com/css?family=Lato:300,400,500,700",
		"Roboto":     "https://fonts.googleapis.com/css?family=Roboto:300,400,500,700",
		"Ubuntu":     "https://fonts.googleapis.com/css?family=Ubuntu:300,400,500,700",
	}
	if len(m) != len(want) {
		t.Fatalf("got %d fonts, want %d", len(m), len(want))
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("font %q = %q, want %q", k, m[k], v)
		}
	}
	m["Lato"] = "changed"
	if DefaultFonts()["Lato"] == "changed" {
		t.Error("DefaultFonts must return a fresh copy")
	}
}

func TestParseErrorUnwrap(t *testing.T) {
	le := &LoaderError{Path: "a.mjml", Reason: LoaderNotFound}
	pe := &ParseError{Kind: ErrIncludeLoad, Span: &Span{Start: 3, End: 9}, Err: le}
	var err error = pe
	var got *LoaderError
	if !errors.As(err, &got) || got != le {
		t.Fatal("errors.As must find the wrapped *LoaderError")
	}
	for _, s := range []string{"include-load", "root template", "3:9", "a.mjml", "not-found"} {
		if !strings.Contains(pe.Error(), s) {
			t.Errorf("message %q does not mention %q", pe.Error(), s)
		}
	}
	inc := &ParseError{Kind: ErrMissingAttribute, Attribute: "path", Origin: Origin{Include: true, Path: "x.mjml"}}
	if msg := inc.Error(); !strings.Contains(msg, `"path"`) || !strings.Contains(msg, `"x.mjml"`) {
		t.Errorf("message %q lacks attribute or origin", msg)
	}
	le2 := &LoaderError{Path: "d", Reason: LoaderUnreadable, Err: io.ErrUnexpectedEOF}
	if !errors.Is(le2, io.ErrUnexpectedEOF) {
		t.Error("LoaderError must unwrap its cause")
	}
}
