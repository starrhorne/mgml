package acceptance_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/starrhorne/mgml"
	"github.com/starrhorne/mgml/acceptance"
	"github.com/starrhorne/mgml/acceptance/fake"
	"github.com/starrhorne/mgml/acceptance/internal/corpus"
)

// TestHarnessDetectsWrongCompiler proves the harness can fail: it wraps the
// golden-backed fake in mutating compilers, each wrong in one specific way,
// and checks that every op the mutation targets fails on every case where it
// applies. The untouched fake must pass every op.

// ---- mutating compiler

type mutant struct {
	inner    acceptance.Compiler
	doc      func(acceptance.Document) acceptance.Document
	parse    func(acceptance.Document, []mgml.Warning, error) (acceptance.Document, []mgml.Warning, error)
	fromJSON func(acceptance.Document, error) (acceptance.Document, error)
}

func (m *mutant) Parse(src string, opts mgml.ParseOptions) (acceptance.Document, []mgml.Warning, error) {
	d, w, err := m.inner.Parse(src, opts)
	if d != nil && m.doc != nil {
		d = m.doc(d)
	}
	if m.parse != nil {
		d, w, err = m.parse(d, w, err)
	}
	return d, w, err
}

func (m *mutant) FromJSON(data []byte) (acceptance.Document, error) {
	d, err := m.inner.FromJSON(data)
	if d != nil && m.doc != nil {
		d = m.doc(d)
	}
	if m.fromJSON != nil {
		d, err = m.fromJSON(d, err)
	}
	return d, err
}

func (m *mutant) MemoryLoader(f map[string]string) mgml.IncludeLoader { return m.inner.MemoryLoader(f) }
func (m *mutant) LocalLoader(root string) mgml.IncludeLoader          { return m.inner.LocalLoader(root) }
func (m *mutant) MultiLoader(r []mgml.LoaderRoute) mgml.IncludeLoader { return m.inner.MultiLoader(r) }

type mutDoc struct {
	acceptance.Document
	render    func(string) string
	renderErr func(error) (string, error) // applied when Render fails
	title     func(string, bool) (string, bool)
	preview   func(string, bool) (string, bool)
	json      func([]byte) []byte
	dense     func(string) string
	pretty    func(string) string
}

func (d *mutDoc) Render(o mgml.RenderOptions) (string, error) {
	s, err := d.Document.Render(o)
	if d.render != nil && err == nil {
		s = d.render(s)
	}
	if d.renderErr != nil && err != nil {
		s, err = d.renderErr(err)
	}
	return s, err
}

func (d *mutDoc) Title() (string, bool) {
	s, ok := d.Document.Title()
	if d.title != nil {
		return d.title(s, ok)
	}
	return s, ok
}

func (d *mutDoc) Preview() (string, bool) {
	s, ok := d.Document.Preview()
	if d.preview != nil {
		return d.preview(s, ok)
	}
	return s, ok
}

func (d *mutDoc) JSON() ([]byte, error) {
	b, err := d.Document.JSON()
	if d.json != nil && err == nil {
		b = d.json(b)
	}
	return b, err
}

func (d *mutDoc) PrintDense() string {
	if d.dense != nil {
		return d.dense(d.Document.PrintDense())
	}
	return d.Document.PrintDense()
}

func (d *mutDoc) PrintPretty() string {
	if d.pretty != nil {
		return d.pretty(d.Document.PrintPretty())
	}
	return d.Document.PrintPretty()
}

// ---- mutations

type mutation struct {
	name string
	wrap func(c acceptance.Compiler) acceptance.Compiler
	// targets reports whether op of the case must fail under the mutation.
	targets func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool
}

func docMutation(f func(*mutDoc)) func(acceptance.Compiler) acceptance.Compiler {
	return func(c acceptance.Compiler) acceptance.Compiler {
		return &mutant{inner: c, doc: func(d acceptance.Document) acceptance.Document {
			md := &mutDoc{Document: d}
			f(md)
			return md
		}}
	}
}

func parseErrMutation(f func(pe mgml.ParseError) error) func(acceptance.Compiler) acceptance.Compiler {
	return func(c acceptance.Compiler) acceptance.Compiler {
		return &mutant{inner: c, parse: func(d acceptance.Document, w []mgml.Warning, err error) (acceptance.Document, []mgml.Warning, error) {
			var pe *mgml.ParseError
			if errors.As(err, &pe) {
				return d, w, f(*pe)
			}
			return d, w, err
		}}
	}
}

func isRenderOp(op string) bool {
	return strings.HasPrefix(op, "render.") || op == "fromjson" || op == "reparse.dense"
}

func okCase(cs *corpus.Case) bool { return !cs.ExpectError() }

func opIn(names ...string) func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
	return func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
		if !okCase(cs) {
			return false
		}
		for _, n := range names {
			if op == n {
				return true
			}
		}
		return false
	}
}

func errorOp(pred func(cs *corpus.Case) bool) func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
	return func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
		return cs.ExpectError() && op == "error" && pred(cs)
	}
}

func appendX(s string, ok bool) (string, bool) {
	if !ok {
		return "x", true
	}
	return s + "x", true
}

func mutations() []mutation {
	renderTargets := func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
		return okCase(cs) && !cs.ExpectRenderError() && isRenderOp(op)
	}
	renderErrTargets := func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
		return cs.ExpectRenderError() && isRenderOp(op)
	}
	hasWarnings := func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
		return okCase(cs) && op == "warnings" && g != nil && len(g.Warnings) > 0
	}
	mjmlErr := func(cs *corpus.Case) bool { return !cs.JSONInput }
	return []mutation{
		{"html-append-space", docMutation(func(d *mutDoc) { d.render = func(s string) string { return s + " " } }), renderTargets},
		{"html-flip-byte", docMutation(func(d *mutDoc) {
			d.render = func(s string) string {
				b := []byte(s)
				if len(b) == 0 {
					return "x"
				}
				b[len(b)/2] ^= 0x01
				return string(b)
			}
		}), renderTargets},
		{"render-succeeds-on-render-error", docMutation(func(d *mutDoc) {
			d.renderErr = func(error) (string, error) { return "<!doctype html><html></html>", nil }
		}), renderErrTargets},
		{"html-panic", docMutation(func(d *mutDoc) { d.render = func(string) string { panic("mutant render panic") } }), renderTargets},
		{"warnings-drop-last", func(c acceptance.Compiler) acceptance.Compiler {
			return &mutant{inner: c, parse: func(d acceptance.Document, w []mgml.Warning, err error) (acceptance.Document, []mgml.Warning, error) {
				if len(w) > 0 {
					w = w[:len(w)-1]
				}
				return d, w, err
			}}
		}, hasWarnings},
		{"warnings-shift-span", func(c acceptance.Compiler) acceptance.Compiler {
			return &mutant{inner: c, parse: func(d acceptance.Document, w []mgml.Warning, err error) (acceptance.Document, []mgml.Warning, error) {
				if len(w) > 0 {
					w = append([]mgml.Warning(nil), w...)
					w[0].Span.Start++
					w[0].Span.End++
				}
				return d, w, err
			}}
		}, hasWarnings},
		{"title", docMutation(func(d *mutDoc) { d.title = appendX }), opIn("title", "fromjson")},
		{"preview", docMutation(func(d *mutDoc) { d.preview = appendX }), opIn("preview", "fromjson")},
		{"json-append", docMutation(func(d *mutDoc) { d.json = func(b []byte) []byte { return append(b, ' ') } }), opIn("json", "fromjson")},
		{"print-dense", docMutation(func(d *mutDoc) { d.dense = func(s string) string { return s + " " } }), opIn("print.dense", "reparse.dense")},
		{"print-pretty", docMutation(func(d *mutDoc) { d.pretty = func(s string) string { return s + " " } }), opIn("print.pretty")},
		{"error-nil", func(c acceptance.Compiler) acceptance.Compiler {
			return &mutant{inner: c,
				parse: func(d acceptance.Document, w []mgml.Warning, err error) (acceptance.Document, []mgml.Warning, error) {
					return d, w, nil
				},
				fromJSON: func(d acceptance.Document, err error) (acceptance.Document, error) { return d, nil },
			}
		}, errorOp(func(*corpus.Case) bool { return true })},
		{"error-kind", parseErrMutation(func(pe mgml.ParseError) error { pe.Kind = "bogus-kind"; return &pe }), errorOp(mjmlErr)},
		{"error-origin-flip", parseErrMutation(func(pe mgml.ParseError) error {
			if pe.Origin.Include {
				pe.Origin = mgml.Origin{}
			} else {
				pe.Origin = mgml.Origin{Include: true, Path: "flipped.mjml"}
			}
			return &pe
		}), errorOp(mjmlErr)},
		{"error-span-shift", parseErrMutation(func(pe mgml.ParseError) error {
			if pe.Span != nil {
				pe.Span = &mgml.Span{Start: pe.Span.Start + 1, End: pe.Span.End + 1}
			}
			return &pe
		}), errorOp(func(cs *corpus.Case) bool { return cs.Manifest.Error.Span != nil })},
		{"error-not-parse-error", func(c acceptance.Compiler) acceptance.Compiler {
			return &mutant{inner: c,
				parse: func(d acceptance.Document, w []mgml.Warning, err error) (acceptance.Document, []mgml.Warning, error) {
					if err != nil {
						err = errors.New(err.Error())
					}
					return d, w, err
				},
				fromJSON: func(d acceptance.Document, err error) (acceptance.Document, error) {
					if err != nil {
						err = errors.New(err.Error())
					}
					return d, err
				},
			}
		}, errorOp(func(*corpus.Case) bool { return true })},
		{"loader-reason", parseErrMutation(func(pe mgml.ParseError) error {
			var le *mgml.LoaderError
			if errors.As(pe.Err, &le) {
				n := *le
				if n.Reason == mgml.LoaderNotFound {
					n.Reason = mgml.LoaderUnreadable
				} else {
					n.Reason = mgml.LoaderNotFound
				}
				pe.Err = &n
			}
			return &pe
		}), errorOp(func(cs *corpus.Case) bool { return cs.Manifest.Error.Kind == string(mgml.ErrIncludeLoad) })},
		{"fromjson-error-unwrapped", func(c acceptance.Compiler) acceptance.Compiler {
			return &mutant{inner: c, fromJSON: func(d acceptance.Document, err error) (acceptance.Document, error) {
				if err != nil {
					err = errors.New(err.Error())
				}
				return d, err
			}}
		}, errorOp(func(cs *corpus.Case) bool { return cs.JSONInput })},
		{"parse-fails-on-ok", func(c acceptance.Compiler) acceptance.Compiler {
			return &mutant{inner: c, parse: func(d acceptance.Document, w []mgml.Warning, err error) (acceptance.Document, []mgml.Warning, error) {
				if err == nil {
					return nil, nil, errors.New("mutant: parse refused")
				}
				return d, w, err
			}}
		}, func(cs *corpus.Case, g *corpus.ParseGolden, op string) bool {
			if !okCase(cs) {
				return false
			}
			if cs.JSONInput {
				return op == "reparse.dense"
			}
			return op != "fromjson"
		}},
	}
}

func TestHarnessDetectsWrongCompiler(t *testing.T) {
	// Cases with load problems are reported by TestCorpusIntegrity; they are
	// left out here.
	cases, _ := corpus.Load(acceptance.DefaultCasesDir())
	if len(cases) == 0 {
		t.Fatal("corpus is empty")
	}
	base, err := fake.New(acceptance.DefaultCasesDir())
	if err != nil {
		t.Fatal(err)
	}
	goldens := map[string]*corpus.ParseGolden{}
	for _, cs := range cases {
		if okCase(cs) {
			if g, err := cs.ReadParseGolden(); err == nil {
				goldens[cs.ID] = g
			}
		}
	}

	// The untouched fake must pass everything. Per-case subtests, so that
	// -run 'TestHarnessDetectsWrongCompiler/baseline/<area>/' works.
	t.Run("baseline", func(t *testing.T) {
		for _, cs := range cases {
			t.Run(cs.ID, func(t *testing.T) {
				for _, r := range acceptance.RunCaseOps(base, cs) {
					if r.Failed {
						t.Errorf("untouched fake fails op %s: %s", r.Name, strings.Join(r.Msgs, "; "))
					}
				}
			})
		}
	})

	for _, m := range mutations() {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			c := m.wrap(base)
			failed, targeted := 0, 0
			for _, cs := range cases {
				g := goldens[cs.ID]
				for _, r := range acceptance.RunCaseOps(c, cs) {
					if r.Failed {
						failed++
					}
					if m.targets(cs, g, r.Name) {
						targeted++
						if !r.Failed {
							t.Errorf("mutation %s not detected by %s/%s", m.name, cs.ID, r.Name)
						}
					}
				}
			}
			if targeted == 0 {
				t.Errorf("mutation %s targets no op in the corpus (the corpus must exercise it)", m.name)
			}
			if failed == 0 {
				t.Errorf("mutation %s made no op fail", m.name)
			}
		})
	}
}
