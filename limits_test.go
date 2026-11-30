package mgml_test

import (
	"errors"
	"math"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/starrhorne/mgml"
)

// TestDepthLimits feeds inputs that a random fuzzer rarely builds: deep
// nesting in every kind of context and self-including templates. Each must
// fail with depth-limit (or another error) or succeed, never crash or hang.
func TestDepthLimits(t *testing.T) {
	const n = 10000
	body := func(s string) string { return "<mjml><mj-body>" + s + "</mj-body></mjml>" }
	open := func(tag string) string { return strings.Repeat(tag, n) }
	deep := map[string]string{
		"html in body":      body(open("<div>")),
		"html in mj-column": body("<mj-section><mj-column>" + open("<span>") + "</mj-column></mj-section>"),
		"mj-wrapper":        body(open("<mj-wrapper>")),
		"mj-hero":           body(open("<mj-hero>")),
		"mj-column":         body(open("<mj-section><mj-column>")),
		"mj-group":          body(open("<mj-section><mj-group><mj-column>")),
	}
	for name, src := range deep {
		_, _, err := mgml.Parse(src, mgml.ParseOptions{})
		var pe *mgml.ParseError
		if !errors.As(err, &pe) || pe.Kind != mgml.ErrDepthLimit {
			t.Errorf("%s: got %v, want depth-limit", name, err)
		}
	}

	// The content of mj-raw and the other ending tags is opaque text: deep
	// HTML in it does not count.
	for name, src := range map[string]string{
		"html in mj-raw":            body("<mj-raw>" + open("<div>") + "</mj-raw>"),
		"html in head":              "<mjml><mj-head><mj-raw>" + open("<div>") + "</mj-raw></mj-head></mjml>",
		"html in mj-text":           body("<mj-text>" + open("<span>") + "</mj-text>"),
		"html in mj-button":         body("<mj-button>" + open("<span>") + "</mj-button>"),
		"html in mj-table":          body("<mj-table>" + open("<tr>") + "</mj-table>"),
		"html in mj-navbar-link":    body("<mj-navbar><mj-navbar-link>" + open("<b>") + "</mj-navbar-link></mj-navbar>"),
		"html in mj-social-element": body("<mj-social><mj-social-element>" + open("<b>") + "</mj-social-element></mj-social>"),
		"html in mj-accordion-text": body("<mj-accordion><mj-accordion-element><mj-accordion-text>" + open("<b>") +
			"</mj-accordion-text></mj-accordion-element></mj-accordion>"),
	} {
		d, _, err := mgml.Parse(src, mgml.ParseOptions{})
		if err != nil {
			t.Errorf("%s: got %v, want no error", name, err)
			continue
		}
		if _, err := d.Render(mgml.RenderOptions{}); err != nil {
			t.Errorf("%s: render: %v", name, err)
		}
	}

	selfIncludes := map[string][2]string{
		"body":          {body(`<mj-include path="a" />`), `<mj-include path="a" />`},
		"body mjml":     {body(`<mj-include path="a" />`), body(`<mj-include path="a" />`)},
		"head":          {`<mjml><mj-head><mj-include path="a" /></mj-head></mjml>`, `<mjml><mj-head><mj-include path="a" /></mj-head></mjml>`},
		"mj-attributes": {`<mjml><mj-head><mj-attributes><mj-include path="a" /></mj-attributes></mj-head></mjml>`, `<mj-include path="a" />`},
		"mjml":          {`<mjml><mj-include path="a" /></mjml>`, `<mjml><mj-include path="a" /></mjml>`},
		"wide":          {body(strings.Repeat(`<mj-include path="a" />`, 4)), strings.Repeat(`<mj-include path="a" />`, 4)},
	}
	for name, c := range selfIncludes {
		d, _, err := mgml.Parse(c[0], mgml.ParseOptions{IncludeLoader: anyLoader{c[1]}})
		if err == nil {
			t.Errorf("self-include %s: parsed, want an error", name)
			d.Render(mgml.RenderOptions{})
		}
	}

	// The JSON decoder's nesting limit bounds the element depth.
	js := `{"type":"mjml","children":[{"type":"mj-body","children":[` + strings.Repeat(`{"type":"mj-wrapper","children":[`, n)
	if _, err := mgml.FromJSON([]byte(js)); !errors.Is(err, mgml.ErrInvalidJSON) {
		t.Errorf("deep JSON: got %v, want ErrInvalidJSON", err)
	}
	// The deepest documents JSON accepts still render, print and re-parse.
	k := 60
	js = `{"type":"mjml","children":[{"type":"mj-body","children":[` + strings.Repeat(`{"type":"div","children":[`, k) +
		strings.Repeat(`]}`, k) + `]}]}`
	d, err := mgml.FromJSON([]byte(js))
	if err != nil {
		t.Fatalf("FromJSON at depth %d: %v", k, err)
	}
	exercise(t, d)
}

// TestDepthOptions checks ParseOptions.MaxElementDepth and MaxIncludeDepth
// (S1): zero keeps the defaults, other values move the limits.
func TestDepthOptions(t *testing.T) {
	body := func(s string) string { return "<mjml><mj-body>" + s + "</mj-body></mjml>" }
	divs := func(n int) string { return strings.Repeat("<div>", n) + strings.Repeat("</div>", n) }
	// mjml and mj-body are 2 levels.
	depthErr := func(src string, opts mgml.ParseOptions) bool {
		_, _, err := mgml.Parse(src, opts)
		var pe *mgml.ParseError
		return errors.As(err, &pe) && pe.Kind == mgml.ErrDepthLimit
	}
	cases := []struct {
		name    string
		src     string
		opts    mgml.ParseOptions
		wantErr bool
	}{
		{"default allows 64", body(divs(62)), mgml.ParseOptions{}, false},
		{"default rejects 65", body(divs(63)), mgml.ParseOptions{}, true},
		{"10 rejects 11", body(divs(9)), mgml.ParseOptions{MaxElementDepth: 10}, true},
		{"10 allows 10", body(divs(8)), mgml.ParseOptions{MaxElementDepth: 10}, false},
		{"100 allows 100", body(divs(98)), mgml.ParseOptions{MaxElementDepth: 100}, false},
		{"negative is the default", body(divs(63)), mgml.ParseOptions{MaxElementDepth: -1}, true},
	}
	for _, c := range cases {
		if got := depthErr(c.src, c.opts); got != c.wantErr {
			t.Errorf("%s: depth-limit = %v, want %v", c.name, got, c.wantErr)
		}
	}

	// A chain of n includes: a0 includes a1, ..., a(n-1) is a leaf.
	chain := func(n int) mgml.IncludeLoader {
		files := map[string]string{}
		for i := 0; i < n; i++ {
			next := `<mj-text>leaf</mj-text>`
			if i < n-1 {
				next = `<mj-section><mj-column><mj-include path="a` + strconv.Itoa(i+1) + `" /></mj-column></mj-section>`
			}
			files["a"+strconv.Itoa(i)] = next
		}
		return mgml.NewMemoryLoader(files)
	}
	root := body(`<mj-include path="a0" />`)
	includeCases := []struct {
		name    string
		n, max  int
		wantErr bool
	}{
		{"default allows 8", 8, 0, false},
		{"default rejects 9", 9, 0, true},
		{"2 rejects 3", 3, 2, true},
		{"2 allows 2", 2, 2, false},
		{"12 allows 12", 12, 12, false},
	}
	for _, c := range includeCases {
		opts := mgml.ParseOptions{IncludeLoader: chain(c.n), MaxIncludeDepth: c.max, MaxElementDepth: 200}
		if got := depthErr(root, opts); got != c.wantErr {
			t.Errorf("include %s: depth-limit = %v, want %v", c.name, got, c.wantErr)
		}
	}
}

// TestDepthCaps checks MaxElementDepthCap and MaxIncludeDepthCap: larger
// options use the caps, and documents at the caps parse, render, print and
// encode without a stack overflow (which recover cannot catch).
//
// Measured: parsing then rendering nested mj-hero, the element that
// recurses deepest, takes about 2 KB of stack per level (a chain of
// type="html" includes about the same per include), and overflows at about
// 270,000 levels. Go stops a goroutine at 1 GB of stack on 64-bit systems,
// and stacks grow by doubling, so 512 MiB is the most a goroutine gets. The
// test runs with a 16 MiB limit: a document at both caps (about 2 MiB) must
// still fit with room to spare.
func TestDepthCaps(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(16 << 20))
	const n = mgml.MaxElementDepthCap
	huge := mgml.ParseOptions{MaxElementDepth: math.MaxInt, MaxIncludeDepth: math.MaxInt, MaxIncludeBytes: 1 << 30}
	body := func(s string) string { return "<mjml><mj-body>" + s + "</mj-body></mjml>" }
	depthErr := func(src string, opts mgml.ParseOptions) error {
		_, _, err := mgml.Parse(src, opts)
		var pe *mgml.ParseError
		if errors.As(err, &pe) && pe.Kind == mgml.ErrDepthLimit {
			return nil
		}
		return errors.New("no depth-limit error")
	}
	// mjml and mj-body are 2 levels.
	divs := func(k int) string { return strings.Repeat("<div>", k) + strings.Repeat("</div>", k) }
	if _, _, err := mgml.Parse(body(divs(n-2)), huge); err != nil {
		t.Errorf("%d levels, limit MaxInt: %v", n, err)
	}
	if err := depthErr(body(divs(n-1)), huge); err != nil {
		t.Errorf("%d levels, limit MaxInt: %v", n+1, err)
	}

	// nest repeats open and close (per levels each) to about n levels.
	nest := func(open, close string, per int) string {
		k := (n - 4) / per
		return strings.Repeat(open, k) + "x" + strings.Repeat(close, k)
	}
	deep := map[string]string{
		"mj-hero":    body(nest("<mj-hero>", "</mj-hero>", 1)),
		"mj-wrapper": body(nest("<mj-wrapper>", "</mj-wrapper>", 1)),
		"mj-column":  body(nest("<mj-section><mj-column>", "</mj-column></mj-section>", 2)),
		"mj-group":   body(nest("<mj-section><mj-group><mj-column>", "</mj-column></mj-group></mj-section>", 3)),
		// HTML in a column is parsed as elements; in mj-text and the other
		// ending tags it is opaque text, which adds no depth.
		"html": body("<mj-section><mj-column>" + nest("<span>", "</span>", 1) + "</mj-column></mj-section>"),
	}
	inline := `<mj-head><mj-style inline="inline">td { color: red }</mj-style></mj-head>`
	for name, src := range deep {
		capExercise(t, name, src, huge)
		capExercise(t, name+" inline CSS", strings.Replace(src, "<mjml>", "<mjml>"+inline, 1), huge)
	}

	// A chain of k type="html" includes (each adds an mj-wrapper, but no
	// element depth), the last one holding about n nested mj-hero.
	chain := func(k int) mgml.IncludeLoader {
		files := map[string]string{"a" + strconv.Itoa(k-1): nest("<mj-hero>", "</mj-hero>", 1)}
		for i := 0; i < k-1; i++ {
			files["a"+strconv.Itoa(i)] = `<mj-include type="html" path="a` + strconv.Itoa(i+1) + `" />`
		}
		return mgml.NewMemoryLoader(files)
	}
	root := body(`<mj-include type="html" path="a0" />`)
	opts := huge
	opts.IncludeLoader = chain(mgml.MaxIncludeDepthCap)
	capExercise(t, "include chain", root, opts)
	opts.IncludeLoader = chain(mgml.MaxIncludeDepthCap + 1)
	if err := depthErr(root, opts); err != nil {
		t.Errorf("chain of %d includes, limit MaxInt: %v", mgml.MaxIncludeDepthCap+1, err)
	}
}

// capExercise parses src and runs every operation on the document.
func capExercise(t *testing.T, name, src string, opts mgml.ParseOptions) {
	t.Helper()
	d, _, err := mgml.Parse(src, opts)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if _, err := d.Render(mgml.RenderOptions{MaxOutputBytes: 1 << 30}); err != nil && !errors.Is(err, mgml.ErrInlineCSS) {
		t.Errorf("%s: render: %v", name, err)
	}
	d.PrintPretty()
	if opts.IncludeLoader == nil { // the print keeps mj-include tags
		if _, _, err := mgml.Parse(d.PrintDense(), opts); err != nil {
			t.Errorf("%s: parse the dense print: %v", name, err)
		}
	}
	js, _ := d.JSON()
	// Over the JSON decoder's nesting limit.
	if _, err := mgml.FromJSON(js); !errors.Is(err, mgml.ErrInvalidJSON) {
		t.Errorf("%s: FromJSON: got %v, want ErrInvalidJSON", name, err)
	}
}

// fanOut is the spike's include bomb: partial p0 includes p1 k times, p1
// includes p2 k times, and so on to p6.
func fanOut(k int) mgml.IncludeLoader {
	files := map[string]string{"p6": `<mj-text>leaf</mj-text>`}
	for i := 5; i >= 0; i-- {
		files["p"+strconv.Itoa(i)] = "<mj-wrapper>" + strings.Repeat(`<mj-include path="p`+strconv.Itoa(i+1)+`" />`, k) + "</mj-wrapper>"
	}
	return mgml.NewMemoryLoader(files)
}

// TestSizeOptions checks ParseOptions.MaxIncludeBytes and
// RenderOptions.MaxOutputBytes (S2).
func TestSizeOptions(t *testing.T) {
	root := `<mjml><mj-body><mj-include path="p0" /></mj-body></mjml>`
	sizeErr := func(err error) *mgml.ParseError {
		var pe *mgml.ParseError
		if errors.As(err, &pe) && pe.Kind == mgml.ErrSizeLimit {
			return pe
		}
		return nil
	}

	// k=8 loads about 2.4M partials; the default limit stops it early.
	start := time.Now()
	_, _, err := mgml.Parse(root, mgml.ParseOptions{IncludeLoader: fanOut(8)})
	if pe := sizeErr(err); pe == nil {
		t.Fatalf("fan-out k=8: got %v, want size-limit", err)
	} else if pe.Span == nil {
		t.Error("fan-out k=8: the size-limit error has no span")
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("fan-out k=8 took %v", d)
	}

	// k=2 loads 126 partials of under 120 bytes each.
	opts := mgml.ParseOptions{IncludeLoader: fanOut(2)}
	d, _, err := mgml.Parse(root, opts)
	if err != nil {
		t.Fatalf("fan-out k=2: %v", err)
	}
	opts.MaxIncludeBytes = 1000
	if _, _, err := mgml.Parse(root, opts); sizeErr(err) == nil {
		t.Errorf("fan-out k=2, MaxIncludeBytes 1000: got %v, want size-limit", err)
	}

	html, err := d.Render(mgml.RenderOptions{})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if _, err := d.Render(mgml.RenderOptions{MaxOutputBytes: len(html)}); err != nil {
		t.Errorf("MaxOutputBytes = len(html): %v", err)
	}
	for _, max := range []int{len(html) - 1, len(html) / 2, 100} {
		if got, err := d.Render(mgml.RenderOptions{MaxOutputBytes: max}); err != mgml.ErrOutputTooLarge || got != "" {
			t.Errorf("MaxOutputBytes %d: got %d bytes, %v; want ErrOutputTooLarge", max, len(got), err)
		}
	}
}
