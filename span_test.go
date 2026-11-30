package mgml_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/starrhorne/mgml"
)

// TestErrorSpans checks that each kind of ParseError has a span (S4),
// including the kinds for which mrml reports no position.
func TestErrorSpans(t *testing.T) {
	deep := strings.Repeat("<mj-wrapper>", 70)
	cases := []struct {
		name   string
		src    string
		files  map[string]string
		kind   mgml.ErrorKind
		origin mgml.Origin
		span   mgml.Span
	}{
		{"eof: open element", "<mjml><mj-body><mj-section>", nil,
			mgml.ErrUnexpectedEOF, mgml.Origin{}, mgml.Span{Start: 15, End: 26}},
		{"eof: unclosed mj-raw", "<mjml><mj-body><mj-raw><p>x", nil,
			mgml.ErrUnexpectedEOF, mgml.Origin{}, mgml.Span{Start: 15, End: 22}},
		{"eof: in an include", `<mjml><mj-body><mj-include path="a" type="html" /></mj-body></mjml>`,
			map[string]string{"a": "x <p>unclosed"},
			mgml.ErrUnexpectedEOF, mgml.Origin{Include: true, Path: "a"}, mgml.Span{Start: 2, End: 4}},
		{"syntax", "<mjml><mj-body>a < b</mj-body></mjml>", nil,
			mgml.ErrSyntax, mgml.Origin{}, mgml.Span{Start: 17, End: 18}},
		{"syntax: text after the root", "<mjml></mjml>x", nil,
			mgml.ErrSyntax, mgml.Origin{}, mgml.Span{Start: 13, End: 14}},
		{"no root", "  ", nil,
			mgml.ErrNoRootElement, mgml.Origin{}, mgml.Span{Start: 2, End: 2}},
		{"element depth", "<mjml><mj-body>" + deep, nil,
			mgml.ErrDepthLimit, mgml.Origin{}, mgml.Span{Start: 15 + 62*12, End: 15 + 62*12 + 11}},
		{"include depth", `<mjml><mj-body><mj-include path="a" /></mj-body></mjml>`,
			map[string]string{"a": `<mj-section><mj-column><mj-include path="a" /></mj-column></mj-section>`},
			mgml.ErrDepthLimit, mgml.Origin{Include: true, Path: "a"}, mgml.Span{Start: 23, End: 34}},
	}
	for _, c := range cases {
		opts := mgml.ParseOptions{}
		if c.files != nil {
			opts.IncludeLoader = mgml.NewMemoryLoader(c.files)
		}
		_, _, err := mgml.Parse(c.src, opts)
		var pe *mgml.ParseError
		if !errors.As(err, &pe) {
			t.Errorf("%s: got %v, want a ParseError", c.name, err)
			continue
		}
		if pe.Kind != c.kind || pe.Origin != c.origin || pe.Span == nil || *pe.Span != c.span {
			t.Errorf("%s: got %s in %s at %v, want %s in %s at %v", c.name, pe.Kind, pe.Origin, pe.Span, c.kind, c.origin, c.span)
		}
	}
}

// TestCloseTagErrorNames checks that a close tag that does not close the
// innermost open element names both elements (R3).
func TestCloseTagErrorNames(t *testing.T) {
	cases := []struct {
		name, body, expected, found, msg string
	}{
		{"html", "<div><i>a</b></div>", "i", "b", "</b> does not close <i>"},
		{"prefix", "<div><o:p>a</p></div>", "o:p", "p", "</p> does not close <o:p>"},
		{"component", "</mj-button>", "mj-column", "mj-button", "</mj-button> does not close <mj-column>"},
	}
	for _, c := range cases {
		// HTML in a column is parsed as elements (in mj-text it is opaque).
		src := "<mjml><mj-body><mj-section><mj-column>" + c.body + "</mj-column></mj-section></mj-body></mjml>"
		_, _, err := mgml.Parse(src, mgml.ParseOptions{})
		var pe *mgml.ParseError
		if !errors.As(err, &pe) {
			t.Errorf("%s: got %v, want a ParseError", c.name, err)
			continue
		}
		if pe.Kind != mgml.ErrUnexpectedToken || pe.Expected != c.expected || pe.Found != c.found {
			t.Errorf("%s: got %s, expected %q, found %q; want %s, %q, %q",
				c.name, pe.Kind, pe.Expected, pe.Found, mgml.ErrUnexpectedToken, c.expected, c.found)
		}
		if !strings.Contains(pe.Error(), c.msg) {
			t.Errorf("%s: message %q does not contain %q", c.name, pe.Error(), c.msg)
		}
	}
	// Other unexpected-token errors leave both fields empty.
	_, _, err := mgml.Parse("<mjml><mj-body><mj-image>x</mj-image></mj-body></mjml>", mgml.ParseOptions{})
	var pe *mgml.ParseError
	if !errors.As(err, &pe) || pe.Kind != mgml.ErrUnexpectedToken || pe.Expected != "" || pe.Found != "" {
		t.Errorf("text in mj-image: got %#v, want unexpected-token with no names", err)
	}
}

func TestLoaderErrorMessageHasOnePrefix(t *testing.T) {
	_, _, err := mgml.Parse(`<mjml><mj-body><mj-include path="a" /></mj-body></mjml>`, mgml.ParseOptions{})
	if err == nil {
		t.Fatal("parsed, want include-load")
	}
	if msg := err.Error(); strings.Count(msg, "mgml: ") != 1 {
		t.Errorf("message %q must have one \"mgml: \" prefix", msg)
	}
}

func TestLineCol(t *testing.T) {
	src := "ab\ncéd\n\nx"
	// bytes: a0 b1 \n2 c3 é4-5 d6 \n7 \n8 x9
	cases := []struct{ off, line, col int }{
		{-1, 1, 1}, {0, 1, 1}, {2, 1, 3}, {3, 2, 1}, {4, 2, 2}, {5, 2, 2},
		{6, 2, 3}, {7, 2, 4}, {8, 3, 1}, {9, 4, 1}, {10, 4, 2}, {99, 4, 2},
	}
	for _, c := range cases {
		if l, col := mgml.LineCol(src, c.off); l != c.line || col != c.col {
			t.Errorf("LineCol(%d) = %d:%d, want %d:%d", c.off, l, col, c.line, c.col)
		}
	}
}
