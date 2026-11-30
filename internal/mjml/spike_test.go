package mjml

import (
	"strings"
	"testing"
)

// Unit tests for the spike fixes M1 to M3 (see acceptance/README.md, B18 to
// B21). The acceptance cases check the full output; these check the rules.

var testRenderOpts = RenderOptions{SocialIconOrigin: "x/", Fonts: map[string]string{}}

func render(t *testing.T, src string, opts RenderOptions) string {
	t.Helper()
	m, _, err := Parse(src, ParseOptions{Loader: mapLoader{}})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	html, err := m.Render(opts)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return html
}

func TestCloseTagNames(t *testing.T) {
	text := func(s string) string {
		return body("<mj-section><mj-column><mj-text>" + s + "</mj-text></mj-column></mj-section>")
	}
	at := func(src, sub string) Span {
		i := strings.Index(src, sub)
		return Span{i, i + len(sub)}
	}
	cases := []struct{ name, src, close string }{
		{"wrong name", text("<p>x</div>"), "</div>"},
		{"unclosed in mj-text", text("<p>x"), "</mj-text>"},
		{"prefix differs", text("<o:p>x</p>"), "</p>"},
		{"wrong mj close", body("<mj-section><mj-column></mj-section>"), "</mj-section>"},
	}
	for _, c := range cases {
		checkErr(t, c.name, parseErr(t, c.src, ParseOptions{}), ErrUnexpectedToken, Origin{}, at(c.src, c.close))
	}
	// Void close tags keep the B4 rule.
	for _, ok := range []string{text("a</br>b"), text("<p>a</img>b</p>"), text("<br></br>"), text("<o:p>x</o:p>")} {
		if e := parseErr(t, ok, ParseOptions{}); e != nil {
			t.Errorf("%s: %v", ok, e)
		}
	}
	// An element open at the end of an included file is unexpected-eof at
	// its start tag, not an error at the wrapper's close tag.
	src := body(`<mj-include path="a" type="html" />`)
	checkErr(t, "include", parseErr(t, src, ParseOptions{Loader: mapLoader{"a": "x<p>y"}}),
		ErrUnexpectedEOF, Origin{Include: true, Path: "a"}, Span{1, 3})
}

func TestOpaqueMjRaw(t *testing.T) {
	cases := []struct{ name, raw, text string }{
		{"empty", "", ""},
		{"whitespace stays", "\n  <p>x</p>\n", "\n  <p>x</p>\n"},
		{"unbalanced", "<!--[if mso]><table><tr><td><![endif]-->", "<!--[if mso]><table><tr><td><![endif]-->"},
		{"lt in text", "a < b", "a < b"},
		{"longer name", "<mj-rawx>a</mj-rawx><mj-raw-b/>", "<mj-rawx>a</mj-rawx><mj-raw-b/>"},
	}
	for _, c := range cases {
		for _, ctx := range []string{"body", "head"} {
			src := body("<mj-raw>" + c.raw + "</mj-raw>")
			if ctx == "head" {
				src = "<mjml><mj-head><mj-raw>" + c.raw + "</mj-raw></mj-head></mjml>"
			}
			m, _, err := Parse(src, ParseOptions{Loader: mapLoader{}})
			if err != nil {
				t.Errorf("%s in %s: %v", c.name, ctx, err)
				continue
			}
			var raw *MjRaw
			if ctx == "head" {
				raw = m.Head.Children[0].(*MjRaw)
			} else {
				raw = m.Body.Children[0].(*MjRaw)
			}
			switch {
			case c.text == "" && len(raw.Children) != 0:
				t.Errorf("%s in %s: got %d children, want none", c.name, ctx, len(raw.Children))
			case c.text != "" && (len(raw.Children) != 1 || raw.Children[0].(*Text).Content != c.text):
				t.Errorf("%s in %s: got %#v, want one text %q", c.name, ctx, raw.Children, c.text)
			}
		}
	}
	// The spike repro: a ghost table split across two mj-raw.
	html := render(t, body(`<mj-section><mj-column>
  <mj-raw><!--[if mso]><table><tr><td><![endif]--></mj-raw>
  <mj-text>Regular text content</mj-text>
  <mj-raw><!--[if mso]></td></tr></table><![endif]--></mj-raw>
</mj-column></mj-section>`), testRenderOpts)
	if strings.Contains(html, "<mj-") {
		t.Error("the output holds a literal mj-* tag")
	}
	i := strings.Index(html, "<!--[if mso]><table><tr><td><![endif]-->")
	j := strings.Index(html, "Regular text content")
	k := strings.Index(html, "<!--[if mso]></td></tr></table><![endif]-->")
	if i < 0 || !(i < j && j < k) {
		t.Errorf("want the two conditional comments around the text; got positions %d %d %d", i, j, k)
	}
	// DisableComments does not remove comments in mj-raw.
	opts := testRenderOpts
	opts.DisableComments = true
	if html := render(t, body("<mj-raw><!-- keep --></mj-raw>"), opts); !strings.Contains(html, "<!-- keep -->") {
		t.Error("a comment in mj-raw must stay with DisableComments")
	}
	// No close tag: unexpected-eof at the mj-raw start tag.
	checkErr(t, "unclosed mj-raw", parseErr(t, "<mjml><mj-body><mj-raw><p>", ParseOptions{}),
		ErrUnexpectedEOF, Origin{}, Span{15, 22})
}

func TestWrapperRawChildren(t *testing.T) {
	const section = `<mj-section><mj-column><mj-text>y</mj-text></mj-column></mj-section>`
	cases := []struct{ name, child, want string }{
		{"mj-raw", `<mj-raw><div style="font-size:16px">x</div></mj-raw>`, `<div style="font-size:16px">x</div>`},
		{"comment", `<!-- c -->`, `<!-- c -->`},
		{"text", `Bare text`, `Bare text`},
	}
	for _, c := range cases {
		html := render(t, body("<mj-wrapper>"+c.child+section+"</mj-wrapper>"), testRenderOpts)
		// The child must come right after a closed conditional comment and
		// be followed by a new one.
		if !strings.Contains(html, "<![endif]-->"+c.want+"<!--[if mso | IE]>") {
			t.Errorf("%s: the child is not outside the Outlook-only comment", c.name)
		}
	}
	// A type="html" include of bare text goes through an mj-wrapper.
	m, _, err := Parse(body(`<mj-section><mj-column><mj-include path="foot" type="html" /></mj-column></mj-section>`),
		ParseOptions{Loader: mapLoader{"foot": "Bare footer text"}})
	if err != nil {
		t.Fatal(err)
	}
	html, err := m.Render(testRenderOpts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "<![endif]-->Bare footer text<!--[if mso | IE]>") {
		t.Error("include: the text is not outside the Outlook-only comment")
	}
}

func TestHasCellspacing(t *testing.T) {
	cases := map[string]bool{
		"": false, "0": false, "0px": false, "00.0": false, "abc": false, ".": false,
		"1": true, "2px": true, "0.5": true, ".5": true, "-3": true, "0.0.5": false, "1.2.3": true,
	}
	for v, want := range cases {
		if got := hasCellspacing(Some(v)); got != want {
			t.Errorf("hasCellspacing(%q) = %v, want %v", v, got, want)
		}
	}
	if hasCellspacing(Opt[string]{}) {
		t.Error("no value: want false")
	}
	table := func(attrs string) string {
		return render(t, body(`<mj-section><mj-column><mj-table`+attrs+`><tr><td>1</td></tr></mj-table></mj-column></mj-section>`), testRenderOpts)
	}
	if strings.Contains(table(` border="1px solid #ddd"`), "border-collapse:separate") {
		t.Error("border alone must not add border-collapse:separate")
	}
	if !strings.Contains(table(` cellspacing="2"`), "border-collapse:separate") {
		t.Error("cellspacing 2 must add border-collapse:separate")
	}
}

func TestUnknownMjElementWarning(t *testing.T) {
	cases := []struct {
		name, src string
		spans     []Span
	}{
		{"in a section", body("<mj-section><mj-bogus /></mj-section>"), []Span{{27, 36}}},
		{"in raw HTML", body("<div><mj-buton>x</mj-buton></div>"), []Span{{20, 29}}},
		{"known component", body("<mj-section><mj-column></mj-column></mj-section>"), nil},
		{"uppercase", body("<MJ-TEXT>x</MJ-TEXT>"), nil},
		{"prefixed", body("<o:mj-text>x</o:mj-text>"), nil},
		// An element ignored under <mjml> keeps its one warning.
		{"ignored under mjml", "<mjml><mj-style>x</mj-style><mj-body></mj-body></mjml>", []Span{{6, 15}}},
	}
	for _, c := range cases {
		_, ws, err := Parse(c.src, ParseOptions{Loader: mapLoader{}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		var got []Span
		for _, w := range ws {
			if w.Kind == WarnUnexpectedElement {
				got = append(got, w.Span)
			}
		}
		if len(got) != len(c.spans) || (len(got) > 0 && got[0] != c.spans[0]) {
			t.Errorf("%s: unexpected-element warnings at %v, want %v", c.name, got, c.spans)
		}
	}
}
