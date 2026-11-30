package mgml_test

import (
	"os"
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
