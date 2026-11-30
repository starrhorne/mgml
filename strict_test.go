package mgml_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/starrhorne/mgml"
)

// The author checks on opaque content and Strict mode, through the public API.

func TestOpaqueChecksWarnings(t *testing.T) {
	src := "<mjml>\n<mj-body>\n<mj-text>\n  a <mj-buton>b</mj-buton> <span/>\n  c <!-- d\n</mj-text>\n</mj-body>\n</mjml>"
	_, ws, err := mgml.Parse(src, mgml.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	type pos struct {
		kind      mgml.WarningKind
		line, col int
	}
	var got []pos
	for _, w := range ws {
		if w.Message == "" {
			t.Errorf("%s: no message", w.Kind)
		}
		l, c := mgml.LineCol(src, w.Span.Start)
		got = append(got, pos{w.Kind, l, c})
	}
	want := []pos{
		{mgml.WarnUncompiledElement, 4, 5},
		{mgml.WarnBrokenHTML, 4, 28},
		{mgml.WarnBrokenHTML, 5, 5},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("warning %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestStrictErrors(t *testing.T) {
	inc := "<mj-section><mj-column>\n<mj-text>x <mj-oops/></mj-text></mj-column></mj-section>"
	cases := []struct {
		name   string
		src    string
		files  map[string]string
		kind   mgml.ErrorKind
		origin mgml.Origin
		at     string // text at the start of the span, in the file of the origin
		msg    string
	}{
		{"uncompiled", "<mjml><mj-body><mj-text>a <mj-buton>b</mj-buton></mj-text></mj-body></mjml>", nil,
			mgml.ErrUncompiledElement, mgml.Origin{}, "<mj-buton", "<mj-buton> inside <mj-text> is copied to the email as written"},
		{"unclosed comment", "<mjml><mj-body><mj-text>Hi <!-- todo</mj-text><mj-button href=\"#\">Buy</mj-button></mj-body></mjml>", nil,
			mgml.ErrBrokenHTML, mgml.Origin{}, "<!--", "the rest of the email would be hidden"},
		{"unknown element", "<mjml><mj-body><mj-section><mj-column><mj-buton>x</mj-buton></mj-column></mj-section></mj-body></mjml>", nil,
			mgml.ErrUnexpectedElement, mgml.Origin{}, "<mj-buton", "is not an MJML component"},
		{"in an include", `<mjml><mj-body><mj-include path="part" /></mj-body></mjml>`, map[string]string{"part": inc},
			mgml.ErrUncompiledElement, mgml.Origin{Include: true, Path: "part"}, "<mj-oops", "<mj-oops>"},
	}
	for _, c := range cases {
		opts := mgml.ParseOptions{}
		if c.files != nil {
			opts.IncludeLoader = mgml.NewMemoryLoader(c.files)
		}
		// Not strict: parses, with a warning.
		if _, ws, err := mgml.Parse(c.src, opts); err != nil || len(ws) == 0 {
			t.Errorf("%s: not strict: err %v, %d warnings", c.name, err, len(ws))
		}
		opts.Strict = true
		doc, ws, err := mgml.Parse(c.src, opts)
		var pe *mgml.ParseError
		if !errors.As(err, &pe) {
			t.Errorf("%s: strict: got %v, want a ParseError", c.name, err)
			continue
		}
		if doc != nil || ws != nil {
			t.Errorf("%s: strict: document or warnings returned with an error", c.name)
		}
		text := c.src
		if c.origin.Include {
			text = c.files[c.origin.Path]
		}
		if pe.Kind != c.kind || pe.Origin != c.origin || pe.Span == nil || !strings.HasPrefix(text[pe.Span.Start:], c.at) || pe.Span.End != pe.Span.Start+len(c.at) && c.kind != mgml.ErrBrokenHTML {
			t.Errorf("%s: got %s %v %v, want %s %v at %q", c.name, pe.Kind, pe.Origin, pe.Span, c.kind, c.origin, c.at)
		}
		if !strings.Contains(pe.Message, c.msg) || !strings.Contains(pe.Error(), c.msg) {
			t.Errorf("%s: message %q lacks %q", c.name, pe.Message, c.msg)
		}
	}
}
