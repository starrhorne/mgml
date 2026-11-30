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

type brokenCase struct {
	name string
	in   string   // content of mj-body
	want []string // the text of each span, in order
	msg  string   // part of the first message
}

func runBrokenCases(t *testing.T, cases []brokenCase) {
	t.Helper()
	for _, c := range cases {
		src := body(c.in)
		ws := opaqueWarnings(t, src, ParseOptions{}, WarnBrokenHTML)
		got := spanTexts(src, ws)
		if !sameStrings(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			continue
		}
		if c.msg != "" && !strings.Contains(ws[0].Message, c.msg) {
			t.Errorf("%s: message %q lacks %q", c.name, ws[0].Message, c.msg)
		}
	}
}

func TestBrokenHTMLComments(t *testing.T) {
	runBrokenCases(t, []brokenCase{
		{"unclosed comment, the button disappears", `<mj-text>Hi <!-- todo</mj-text><mj-button href="#">Buy</mj-button>`,
			[]string{"<!--"}, "<!-- in <mj-text> is not closed; the rest of the email would be hidden"},
		{"unclosed comment in mj-raw", `<mj-raw><!-- x</mj-raw>`, []string{"<!--"}, "<mj-raw>"},
		{"unclosed conditional comment", `<mj-text><!--[if mso]><b>x</mj-text>`, []string{"<!--"}, "not closed"},
		{"unclosed comment in mj-button", `<mj-button>a<!--b</mj-button>`, []string{"<!--"}, "<mj-button>"},
		{"closed comments", `<mj-text><!-- a --> <!---> <!--> <!-- b --!> </mj-text>`, nil, ""},
		{"markup in a comment is not checked", `<mj-text><!-- <b then <span/> <![CDATA[ </ x --></mj-text>`, nil, ""},
	})
}

// The Outlook conditional comments.
func TestBrokenHTMLConditional(t *testing.T) {
	runBrokenCases(t, []brokenCase{
		// The repros: the comments are balanced, but the Outlook table is
		// opened (or closed) with no match in the same element.
		{"ghost table opened only", `<mj-text><!--[if mso]><table><tr><td><![endif]-->a</mj-text>`,
			[]string{"<table"}, "<table> for Outlook in <mj-text> is not closed in the same element"},
		{"ghost table closed only", `<mj-text>b<!--[if mso]></td></tr></table><![endif]--></mj-text>`,
			[]string{"</table"}, "closes no table that is open in the same element"},
		{"ghost table opened and closed", `<mj-text><!--[if mso]><table><tr><td><![endif]-->a<!--[if mso]></td></tr></table><![endif]--></mj-text>`, nil, ""},
		{"ghost table in one conditional", `<mj-text><!--[if mso | IE]><table><tr><td>a</td></tr></table><![endif]--></mj-text>`, nil, ""},
		{"td and tr only are not reported", `<mj-text><!--[if mso]></td><td><![endif]-->a<!--[if mso]></tr><tr><![endif]--></mj-text>`, nil, ""},
		{"table in a revealed section is real html", `<mj-text><!--[if !mso]><!--><table><tr><td><!--<![endif]-->a</mj-text>`, nil, ""},
		{"unclosed table outside a conditional is not reported", `<mj-text><table><tr><td>a</mj-text>`, nil, ""},
		{"in mj-button", `<mj-button><!--[if mso]><table><![endif]--></mj-button>`, []string{"<table"}, "<mj-button>"},
		{"split ghost table in mj-raw is silent", `<mj-raw><!--[if mso]><table><tr><td><![endif]--></mj-raw><mj-text>x</mj-text>` +
			`<mj-raw><!--[if mso]></td></tr></table><![endif]--></mj-raw>`, nil, ""},
		// Delimiters that do not match.
		{"open, no endif", `<mj-text><!--[if mso]>a <!-- c --></mj-text>`, []string{"<!--[if mso]>"}, "has no matching <![endif]-->"},
		{"endif, no open", `<mj-text>b <![endif]--> c</mj-text>`, []string{"<![endif]"}, "has no matching <!--[if ...]>"},
		{"revealed end, no open", `<mj-text>b <!--<![endif]--> c</mj-text>`, []string{"<!--<![endif]"}, ""},
		{"revealed open, no end", `<mj-text><!--[if !mso]><!--> a</mj-text>`, []string{"<!--[if !mso]>"}, ""},
		{"extra endif", `<mj-text><!--[if mso]>a<![endif]--><![endif]--></mj-text>`, []string{"<![endif]"}, ""},
		{"endif in mj-button", `<mj-button><![endif]--></mj-button>`, []string{"<![endif]"}, "<mj-button>"},
		{"conditional comment without a close", `<mj-text><!--[if mso]>a</mj-text>`, []string{"<!--"}, "not closed"},
		// Balanced, including the downlevel-revealed forms.
		{"hidden", `<mj-text><!--[if mso]>a<![endif]--></mj-text>`, nil, ""},
		{"revealed", `<mj-text><!--[if !mso]><!-->a<!--<![endif]--></mj-text>`, nil, ""},
		{"revealed without a comment", `<mj-text><![if !mso]>a<![endif]></mj-text>`, nil, ""},
		{"two, mixed", `<mj-text><!--[if mso]>a<![endif]--><!--[if !mso]><!-->b<!--<![endif]--></mj-text>`, nil, ""},
		{"nested", `<mj-text><!--[if mso]>a<!--[if IE]>b<![endif]--><![endif]--></mj-text>`, nil, ""},
		{"case", `<mj-text><!--[IF mso]>a<![ENDIF]--></mj-text>`, nil, ""},
		// mj-raw is not checked for balance.
		{"mj-raw open only", `<mj-raw><!--[if mso]><table><tr><td><![endif]--></mj-raw>`, nil, ""},
		{"mj-raw close only", `<mj-raw><!--[if mso]></td></tr></table><![endif]--></mj-raw>`, nil, ""},
		{"mj-raw revealed open only", `<mj-raw><!--[if !mso]><!--></mj-raw>`, nil, ""},
		{"mj-raw endif only", `<mj-raw><![endif]--></mj-raw>`, nil, ""},
	})
}

func TestBrokenHTMLLessThan(t *testing.T) {
	runBrokenCases(t, []brokenCase{
		{"tag name then the end", `<mj-text>Save if price<b then</mj-text>`, []string{"<b"}, `"<b then" in <mj-text> is not a tag`},
		{"slash and a space", `<mj-text>a </ b</mj-text>`, []string{"</"}, "an end tag"},
		{"empty end tag", `<mj-text>a </> b</mj-text>`, []string{"</"}, ""},
		{"end tag without a >", `<mj-text>a </b</mj-text>`, []string{"</b"}, "an end tag"},
		{"bang that is not a comment", `<mj-text>a <!x b</mj-text>`, []string{"<!"}, "a comment or a doctype"},
		{"unterminated quote", `<mj-text><a href="x>y</a></mj-text>`, []string{"<a"}, "a tag"},
		{"doctype", `<mj-raw><!DOCTYPE html></mj-raw>`, nil, ""},
		{"text", `<mj-text>a < b, <3, 1<2, 5 <= 6, &lt;b, <% x %>, <? p ?>, a<</mj-text>`, nil, ""},
		{"long snippet", "<mj-text>x <b a=\"1\" b=\"2\" c=\"3\" d=\"é\" </mj-text>", []string{"<b"}, "..."},
		{"two", `<mj-text>a<b then <i</mj-text>`, []string{"<b"}, ""},
	})
}

func TestBrokenHTMLSelfClosing(t *testing.T) {
	runBrokenCases(t, []brokenCase{
		{"span", `<mj-text><span style="color:red"/></mj-text>`, []string{"<span"}, "<span/> in <mj-text> is not self-closing in HTML"},
		{"a div p td", `<mj-text><a href="x"/><div/><p/><td/></mj-text>`, []string{"<a", "<div", "<p", "<td"}, ""},
		{"uppercase", `<mj-text><SPAN/></mj-text>`, []string{"<SPAN"}, ""},
		{"void, any case", `<mj-text><br/><BR /><img src="x"/><IMG src="x" /><hr/><input/><meta/><link/><wbr/></mj-text>`, nil, ""},
		{"prefixed", `<mj-text><o:p/><v:fill color="x"/><w:foo/></mj-text>`, nil, ""},
		{"svg and math", `<mj-text><svg viewBox="0 0 1 1"><path d="M0"/><g/></svg><math><mi/></math></mj-text>`, nil, ""},
		{"after svg", `<mj-text><svg><g/></svg><span/></mj-text>`, []string{"<span"}, ""},
		{"unquoted value ending in a slash", `<mj-text><a href=x/>y</a></mj-text>`, nil, ""},
		{"an mj tag is only uncompiled", `<mj-text><mj-image/></mj-text>`, nil, ""},
		{"in mj-raw", `<mj-raw><div/></mj-raw>`, []string{"<div"}, "<mj-raw>"},
		{"in mj-table", `<mj-table><tr><td/></tr></mj-table>`, []string{"<td"}, ""},
	})
}

func TestBrokenHTMLCDATA(t *testing.T) {
	runBrokenCases(t, []brokenCase{
		{"cdata", `<mj-text><![CDATA[ hidden ]]></mj-text>`, []string{"<![CDATA["}, "read as a comment"},
		{"cdata, lowercase", `<mj-raw><![cdata[x]]></mj-raw>`, []string{"<![cdata["}, ""},
	})
}

func TestBrokenHTMLNotReported(t *testing.T) {
	runBrokenCases(t, []brokenCase{
		{"misnested and unclosed formatting tags", `<mj-text><b><i>x</b></i><a href="x"><p><li><td>y</mj-text>`, nil, ""},
		{"uppercase, unquoted, duplicate", `<mj-text><A HREF=x HREF=y CLASS=z>a</A><TD ALIGN=left>b</mj-text>`, nil, ""},
		{"markup in style and script", `<mj-text><style>a<b{}</style><script>if(a<b)x</script><textarea><b</textarea></mj-text>`, nil, ""},
		{"stray end tags", `<mj-text></b></td></table>x</mj-text>`, nil, ""},
		{"entities", `<mj-text>&lt;b &amp;&nbsp;&#60;</mj-text>`, nil, ""},
		{"template tags", `<mj-text>{{#if a}}x{{/if}} {% if a %}y{% endif %}</mj-text>`, nil, ""},
		{"tag with a newline", "<mj-text><a\n href=\"x\"\n>y</a></mj-text>", nil, ""},
	})
}

func TestBrokenHTMLPositionsAndStrict(t *testing.T) {
	src := "<mjml>\n<mj-body>\n<mj-text>Hi <!-- todo</mj-text><mj-button href=\"#\">Buy</mj-button></mj-body></mjml>"
	ws := opaqueWarnings(t, src, ParseOptions{}, WarnBrokenHTML)
	at := strings.Index(src, "<!--")
	if len(ws) != 1 || ws[0].Span != (Span{at, at + 4}) || ws[0].Origin != (Origin{}) {
		t.Fatalf("root: %+v", ws)
	}
	// An include.
	inc := "<mj-section><mj-column>\n<mj-text>a\n b <span/></mj-text></mj-column></mj-section>"
	main := `<mjml><mj-body><mj-include path="part" /></mj-body></mjml>`
	opts := ParseOptions{Loader: mapLoader{"part": inc}}
	ws = opaqueWarnings(t, main, opts, WarnBrokenHTML)
	at = strings.Index(inc, "<span")
	if len(ws) != 1 || ws[0].Span != (Span{at, at + len("<span")}) || ws[0].Origin != (Origin{Include: true, Path: "part"}) {
		t.Fatalf("include: %+v", ws)
	}
	// Strict: the first finding, by position, is the error.
	both := body(`<mj-text><span/> <mj-x/> <!-- z</mj-text>`)
	if e := parseErr(t, both, ParseOptions{}); e != nil {
		t.Fatalf("not strict: %v", e)
	}
	opts.Strict = true
	checkErr(t, "strict include", parseErr(t, main, opts), ErrBrokenHTML,
		Origin{Include: true, Path: "part"}, Span{at, at + len("<span")})
	s0 := strings.Index(both, "<span")
	e := parseErr(t, both, ParseOptions{Strict: true})
	checkErr(t, "strict first", e, ErrBrokenHTML, Origin{}, Span{s0, s0 + len("<span")})
	if e != nil && e.Message == "" {
		t.Error("strict error has no message")
	}
}

func TestStrictUnknownElement(t *testing.T) {
	src := body(`<mj-section><mj-column><mj-buton>x</mj-buton></mj-column></mj-section>`)
	start := strings.Index(src, "<mj-buton")
	span := Span{start, start + len("<mj-buton")}
	// Not strict: a warning, as before.
	ws := opaqueWarnings(t, src, ParseOptions{}, WarnUnexpectedElement)
	if len(ws) != 1 || ws[0].Span != span || ws[0].Message != "" {
		t.Fatalf("not strict: %+v", ws)
	}
	// Strict: an error at the same span.
	e := parseErr(t, src, ParseOptions{Strict: true})
	checkErr(t, "strict", e, ErrUnexpectedElement, Origin{}, span)
	if e != nil && !strings.Contains(e.Message, "<mj-buton> is not an MJML component") {
		t.Errorf("message %q", e.Message)
	}
	// Directly in mj-body, and under <mjml>.
	for _, in := range []string{
		`<mjml><mj-body><mj-buton/></mj-body></mjml>`,
		`<mjml><mj-buton/><mj-body></mj-body></mjml>`,
	} {
		at := strings.Index(in, "<mj-buton")
		checkErr(t, in, parseErr(t, in, ParseOptions{Strict: true}), ErrUnexpectedElement, Origin{}, Span{at, at + 9})
		if e := parseErr(t, in, ParseOptions{}); e != nil {
			t.Errorf("%s: not strict: %v", in, e)
		}
	}
	// In an include.
	inc := "<mj-section><mj-column><mj-buton/></mj-column></mj-section>"
	main := `<mjml><mj-body><mj-include path="part" /></mj-body></mjml>`
	at := strings.Index(inc, "<mj-buton")
	checkErr(t, "include", parseErr(t, main, ParseOptions{Strict: true, Loader: mapLoader{"part": inc}}),
		ErrUnexpectedElement, Origin{Include: true, Path: "part"}, Span{at, at + 9})
	// Other unknown elements are still only raw nodes: no error, no warning.
	ok := body(`<mj-section><mj-column><blink>x</blink><MJ-X/><o:p/></mj-column></mj-section>`)
	if e := parseErr(t, ok, ParseOptions{Strict: true}); e != nil {
		t.Errorf("strict, other elements: %v", e)
	}
}

// Strict returns the first finding in the document, whatever its kind.
func TestStrictFirstFinding(t *testing.T) {
	src := body(`<mj-section><mj-column><mj-text>a<!-- b</mj-text></mj-column></mj-section><mj-section><mj-column><mj-buton/></mj-column></mj-section>`)
	at := strings.Index(src, "<!--")
	checkErr(t, "first", parseErr(t, src, ParseOptions{Strict: true}), ErrBrokenHTML, Origin{}, Span{at, at + 4})
}

// A template with no finding parses the same in Strict mode.
func TestStrictCleanTemplate(t *testing.T) {
	src := body(`<mj-section><mj-column><mj-text>a <b>b</b> <br/> 1 < 2</mj-text>` +
		`<mj-raw><!--[if mso]><table><tr><td><![endif]--></mj-raw><mj-raw><!--[if mso]></td></tr></table><![endif]--></mj-raw>` +
		`</mj-column></mj-section>`)
	a, wa, err := Parse(src, ParseOptions{Loader: mapLoader{}})
	if err != nil {
		t.Fatal(err)
	}
	b, wb, err := Parse(src, ParseOptions{Loader: mapLoader{}, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(wa)+len(wb) != 0 || a.PrintDense() != b.PrintDense() {
		t.Errorf("warnings %v %v", wa, wb)
	}
}

// scanOpaque never panics, and every finding is a span inside the text that
// starts at "<", in order.
func TestScanOpaqueRandom(t *testing.T) {
	pieces := []string{"<", ">", "/", "!", "--", "<!--", "-->", "<![endif]-->", "<!--[if mso]>", "<!--[if !mso]><!-->", "<!--<![endif]-->",
		"<![CDATA[", "<![if x]>", "<![endif]>", "<mj-a", "<table", "</table>", "<svg", "</svg>", "<script>", "</script>", "<style", "<b", "<br/>",
		"<span/>", "<o:p/>", `"`, "'", "=", " ", "\n", "é", "x", "1", "]>", "[if"}
	state := uint32(7)
	next := func(n int) int {
		state = state*1664525 + 1013904223
		return int(state>>8) % n
	}
	for range 20000 {
		var b strings.Builder
		for k := next(14); k >= 0; k-- {
			b.WriteString(pieces[next(len(pieces))])
		}
		s := b.String()
		for _, host := range []string{TagMjText, TagMjRaw} {
			last := -1
			for _, f := range scanOpaque(s, host) {
				if f.start < 0 || f.end > len(s) || f.start >= f.end || s[f.start] != '<' || f.start < last || f.msg == "" {
					t.Fatalf("%q in %s: bad finding %+v", s, host, f)
				}
				last = f.start
			}
		}
	}
}
