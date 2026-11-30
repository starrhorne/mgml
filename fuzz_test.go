package mgml_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/starrhorne/mgml"
)

// The fuzz targets check that the public API never panics: any input may
// produce an error, none may crash. They are seeded from the acceptance
// corpus; crashers found by `go test -fuzz` are kept in testdata/fuzz.

const casesDir = "acceptance/testdata/cases"

// anyLoader resolves every include path to the same content, so a fuzzed
// include can include itself and exercise the depth limits.
type anyLoader struct{ content string }

func (l anyLoader) Resolve(string) (string, error) { return l.content, nil }

// corpusInputs returns the contents of every acceptance input with the given
// file name, plus (for MJML) the first include file of the case's loader.
func corpusInputs(f *testing.F, name string) [][2]string {
	f.Helper()
	var out [][2]string
	err := filepath.WalkDir(casesDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != name {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		inc := ""
		if raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "case.json")); err == nil {
			var c struct {
				Loader struct {
					Files map[string]string `json:"files"`
				} `json:"loader"`
			}
			if json.Unmarshal(raw, &c) == nil {
				for _, v := range c.Loader.Files {
					inc = v
					break
				}
			}
		}
		out = append(out, [2]string{string(src), inc})
		return nil
	})
	if err != nil {
		f.Fatal(err)
	}
	if len(out) == 0 {
		f.Fatalf("no %s seeds found under %s", name, casesDir)
	}
	return out
}

// exercise runs every read-only operation on a document and re-parses its
// printed and JSON forms.
func exercise(t *testing.T, d *mgml.Document) {
	for _, o := range []mgml.RenderOptions{
		{},
		{DisableComments: true, SocialIconOrigin: "x/", Fonts: map[string]string{}},
	} {
		if _, err := d.Render(o); err != nil {
			t.Logf("render error: %v", err)
		}
	}
	d.Title()
	d.Preview()
	dense := d.PrintDense()
	d.PrintPretty()
	mgml.Parse(dense, mgml.ParseOptions{}) // may fail, must not panic
	js, err := d.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if d2, err := mgml.FromJSON(js); err == nil {
		d2.Render(mgml.RenderOptions{})
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range corpusInputs(f, "input.mjml") {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, src, inc string) {
		d, ws, err := mgml.Parse(src, mgml.ParseOptions{IncludeLoader: anyLoader{inc}})
		// Strict mode never panics, and when it fails where the normal parse
		// succeeds, the error is the first finding of a check, which the
		// normal parse reports as a warning of the same span.
		_, _, serr := mgml.Parse(src, mgml.ParseOptions{IncludeLoader: anyLoader{inc}, Strict: true})
		if serr != nil && err == nil {
			var pe *mgml.ParseError
			if !errors.As(serr, &pe) || pe.Span == nil {
				t.Fatalf("strict: got %v, want a ParseError with a span", serr)
			}
			want := map[mgml.ErrorKind]mgml.WarningKind{
				mgml.ErrUncompiledElement: mgml.WarnUncompiledElement,
				mgml.ErrBrokenHTML:        mgml.WarnBrokenHTML,
				mgml.ErrUnexpectedElement: mgml.WarnUnexpectedElement,
			}[pe.Kind]
			found := false
			for _, w := range ws {
				found = found || w.Kind == want && w.Origin == pe.Origin && w.Span == *pe.Span
			}
			if !found {
				t.Fatalf("strict error %v has no matching warning in %v", pe, ws)
			}
			if pe.Kind != mgml.ErrUnexpectedElement && pe.Message == "" {
				t.Fatalf("strict error %v has no message", pe)
			}
		}
		if serr == nil && err != nil {
			t.Fatalf("strict parse succeeds where the normal parse fails: %v", err)
		}
		if err != nil {
			return
		}
		for _, w := range ws {
			if (w.Kind == mgml.WarnUncompiledElement || w.Kind == mgml.WarnBrokenHTML) && w.Message == "" {
				t.Fatalf("warning %v has no message", w)
			}
		}
		exercise(t, d)
	})
}

func FuzzFromJSON(f *testing.F) {
	for _, s := range corpusInputs(f, "input.json") {
		f.Add([]byte(s[0]))
	}
	// JSON forms of the MJML inputs widen the seed set.
	for _, s := range corpusInputs(f, "input.mjml") {
		if d, _, err := mgml.Parse(s[0], mgml.ParseOptions{}); err == nil {
			if js, err := d.JSON(); err == nil {
				f.Add(js)
			}
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := mgml.FromJSON(data)
		if err != nil {
			return
		}
		exercise(t, d)
	})
}

// FuzzInlineCSS checks the CSS inliner (mj-style inline="inline"): fuzzed CSS
// applied to fuzzed raw HTML and text in the body. Render may return an
// error but must not panic.
func FuzzInlineCSS(f *testing.F) {
	for _, s := range [][3]string{
		{`.x { color: green; }`, `<p class="x" style="color:red">a</p>`, `<b class="x">t</b>`},
		{`#i { color: blue !important; } p { margin: 0 }`, `<div><p id="i">a</p></div>`, `x`},
		{`@media (max-width: 480px) { .x { color: red; } } a:hover { color: red } .x::before { content: "*" }`, `<a class="x">a</a>`, ``},
		{`.a .b > .c + .d ~ .e, :is(.f, .g):not(.h) { color: red }`, `<div class="a"><div class="b"><p class="c"></p><p class="d"></p><p class="e"></p></div></div>`, ``},
		{`.x { color: var(--a); --a: var(--b); --b: var(--a); }`, `<p class="x">a</p>`, ``},
		{`}}} {{{ [[ .x { color: green`, `<table><tr><td class="x">a`, `<!--[if mso]><p class="x">c</p><![endif]-->`},
		{`p { font-family: "a\"b" }`, `<p style="font-family:&quot;x&quot;">&nbsp;&amp;{{ v }}</p>`, `{% if a %}<p>b</p>{% endif %}`},
	} {
		f.Add(s[0], s[1], s[2])
	}
	f.Fuzz(func(t *testing.T, css, raw, text string) {
		src := `<mjml><mj-head><mj-style inline="inline">` + css + `</mj-style></mj-head><mj-body>` +
			`<mj-raw>` + raw + `</mj-raw><mj-section><mj-column><mj-text css-class="x">` + text +
			`</mj-text></mj-column></mj-section></mj-body></mjml>`
		d, _, err := mgml.Parse(src, mgml.ParseOptions{})
		if err != nil {
			return
		}
		if _, err := d.Render(mgml.RenderOptions{}); err != nil {
			t.Logf("render error: %v", err)
		}
	})
}
