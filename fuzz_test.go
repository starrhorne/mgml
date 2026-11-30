package mgml_test

import (
	"encoding/json"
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
		d, _, err := mgml.Parse(src, mgml.ParseOptions{IncludeLoader: anyLoader{inc}})
		if err != nil {
			return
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
