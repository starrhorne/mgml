package mgml_test

import (
	"os"
	"strings"
	"testing"

	"github.com/starrhorne/mgml"
)

// BenchmarkRender renders an upstream template (about 14 KB of MJML).
func BenchmarkRender(b *testing.B) {
	src, err := os.ReadFile("acceptance/testdata/cases/upstream/template/amario/input.mjml")
	if err != nil {
		b.Skip(err)
	}
	d, _, err := mgml.Parse(string(src), mgml.ParseOptions{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := d.Render(mgml.RenderOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParse parses the same template as BenchmarkRender (about 14 KB of
// MJML). The checks on the opaque content of mj-text and the other ending
// tags (uncompiled-element, broken-html) run in Parse.
func BenchmarkParse(b *testing.B) {
	src, err := os.ReadFile("acceptance/testdata/cases/upstream/template/amario/input.mjml")
	if err != nil {
		b.Skip(err)
	}
	s := string(src)
	b.SetBytes(int64(len(s)))
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := mgml.Parse(s, mgml.ParseOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParseOpaqueHeavy parses a template that is mostly HTML in mj-text
// (60 blocks with tags, attributes, comments and conditional comments), the
// worst case for the checks.
func BenchmarkParseOpaqueHeavy(b *testing.B) {
	block := `<mj-section><mj-column><mj-text><!--[if mso]><table><tr><td><![endif]--><p class="a" style="margin:0 0 10px">` +
		`Hello <b>world</b>, <a href="https://example.com/?a=1&amp;b=2">a link</a> and <br/> more text. 1 &lt; 2 </p>` +
		`<ul><li>one</li><li>two</li><li>three</li></ul><!-- a comment -->` +
		`<table><tr><td align="left">cell</td><td>cell</td></tr></table><!--[if mso]></td></tr></table><![endif]--></mj-text></mj-column></mj-section>`
	s := "<mjml><mj-body>" + strings.Repeat(block, 60) + "</mj-body></mjml>"
	b.SetBytes(int64(len(s)))
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := mgml.Parse(s, mgml.ParseOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}
