package mgml_test

import (
	"errors"
	"strings"
	"testing"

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
		"html in body":    body(open("<div>")),
		"html in mj-text": body("<mj-text>" + open("<span>") + "</mj-text>"),
		"mj-wrapper":      body(open("<mj-wrapper>")),
		"mj-hero":         body(open("<mj-hero>")),
		"mj-column":       body(open("<mj-section><mj-column>")),
		"mj-group":        body(open("<mj-section><mj-group><mj-column>")),
		"mj-accordion":    body(open("<mj-accordion><mj-accordion-element><mj-accordion-text>")),
		"mj-navbar":       body(open("<mj-navbar><mj-navbar-link>")),
		"mj-table":        body("<mj-table>" + open("<tr>") + "</mj-table>"),
	}
	for name, src := range deep {
		_, _, err := mgml.Parse(src, mgml.ParseOptions{})
		var pe *mgml.ParseError
		if !errors.As(err, &pe) || pe.Kind != mgml.ErrDepthLimit {
			t.Errorf("%s: got %v, want depth-limit", name, err)
		}
	}

	// mj-raw content is opaque text: deep HTML in it does not count.
	for name, src := range map[string]string{
		"html in mj-raw": body("<mj-raw>" + open("<div>") + "</mj-raw>"),
		"html in head":   "<mjml><mj-head><mj-raw>" + open("<div>") + "</mj-raw></mj-head></mjml>",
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
