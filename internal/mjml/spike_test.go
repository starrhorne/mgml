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
	// HTML in a column is parsed as elements (in mj-text it is opaque).
	text := func(s string) string {
		return body("<mj-section><mj-column><div>" + s + "</div></mj-column></mj-section>")
	}
	at := func(src, sub string) Span {
		i := strings.Index(src, sub)
		return Span{i, i + len(sub)}
	}
	cases := []struct{ name, src, close string }{
		{"wrong name", text("<p>x</div>"), "</div>"},
		{"unclosed in div", text("<p>x"), "</div>"},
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

// TestOpaqueEndingTags checks R11 (B26): the content of the other ending
// tags is opaque too.
func TestOpaqueEndingTags(t *testing.T) {
	col := func(s string) string { return body("<mj-section><mj-column>" + s + "</mj-column></mj-section>") }
	wrap := map[string][2]string{
		TagMjText:          {"", ""},
		TagMjButton:        {"", ""},
		TagMjTable:         {"", ""},
		TagMjNavbarLink:    {"<mj-navbar>", "</mj-navbar>"},
		TagMjSocialElement: {"<mj-social>", "</mj-social>"},
		TagMjAccordionText: {"<mj-accordion><mj-accordion-element>", "</mj-accordion-element></mj-accordion>"},
	}
	children := func(m *Mjml) []Child {
		var found []Child
		var walk func(cs []Child)
		walk = func(cs []Child) {
			for _, c := range cs {
				switch e := c.(type) {
				case *MjText:
					found = e.Children
				case *MjButton:
					found = e.Children
				case *MjTable:
					found = e.Children
				case *MjNavbarLink:
					found = e.Children
				case *MjSocialElement:
					found = e.Children
				case *MjAccordionText:
					found = e.Children
				case *MjSection:
					walk(e.Children)
				case *MjColumn:
					walk(e.Children)
				case *MjNavbar:
					walk(e.Children)
				case *MjSocial:
					walk(e.Children)
				case *MjAccordion:
					walk(e.Children)
				case *MjAccordionElement:
					walk(e.children())
				}
			}
		}
		walk(m.Body.Children)
		return found
	}
	cases := []struct{ name, content, text string }{
		{"empty", "", ""},
		{"blank", "\n   \n", ""},
		{"whitespace stays", "\n  <p>x</p>\n", "\n  <p>x</p>\n"},
		{"misnested", "<b><i>x</b></i>", "<b><i>x</b></i>"},
		{"unbalanced", "<!--[if mso]><table><tr><td><![endif]-->", "<!--[if mso]><table><tr><td><![endif]-->"},
		{"lt in text", "a < b", "a < b"},
		{"mj elements", "<mj-image /><mj-include path=\"x\" />", "<mj-image /><mj-include path=\"x\" />"},
		{"stray void close", "a</br>b</img>", "a</br>b</img>"},
	}
	for tag, w := range wrap {
		for _, c := range cases {
			src := col(w[0] + "<" + tag + ">" + c.content + "</" + tag + ">" + w[1])
			m, warns, err := Parse(src, ParseOptions{Loader: mapLoader{}})
			if err != nil {
				t.Errorf("%s %s: %v", tag, c.name, err)
				continue
			}
			// The only warnings are those of the opaque-content checks (B27):
			// two uncompiled mj-* tags, and a ghost table that is opened and
			// not closed in the element (not checked in mj-raw).
			wantWarns := 0
			switch {
			case c.name == "mj elements":
				wantWarns = 2
			case c.name == "unbalanced" && tag != TagMjRaw:
				wantWarns = 1
			}
			if len(warns) != wantWarns {
				t.Errorf("%s %s: got %d warnings, want %d: %v", tag, c.name, len(warns), wantWarns, warns)
			}
			got := children(m)
			switch {
			case c.text == "" && len(got) != 0:
				t.Errorf("%s %s: got %d children, want none", tag, c.name, len(got))
			case c.text != "" && (len(got) != 1 || got[0].(*Text).Content != c.text):
				t.Errorf("%s %s: got %#v, want one text %q", tag, c.name, got, c.text)
			}
		}
		// The close tag is the literal </name, so </NAME> is text and the
		// input ends inside the element.
		src := col(w[0] + "<" + tag + ">x</" + strings.ToUpper(tag) + ">" + w[1])
		if e := parseErr(t, src, ParseOptions{}); e == nil || e.Kind != ErrUnexpectedEOF {
			t.Errorf("%s uppercase close: got %v, want unexpected-eof", tag, e)
		}
	}
	// The issue repro: a ghost table split across two mj-text.
	html := render(t, col(`<mj-text><!--[if mso]><table><tr><td><![endif]-->a</mj-text>
<mj-text>b<!--[if mso]></td></tr></table><![endif]--></mj-text>`), testRenderOpts)
	i := strings.Index(html, "<!--[if mso]><table><tr><td><![endif]-->a")
	j := strings.Index(html, "b<!--[if mso]></td></tr></table><![endif]-->")
	if i < 0 || j < i {
		t.Errorf("want both halves of the ghost table in order; got positions %d %d", i, j)
	}
	// DisableComments does not remove comments in an ending tag.
	opts := testRenderOpts
	opts.DisableComments = true
	if html := render(t, col("<mj-text><!-- keep --></mj-text>"), opts); !strings.Contains(html, "<!-- keep -->") {
		t.Error("a comment in mj-text must stay with DisableComments")
	}
	// mj-attributes and mj-class still apply to the tag's own attributes.
	html = render(t, `<mjml><mj-head><mj-attributes><mj-class name="c" color="#123456" /></mj-attributes></mj-head>`+
		`<mj-body><mj-section><mj-column><mj-text mj-class="c">x</mj-text></mj-column></mj-section></mj-body></mjml>`, testRenderOpts)
	if !strings.Contains(html, "color:#123456") {
		t.Error("mj-class must apply to mj-text")
	}
	// No close tag: unexpected-eof at the start tag.
	checkErr(t, "unclosed mj-text", parseErr(t, "<mjml><mj-body><mj-text><p>", ParseOptions{}),
		ErrUnexpectedEOF, Origin{}, Span{15, 23})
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
