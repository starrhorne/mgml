package mgml_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/starrhorne/mgml"
)

// Tests for mj-style inline="inline" (CSS inlining). The acceptance corpus
// has no such case (goldens are built without mrml's css-inline feature), so
// these tests check the behaviour directly.

// doc builds a document with the given mj-head content and mj-text content.
func doc(head, text string) string {
	return `<mjml><mj-head>` + head + `</mj-head><mj-body><mj-section><mj-column>` +
		`<mj-text>` + text + `</mj-text>` +
		`</mj-column></mj-section></mj-body></mjml>`
}

func inlineStyle(css string) string { return `<mj-style inline="inline">` + css + `</mj-style>` }

func render(t *testing.T, src string) string {
	t.Helper()
	d, ws, err := mgml.Parse(src, mgml.ParseOptions{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, w := range ws {
		if w.Kind == mgml.WarnInlineStyleUnsupported {
			t.Errorf("unexpected %s warning", w.Kind)
		}
	}
	html, err := d.Render(mgml.RenderOptions{})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return html
}

func contains(t *testing.T, html string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(html, w) {
			t.Errorf("output does not contain %q\noutput: %s", w, html)
		}
	}
}

func lacks(t *testing.T, html string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(html, b) {
			t.Errorf("output contains %q\noutput: %s", b, html)
		}
	}
}

func TestInlineSelectors(t *testing.T) {
	html := render(t, doc(inlineStyle(`
		.cls { color: green; }
		#ident { font-weight: bold; }
		em { font-style: normal; }
		.outer strong { text-decoration: underline; }
		.other strong { color: red; }
	`), `<p class="cls">a</p><p id="ident">b</p><em>c</em><span class="outer"><b><strong>d</strong></b></span>`))
	contains(t, html,
		`<p class="cls" style="color: green;">a</p>`,
		`<p id="ident" style="font-weight: bold;">b</p>`,
		`<em style="font-style: normal;">c</em>`,
		`<strong style="text-decoration: underline;">d</strong>`,
	)
	lacks(t, html, "color: red", ".cls {", "#ident")
}

func TestInlineSelectorsOnComponents(t *testing.T) {
	// css-class puts the class on the component's outer element; the
	// descendant selector reaches the generated content.
	src := `<mjml><mj-head>` + inlineStyle(`.hero div { letter-spacing: 2px; } td { vertical-align: middle; }`) +
		`</mj-head><mj-body><mj-section><mj-column css-class="hero"><mj-text>x</mj-text></mj-column></mj-section></mj-body></mjml>`
	html := render(t, src)
	contains(t, html, `letter-spacing: 2px;`, `vertical-align: middle;`)
}

func TestInlineMergesWithExistingStyle(t *testing.T) {
	html := render(t, doc(inlineStyle(`.x { color: green; margin: 0; }`),
		`<span class="x" style="color:red;padding:1px;">a</span>`))
	// The existing declarations win; the new one is added before them.
	contains(t, html, `<span class="x" style="margin: 0; color: red; padding: 1px;">a</span>`)
	lacks(t, html, "green")

	// The style mj-text generates on its own div is merged in the same way.
	html = render(t, doc(inlineStyle(`div { color: green; margin: 0; }`), `a`))
	contains(t, html, `<div style="margin: 0; font-family: Ubuntu, Helvetica, Arial, sans-serif; font-size: 13px; line-height: 1; text-align: left; color: #000000;">a</div>`)
}

func TestInlineImportant(t *testing.T) {
	html := render(t, doc(inlineStyle(`.x { color: green !important; } .x { color: blue; }`),
		`<span class="x" style="color:red;">a</span>`))
	contains(t, html, `<span class="x" style="color: green !important;">a</span>`)
	lacks(t, html, "color:red", "color: red", "blue")

	// !important wins over a more specific rule.
	html = render(t, doc(inlineStyle(`p { color: green !important; } #i.x { color: blue; }`),
		`<p id="i" class="x">a</p>`))
	contains(t, html, `style="color: green !important;"`)
}

func TestInlineSpecificityAndOrder(t *testing.T) {
	html := render(t, doc(inlineStyle(`#i { color: blue; } .x { color: green; } p { color: red; }`),
		`<p id="i" class="x">a</p><p class="x">b</p>`))
	contains(t, html, `<p id="i" class="x" style="color: blue;">a</p>`, `<p class="x" style="color: green;">b</p>`)
}

func TestInlineSeveralBlocks(t *testing.T) {
	html := render(t, doc(
		inlineStyle(`.a { color: green; } .b { color: red; }`)+
			inlineStyle(`.c { font-weight: bold; } .b { color: blue; }`),
		`<p class="a">a</p><p class="b">b</p><p class="c">c</p>`))
	contains(t, html,
		`<p class="a" style="color: green;">a</p>`,
		`<p class="b" style="color: blue;">b</p>`, // the later block wins at equal specificity
		`<p class="c" style="font-weight: bold;">c</p>`,
	)
}

func TestInlineAndNormalStylesMixed(t *testing.T) {
	html := render(t, doc(
		`<mj-style>.n { color: red; }</mj-style>`+inlineStyle(`.i { color: green; }`)+`<mj-style inline="no">.m { color: blue; }</mj-style>`,
		`<p class="n">n</p><p class="i">i</p><p class="m">m</p>`))
	contains(t, html,
		`<style type="text/css">.n { color: red; }</style>`,
		`<style type="text/css">.m { color: blue; }</style>`,
		`<p class="n">n</p>`,
		`<p class="i" style="color: green;">i</p>`,
		`<p class="m">m</p>`,
	)
	lacks(t, html, ".i {", "color: red;\"", "color: blue;\"")
}

func TestInlineMediaQueriesStayInStyle(t *testing.T) {
	html := render(t, doc(inlineStyle(`
		.x { color: green; }
		@media only screen and (max-width: 480px) { .x { color: red; } }
		a:hover { color: purple; }
		.x::before { content: "*"; }
	`), `<p class="x">a</p>`))
	contains(t, html, `<p class="x" style="color: green;">a</p>`, `@media only screen and (max-width: 480px)`, `a:hover`, `.x::before`)
	head := html[:strings.Index(html, "</head>")]
	for _, s := range []string{"@media only screen and (max-width: 480px)", "a:hover", ".x::before"} {
		if !strings.Contains(head, s) {
			t.Errorf("%q is not kept in the head", s)
		}
	}
	lacks(t, html, "color: red;\"", "purple;\"", `content: "*";"`)
	// The component media queries are unchanged.
	contains(t, html, `<style type="text/css">@media only screen and (min-width:480px) { .mj-column-per-100 { width:100% !important; max-width:100%; }  }</style>`)
}

func TestInlineInvalidCSS(t *testing.T) {
	for _, css := range []string{
		`.x { color: green`,                      // unclosed block: closed at the end, as in a browser
		`.x { color: ; } .y {}`,                  // empty values
		`}}} .x { color: green; }`,               // stray braces
		`[[ { } .x { color: green; }`,            // a broken selector
		`p:unknown-pseudo { color: red; }`,       // a selector nothing matches
		`p:has(> b) { color: red; }`,             // selectors the matcher may not support
		`p:nth-child(2n+1) { color: red; }`,      //
		`a[href^="https"] { color: red; }`,       //
		`@import url(x.css); @charset "x";`,      // at-rules
		`@media { .x { color: red; }`,            // an unclosed at-rule
		`.x { color: green; /* unclosed`,         // an unclosed comment
		`.x { content: "unclosed }`,              // an unclosed string
		`.x { color: var(--a); --a: var(--a); }`, // a cyclic custom property
		"&\"'\u00a0{}\u00e9\U0001F600\\",         // bytes that are not CSS
	} {
		d, _, err := mgml.Parse(doc(inlineStyle(css), `<p class="x">a</p>`), mgml.ParseOptions{})
		if err != nil {
			t.Fatalf("%q: parse: %v", css, err)
		}
		html, err := d.Render(mgml.RenderOptions{})
		if err != nil {
			t.Errorf("%q: render: %v", css, err)
			continue
		}
		if !strings.Contains(html, `<p class="x"`) || !strings.HasSuffix(html, "</html>") {
			t.Errorf("%q: damaged output: %s", css, html)
		}
	}
}

func TestInlineKeepsDocumentIntact(t *testing.T) {
	src := `<mjml lang="fr" dir="ltr"><mj-head>` +
		`<mj-title>T &amp; t</mj-title>` +
		`<mj-attributes><mj-text font-family='"Roboto", Arial' /></mj-attributes>` +
		inlineStyle(`.x { color: green; }`) +
		`</mj-head><mj-body><mj-section><mj-column>` +
		`<mj-text><p class="x">a &nbsp; &amp; &lt;b&gt; &quot;q&quot; {{ name }} {% if x %}y{% endif %}</p></mj-text>` +
		`<mj-image src="https://example.com/a.png?a=1&b=2" alt="" />` +
		`</mj-column></mj-section></mj-body></mjml>`
	html := render(t, src)
	contains(t, html,
		`<!doctype html><html lang="fr" dir="ltr" xmlns="http://www.w3.org/1999/xhtml" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office">`,
		`<title>T &amp; t</title>`,
		`<!--[if !mso]><!--><meta http-equiv="X-UA-Compatible" content="IE=edge"><!--<![endif]-->`,
		"<!--[if mso]>\n<noscript>\n<xml>\n<o:OfficeDocumentSettings>",
		"<!--[if lte mso 11]>\n<style type=\"text/css\">\n.mj-outlook-group-fix { width:100% !important; }\n</style>\n<![endif]-->",
		`<!--[if mso | IE]><table border="0" cellpadding="0" cellspacing="0" role="presentation" align="center" width="600" style="width:600px;"><tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;"><![endif]-->`,
		`font-family:&quot;Roboto&quot;, Arial;`, // B3 escaping
		`<p class="x" style="color: green;">a &nbsp; &amp; &lt;b&gt; &quot;q&quot; {{ name }} {% if x %}y{% endif %}</p>`,
		`src="https://example.com/a.png?a=1&b=2"`,
	)
	if !strings.HasSuffix(html, "</body></html>") {
		t.Errorf("output does not end with </body></html>")
	}
}

func TestNoInlineStyleRendersAsBefore(t *testing.T) {
	plain := render(t, doc(`<mj-style>.n { color: red; }</mj-style>`, `<p class="n">a<br /></p>`))
	// An inline style with no content (or only white space) changes nothing.
	for _, empty := range []string{inlineStyle(""), inlineStyle(" \n\t ")} {
		got := render(t, doc(`<mj-style>.n { color: red; }</mj-style>`+empty, `<p class="n">a<br /></p>`))
		if got != plain {
			t.Errorf("empty inline style changed the output:\n got %s\nwant %s", got, plain)
		}
	}
	// So does an inline value other than "inline": a normal <style>.
	got := render(t, doc(`<mj-style inline="false">.n { color: red; }</mj-style>`, `<p class="n">a<br /></p>`))
	if got != plain {
		t.Errorf("inline=\"false\" changed the output:\n got %s\nwant %s", got, plain)
	}
}

func TestInlineThroughHeadInclude(t *testing.T) {
	loader := mgml.NewMemoryLoader(map[string]string{
		"head.mjml": `<mj-style inline="inline">.x { color: green; }</mj-style>`,
		"a.css":     `.y { color: blue; }`,
	})
	src := doc(`<mj-include path="head.mjml" /><mj-include path="a.css" type="css" />`, `<p class="x">a</p><p class="y">b</p>`)
	d, _, err := mgml.Parse(src, mgml.ParseOptions{IncludeLoader: loader})
	if err != nil {
		t.Fatal(err)
	}
	html, err := d.Render(mgml.RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	contains(t, html, `<p class="x" style="color: green;">a</p>`, `<p class="y">b</p>`, `<style type="text/css">.y { color: blue; }</style>`)
}

func TestInlineFromJSON(t *testing.T) {
	d, _, err := mgml.Parse(doc(inlineStyle(`.x { color: green; }`), `<p class="x">a</p>`), mgml.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	js, err := d.JSON()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := mgml.FromJSON(js)
	if err != nil {
		t.Fatal(err)
	}
	html, err := d2.Render(mgml.RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	contains(t, html, `<p class="x" style="color: green;">a</p>`)
}

func TestInlineErrorIsReturned(t *testing.T) {
	// The inliner refuses documents over 16 MiB: Render returns an error
	// wrapping ErrInlineCSS, and no HTML.
	big := strings.Repeat("a", 17<<20)
	d, _, err := mgml.Parse(doc(inlineStyle(`p { color: green; }`), big), mgml.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	html, err := d.Render(mgml.RenderOptions{})
	if !errors.Is(err, mgml.ErrInlineCSS) || html != "" {
		t.Fatalf("got error %v and %d bytes, want ErrInlineCSS and no output", err, len(html))
	}
	// Without inline styles the same document renders.
	d, _, err = mgml.Parse(doc("", big), mgml.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Render(mgml.RenderOptions{}); err != nil {
		t.Fatalf("render without inline style: %v", err)
	}
}

// juiceSerialization undoes the two changes the inliner's serializer makes
// to well-formed markup, as juice does for mjml: an empty attribute value is
// written as a bare name, and a void element loses its "/".
var juiceSerialization = strings.NewReplacer(`=""`, "", " />", ">", "/>", ">")

func TestInlineChangesNothingElse(t *testing.T) {
	// An inline style that matches nothing leaves the corpus renders
	// unchanged, apart from the serialization changes above.
	dirs, err := filepath.Glob(filepath.Join(casesDir, "upstream/compare/*"))
	if err != nil {
		t.Fatal(err)
	}
	dirs = append(dirs, filepath.Join(casesDir, "sample/basic"))
	// The HTML parser of the inliner repairs raw HTML that is not valid
	// HTML5. mj-raw content is written as it is (B19), so "<canvas />"
	// there is an open canvas element for the inliner.
	skip := map[string]bool{"mj-raw": true}
	n := 0
	for _, dir := range dirs {
		if skip[filepath.Base(dir)] {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, "input.mjml"))
		if err != nil {
			continue
		}
		want, err := os.ReadFile(filepath.Join(dir, "golden", "render.default.html"))
		if err != nil {
			continue
		}
		style := inlineStyle(".zz-matches-nothing { color: red; }")
		var withStyle string
		switch {
		case bytes.Contains(src, []byte("<mj-head>")):
			withStyle = strings.Replace(string(src), "<mj-head>", "<mj-head>"+style, 1)
		case bytes.Contains(src, []byte("<mj-body")):
			withStyle = strings.Replace(string(src), "<mj-body", "<mj-head>"+style+"</mj-head><mj-body", 1)
		default:
			continue
		}
		d, _, err := mgml.Parse(withStyle, mgml.ParseOptions{})
		if err != nil {
			t.Errorf("%s: parse: %v", dir, err)
			continue
		}
		got, err := d.Render(mgml.RenderOptions{})
		if err != nil {
			t.Errorf("%s: render: %v", dir, err)
			continue
		}
		n++
		if g, w := juiceSerialization.Replace(got), juiceSerialization.Replace(string(want)); g != w {
			i := 0
			for i < len(g) && i < len(w) && g[i] == w[i] {
				i++
			}
			t.Errorf("%s: output differs at byte %d:\n got %q\nwant %q", dir, i, g[max(0, i-80):min(len(g), i+80)], w[max(0, i-80):min(len(w), i+80)])
		}
	}
	if n < 20 {
		t.Fatalf("only %d documents checked", n)
	}
	t.Logf("%d documents checked", n)
}

func TestInlineSurvivesPrint(t *testing.T) {
	src := doc(inlineStyle(`.x { color: green; }`)+`<mj-style>.n { color: red; }</mj-style>`, `<p class="x">a</p>`)
	d, _, err := mgml.Parse(src, mgml.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want, err := d.Render(mgml.RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for name, printed := range map[string]string{"dense": d.PrintDense(), "pretty": d.PrintPretty()} {
		if !strings.Contains(printed, `<mj-style inline="inline">`) || !strings.Contains(printed, "<mj-style>") {
			t.Errorf("%s print lost or added the inline attribute:\n%s", name, printed)
		}
		got := render(t, printed)
		switch {
		case name == "dense" && got != want:
			t.Errorf("dense print: the reparsed document renders differently")
		case !strings.Contains(got, `<p class="x" style="color: green;">`):
			// The pretty print re-indents text (D14), so only the inlining
			// is compared.
			t.Errorf("%s print: the reparsed document is not inlined", name)
		}
	}
	// Other values are kept as written, with " as &quot;.
	d, _, err = mgml.Parse(doc(`<mj-style inline='no"'>.n {}</mj-style>`, "a"), mgml.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := d.PrintDense(); !strings.Contains(got, `<mj-style inline="no&quot;">.n {}</mj-style>`) {
		t.Errorf("dense print: %s", got)
	}
}
