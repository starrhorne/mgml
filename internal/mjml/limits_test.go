package mjml

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// mapLoader serves includes from a map.
type mapLoader map[string]string

func (m mapLoader) Resolve(path string) (string, error) {
	if s, ok := m[path]; ok {
		return s, nil
	}
	return "", errors.New("not found")
}

func body(s string) string { return "<mjml><mj-body>" + s + "</mj-body></mjml>" }

// parseErr parses src and returns its *Error (nil when it parses).
func parseErr(t *testing.T, src string, opts ParseOptions) *Error {
	t.Helper()
	if opts.Loader == nil {
		opts.Loader = mapLoader{}
	}
	_, _, err := Parse(src, opts)
	if err == nil {
		return nil
	}
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("got %T %v, want *Error", err, err)
	}
	return e
}

func checkErr(t *testing.T, name string, e *Error, kind string, origin Origin, span Span) {
	t.Helper()
	switch {
	case e == nil:
		t.Errorf("%s: parsed, want %s", name, kind)
	case e.Kind != kind || e.Origin != origin:
		t.Errorf("%s: got %s in %v, want %s in %v", name, e.Kind, e.Origin, kind, origin)
	case e.Span == nil || *e.Span != span:
		t.Errorf("%s: span %v, want %v", name, e.Span, span)
	}
}

func TestElementDepthLimit(t *testing.T) {
	divs := func(n int) string { return strings.Repeat("<div>", n) + strings.Repeat("</div>", n) }
	// mjml and mj-body are 2 levels; the 65th level is the 63rd div.
	if e := parseErr(t, body(divs(62)), ParseOptions{}); e != nil {
		t.Errorf("64 levels: %v", e)
	}
	start := len("<mjml><mj-body>") + 62*len("<div>")
	checkErr(t, "65 levels", parseErr(t, body(divs(63)), ParseOptions{}),
		ErrDepthLimit, Origin{}, Span{start, start + len("<div")})
	if e := parseErr(t, body(divs(63)), ParseOptions{MaxElementDepth: 65}); e != nil {
		t.Errorf("65 levels, limit 65: %v", e)
	}
	checkErr(t, "limit 3", parseErr(t, body(divs(2)), ParseOptions{MaxElementDepth: 3}),
		ErrDepthLimit, Origin{}, Span{20, 24})
	// mj-raw and mj-text content is opaque and does not count (M1, R11).
	if e := parseErr(t, body("<mj-raw>"+strings.Repeat("<div>", 500)+"</mj-raw>"), ParseOptions{}); e != nil {
		t.Errorf("500 div in mj-raw: %v", e)
	}
	if e := parseErr(t, body("<mj-text>"+strings.Repeat("<div>", 500)+"</mj-text>"), ParseOptions{}); e != nil {
		t.Errorf("500 div in mj-text: %v", e)
	}
	// The depth is shared along an include chain.
	inc := body(divs(30)[:30*5] + `<mj-include path="a" />` + divs(30)[30*5:])
	files := mapLoader{"a": "<mj-column>" + divs(40) + "</mj-column>"}
	e := parseErr(t, inc, ParseOptions{Loader: files})
	if e == nil || e.Kind != ErrDepthLimit || e.Origin != (Origin{Include: true, Path: "a"}) {
		t.Errorf("across an include: got %v, want depth-limit in include a", e)
	}
}

func TestIncludeLimits(t *testing.T) {
	// A chain of n includes: a0 includes a1, ..., a(n-1) is a leaf.
	chain := func(n int) mapLoader {
		m := mapLoader{}
		for i := 0; i < n; i++ {
			m["a"+strconv.Itoa(i)] = `<mj-section><mj-column><mj-include path="a` + strconv.Itoa(i+1) + `" /></mj-column></mj-section>`
		}
		m["a"+strconv.Itoa(n-1)] = `<mj-text>leaf</mj-text>`
		return m
	}
	root := body(`<mj-include path="a0" />`)
	if e := parseErr(t, root, ParseOptions{Loader: chain(8)}); e != nil {
		t.Errorf("chain of 8: %v", e)
	}
	// The error is at the mj-include tag that goes too deep, in the file
	// that holds it (R5): `<mj-include` after `<mj-section><mj-column>`.
	tag := Span{len("<mj-section><mj-column>"), len("<mj-section><mj-column><mj-include")}
	checkErr(t, "chain of 9", parseErr(t, root, ParseOptions{Loader: chain(9)}),
		ErrDepthLimit, Origin{Include: true, Path: "a7"}, tag)
	checkErr(t, "chain of 3, limit 2", parseErr(t, root, ParseOptions{Loader: chain(3), MaxIncludeDepth: 2}),
		ErrDepthLimit, Origin{Include: true, Path: "a1"}, tag)
	checkErr(t, "chain of 2, limit 1", parseErr(t, root, ParseOptions{Loader: chain(2), MaxIncludeDepth: 1}),
		ErrDepthLimit, Origin{Include: true, Path: "a0"}, tag)

	// Each load counts toward MaxIncludeBytes, repeats included.
	part := `<mj-text>0123456789</mj-text>` // 29 bytes
	three := body(strings.Repeat(`<mj-include path="p" />`, 3))
	files := mapLoader{"p": part}
	if e := parseErr(t, three, ParseOptions{Loader: files, MaxIncludeBytes: 3 * len(part)}); e != nil {
		t.Errorf("3 loads at the limit: %v", e)
	}
	third := len("<mjml><mj-body>") + 2*len(`<mj-include path="p" />`)
	checkErr(t, "3 loads over the limit", parseErr(t, three, ParseOptions{Loader: files, MaxIncludeBytes: 3*len(part) - 1}),
		ErrSizeLimit, Origin{}, Span{third, third + len("<mj-include")}) // the start tag, as for include-load
}

func TestOutputLimit(t *testing.T) {
	m, _, err := Parse(body(`<mj-section><mj-column><mj-text>hello</mj-text></mj-column></mj-section>`), ParseOptions{Loader: mapLoader{}})
	if err != nil {
		t.Fatal(err)
	}
	opts := RenderOptions{SocialIconOrigin: "x", Fonts: map[string]string{}}
	html, err := m.Render(opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.MaxOutputBytes = len(html)
	if _, err := m.Render(opts); err != nil {
		t.Errorf("limit = output size: %v", err)
	}
	for _, max := range []int{len(html) - 1, 10, 1} {
		opts.MaxOutputBytes = max
		if got, err := m.Render(opts); err != ErrOutputLimit || got != "" {
			t.Errorf("limit %d: got %d bytes, %v; want ErrOutputLimit", max, len(got), err)
		}
	}
}

func TestBufferLimit(t *testing.T) {
	b := &buffer{limit: 5}
	b.pushStr("abc")
	b.openTag("div")
	b.pushAttr("x", "y")
	if !b.over {
		t.Error("over must be set past the limit")
	}
	if got := b.String(); got != "abc<div" {
		t.Errorf("got %q, want the writes up to the first one past the limit", got)
	}
	u := &buffer{}
	u.pushStr(strings.Repeat("x", 1000))
	if u.over {
		t.Error("a buffer without a limit is never over")
	}
}
