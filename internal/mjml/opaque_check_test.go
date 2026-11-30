package mjml

import (
	"strings"
	"testing"
)

// opaqueWarnings parses src and returns the warnings of the given kind.
func opaqueWarnings(t *testing.T, src string, opts ParseOptions, kind string) []Warning {
	t.Helper()
	if opts.Loader == nil {
		opts.Loader = mapLoader{}
	}
	_, ws, err := Parse(src, opts)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	var out []Warning
	for _, w := range ws {
		if w.Kind == kind {
			out = append(out, w)
		}
	}
	return out
}

// spanTexts returns the source text of each warning's span.
func spanTexts(src string, ws []Warning) []string {
	var out []string
	for _, w := range ws {
		out = append(out, src[w.Span.Start:w.Span.End])
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestUncompiledElement(t *testing.T) {
	cases := []struct {
		name string
		in   string // content of mj-body
		want []string
	}{
		{"typo in mj-text", `<mj-text>hi <mj-buton>x</mj-buton></mj-text>`, []string{"<mj-buton"}},
		{"include in mj-text", `<mj-text><mj-include path="foot" /></mj-text>`, []string{"<mj-include"}},
		{"component in mj-button", `<mj-button><mj-txt>Go</mj-txt></mj-button>`, []string{"<mj-txt"}},
		{"image in mj-table", `<mj-table><tr><td><mj-image src="x" /></td></tr></mj-table>`, []string{"<mj-image"}},
		{"section in mj-raw", `<mj-raw><mj-section></mj-section></mj-raw>`, []string{"<mj-section"}},
		{"uppercase", `<mj-text><MJ-Text>a</MJ-Text></mj-text>`, []string{"<MJ-Text"}},
		{"two in order", `<mj-text><mj-a><mj-b/></mj-text>`, []string{"<mj-a", "<mj-b"}},
		{"in other ending tags", `<mj-section><mj-column><mj-navbar><mj-navbar-link href="#"><mj-x></mj-x></mj-navbar-link></mj-navbar>` +
			`<mj-social><mj-social-element name="web"><mj-y/></mj-social-element></mj-social>` +
			`<mj-accordion><mj-accordion-element><mj-accordion-title>t</mj-accordion-title><mj-accordion-text><mj-z/></mj-accordion-text></mj-accordion-element></mj-accordion></mj-column></mj-section>`,
			[]string{"<mj-x", "<mj-y", "<mj-z"}},
		{"conditional comment is markup for Outlook", `<mj-text><!--[if mso]><mj-x><![endif]--></mj-text>`, []string{"<mj-x"}},
		{"revealed conditional", `<mj-text><!--[if !mso]><!--><mj-x><!--<![endif]--></mj-text>`, []string{"<mj-x"}},
		{"after a comment", `<mj-text><!-- <mj-a> --><mj-b></mj-text>`, []string{"<mj-b"}},
		{"in an end-tag-like attribute list", `<mj-text><a href="x" <mj-a>y</a></mj-text>`, nil},
		// Silent cases.
		{"plain comment", `<mj-text><!-- <mj-x>hi</mj-x> --></mj-text>`, nil},
		{"comment with dashes", `<mj-text><!-- a -- <mj-x> --!> </mj-text>`, nil},
		{"attribute value", `<mj-text><a title="<mj-x>" href='<mj-y/>'>a</a></mj-text>`, nil},
		{"escaped text", `<mj-text>&lt;mj-text&gt; and &lt;mj-button</mj-text>`, nil},
		{"text that is not a tag", `<mj-text>1 < mj-x, a <3 mj-y</mj-text>`, nil},
		{"end tag only", `<mj-text></mj-x></mj-text>`, nil},
		{"mj- inside style", `<mj-text><style>/* <mj-x> */ a>b{}</style></mj-text>`, nil},
		{"mj- inside script", `<mj-text><script>if(a<b){x="<mj-y>"}</script></mj-text>`, nil},
		{"ordinary html", `<mj-text><p class="a">x<br/><img src="i"/></p></mj-text>`, nil},
		{"mj-text with a prefix", `<mj-text><o:mj-x></o:mj-x></mj-text>`, nil},
		{"component outside opaque content", `<mj-section><mj-column><mj-text>a</mj-text></mj-column></mj-section>`, nil},
	}
	for _, c := range cases {
		src := body(c.in)
		got := spanTexts(src, opaqueWarnings(t, src, ParseOptions{}, WarnUncompiledElement))
		if !sameStrings(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestUncompiledElementMessage(t *testing.T) {
	src := body(`<mj-text>hi <mj-buton>x</mj-buton><mj-include path="f"/></mj-text>`)
	ws := opaqueWarnings(t, src, ParseOptions{}, WarnUncompiledElement)
	if len(ws) != 2 {
		t.Fatalf("got %d warnings", len(ws))
	}
	for _, want := range []string{"<mj-buton> inside <mj-text>", "copied to the email as written", "not allowed in HTML content"} {
		if !strings.Contains(ws[0].Message, want) {
			t.Errorf("message %q lacks %q", ws[0].Message, want)
		}
	}
	if !strings.Contains(ws[1].Message, "is not loaded in this place") {
		t.Errorf("include message %q", ws[1].Message)
	}
}

func TestUncompiledElementPositions(t *testing.T) {
	// Root: the span starts at "<".
	src := "<mjml>\n<mj-body>\n<mj-text>a <mj-b/></mj-text></mj-body></mjml>"
	ws := opaqueWarnings(t, src, ParseOptions{}, WarnUncompiledElement)
	if len(ws) != 1 || ws[0].Origin != (Origin{}) || src[ws[0].Span.Start:ws[0].Span.End] != "<mj-b" {
		t.Fatalf("root: %+v", ws)
	}
	// Include: the span is an offset into the included file.
	inc := "<mj-section><mj-column>\n<mj-text>x\n <mj-oops></mj-oops></mj-text></mj-column></mj-section>"
	src = `<mjml><mj-body><mj-include path="part" /></mj-body></mjml>`
	ws = opaqueWarnings(t, src, ParseOptions{Loader: mapLoader{"part": inc}}, WarnUncompiledElement)
	if len(ws) != 1 {
		t.Fatalf("include: %+v", ws)
	}
	w := ws[0]
	if w.Origin != (Origin{Include: true, Path: "part"}) || inc[w.Span.Start:w.Span.End] != "<mj-oops" {
		t.Errorf("include: origin %v span %v (%q)", w.Origin, w.Span, inc[w.Span.Start:w.Span.End])
	}
}

func TestUncompiledElementStrict(t *testing.T) {
	src := body(`<mj-text>ok <mj-buton>x</mj-buton></mj-text>`)
	if e := parseErr(t, src, ParseOptions{}); e != nil {
		t.Fatalf("not strict: %v", e)
	}
	start := strings.Index(src, "<mj-buton")
	e := parseErr(t, src, ParseOptions{Strict: true})
	checkErr(t, "strict", e, ErrUncompiledElement, Origin{}, Span{start, start + len("<mj-buton")})
	if e != nil && !strings.Contains(e.Message, "<mj-buton> inside <mj-text>") {
		t.Errorf("message %q", e.Message)
	}
	// Strict, in an include.
	inc := "<mj-section><mj-column><mj-text><mj-oops/></mj-text></mj-column></mj-section>"
	src = `<mjml><mj-body><mj-include path="part" /></mj-body></mjml>`
	e = parseErr(t, src, ParseOptions{Strict: true, Loader: mapLoader{"part": inc}})
	at := strings.Index(inc, "<mj-oops")
	checkErr(t, "strict include", e, ErrUncompiledElement, Origin{Include: true, Path: "part"}, Span{at, at + len("<mj-oops")})
}

// The text of an element is the same with and without the check.
func TestOpaqueCheckKeepsText(t *testing.T) {
	src := body(`<mj-text>hi <mj-buton>x</mj-buton></mj-text>`)
	d, _, err := Parse(src, ParseOptions{Loader: mapLoader{}})
	if err != nil {
		t.Fatal(err)
	}
	html := d.PrintDense()
	if !strings.Contains(html, "hi <mj-buton>x</mj-buton>") {
		t.Errorf("text changed: %s", html)
	}
}
