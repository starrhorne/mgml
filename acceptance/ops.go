package acceptance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/starrhorne/mgml"
	"github.com/starrhorne/mgml/acceptance/internal/corpus"
)

// reporter is the subset of testing.T used by checks. Checks only ever call
// Errorf and return (never Fatalf/FailNow), so a recording reporter works.
type reporter interface {
	Helper()
	Errorf(format string, args ...any)
	Logf(format string, args ...any)
}

// op is one named check of a case.
type op struct {
	name string
	run  func(r reporter)
}

// runOp runs an op, turning a panic into a reported failure.
func runOp(r reporter, o op) {
	defer func() {
		if p := recover(); p != nil {
			r.Errorf("panic: %v", p)
		}
	}()
	o.run(r)
}

// parsed is the cached result of parsing (or FromJSON-ing) a case input.
type parsed struct {
	doc      Document
	warnings []mgml.Warning
	err      error
}

// caseRun holds the lazily computed state shared by the ops of one case.
type caseRun struct {
	c  Compiler
	cs *corpus.Case

	parseOnce sync.Once
	res       parsed

	goldenOnce sync.Once
	golden     *corpus.ParseGolden
	goldenErr  error
}

func (cr *caseRun) parse() parsed {
	cr.parseOnce.Do(func() {
		defer func() {
			if p := recover(); p != nil {
				cr.res = parsed{err: fmt.Errorf("panic while parsing: %v", p)}
			}
		}()
		if cr.cs.JSONInput {
			doc, err := cr.c.FromJSON(cr.cs.Input)
			cr.res = parsed{doc: doc, err: err}
			return
		}
		opts, err := buildParseOptions(cr.c, cr.cs)
		if err != nil {
			cr.res = parsed{err: fmt.Errorf("building loader: %w", err)}
			return
		}
		doc, warns, err := cr.c.Parse(string(cr.cs.Input), opts)
		cr.res = parsed{doc: doc, warnings: warns, err: err}
	})
	return cr.res
}

func (cr *caseRun) parseGolden() (*corpus.ParseGolden, error) {
	cr.goldenOnce.Do(func() { cr.golden, cr.goldenErr = cr.cs.ReadParseGolden() })
	return cr.golden, cr.goldenErr
}

// doc returns the parsed document or reports why there is none.
func (cr *caseRun) doc(r reporter) (Document, bool) {
	r.Helper()
	p := cr.parse()
	if p.err != nil {
		r.Errorf("parse failed: %v", p.err)
		return nil, false
	}
	if p.doc == nil {
		r.Errorf("parse returned a nil Document and no error")
		return nil, false
	}
	return p.doc, true
}

func (cr *caseRun) readGolden(r reporter, name string) ([]byte, bool) {
	r.Helper()
	b, err := cr.cs.ReadGolden(name)
	if err != nil {
		r.Errorf("golden %s: %v (run goldengen)", name, err)
		return nil, false
	}
	return b, true
}

// buildOps returns the checks for one case.
func buildOps(c Compiler, cs *corpus.Case) []op {
	cr := &caseRun{c: c, cs: cs}
	if cs.ExpectError() {
		return []op{{name: "error", run: cr.checkError}}
	}
	ops := []op{{name: "parse", run: func(r reporter) { cr.doc(r) }}}
	if !cs.JSONInput {
		ops = append(ops, op{name: "warnings", run: cr.checkWarnings})
	}
	ops = append(ops,
		op{name: "title", run: func(r reporter) {
			cr.checkMeta(r, "title", Document.Title, func(g *corpus.ParseGolden) *string { return g.Title })
		}},
		op{name: "preview", run: func(r reporter) {
			cr.checkMeta(r, "preview", Document.Preview, func(g *corpus.ParseGolden) *string { return g.Preview })
		}},
	)
	for _, rv := range cs.Renders() {
		ops = append(ops, op{name: "render." + rv.Name, run: func(r reporter) { cr.checkRender(r, rv) }})
	}
	ops = append(ops,
		op{name: "json", run: cr.checkJSON},
		op{name: "print.dense", run: func(r reporter) { cr.checkPrint(r, "print.dense", corpus.GoldenDense, Document.PrintDense) }},
		op{name: "print.pretty", run: func(r reporter) { cr.checkPrint(r, "print.pretty", corpus.GoldenPretty, Document.PrintPretty) }},
	)
	// Round-trip ops are added according to parse.json. If it cannot be read
	// a single failing op reports that.
	g, err := cr.parseGolden()
	if err != nil {
		return append(ops, op{name: "golden", run: func(r reporter) { r.Errorf("golden %s: %v (run goldengen)", corpus.GoldenParse, err) }})
	}
	if g.Roundtrip.JSON {
		ops = append(ops, op{name: "fromjson", run: cr.checkFromJSON})
	}
	if g.Roundtrip.PrintDense {
		ops = append(ops, op{name: "reparse.dense", run: cr.checkReparseDense})
	}
	return ops
}

func (cr *caseRun) checkWarnings(r reporter) {
	if _, ok := cr.doc(r); !ok {
		return
	}
	g, err := cr.parseGolden()
	if err != nil {
		r.Errorf("golden: %v", err)
		return
	}
	want := g.ContractWarnings()
	got := cr.parse().warnings
	if len(got) != len(want) {
		r.Errorf("got %d warnings, want %d\n  got:  %s\n  want: %s", len(got), len(want), fmtWarnings(got), fmtWarnings(want))
		return
	}
	for i := range want {
		if got[i] != want[i] {
			r.Errorf("warning %d: got %s, want %s\n  got:  %s\n  want: %s", i, fmtWarning(got[i]), fmtWarning(want[i]), fmtWarnings(got), fmtWarnings(want))
			return
		}
	}
}

func fmtWarning(w mgml.Warning) string {
	return fmt.Sprintf("{%s %s %s}", w.Kind, w.Origin, w.Span)
}

func fmtWarnings(ws []mgml.Warning) string {
	parts := make([]string, len(ws))
	for i, w := range ws {
		parts[i] = fmtWarning(w)
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func (cr *caseRun) checkMeta(r reporter, what string, get func(Document) (string, bool), field func(*corpus.ParseGolden) *string) {
	doc, ok := cr.doc(r)
	if !ok {
		return
	}
	g, err := cr.parseGolden()
	if err != nil {
		r.Errorf("golden: %v", err)
		return
	}
	checkMetaValue(r, what, doc, get, field(g))
}

func checkMetaValue(r reporter, what string, doc Document, get func(Document) (string, bool), want *string) bool {
	r.Helper()
	got, present := get(doc)
	switch {
	case want == nil && present:
		r.Errorf("%s: got %q, want no %s", what, got, what)
	case want != nil && !present:
		r.Errorf("%s: got none, want %q", what, *want)
	case want != nil && got != *want:
		r.Errorf("%s: got %q, want %q", what, got, *want)
	default:
		return true
	}
	return false
}

// compareRender compares rendered HTML with a golden under the case's mode.
func (cr *caseRun) compareRender(r reporter, opName string, doc Document, rv corpus.RenderVariant) {
	r.Helper()
	if cr.cs.ExpectRenderError() {
		// mrml fails to render this document (golden/render_error.json);
		// the implementation must fail too. The error value is not checked.
		if got, err := doc.Render(rv.Options.ToOptions()); err == nil {
			cr.dump(opName, []byte(got))
			r.Errorf("render %q succeeded, want an error (mrml fails to render this document, see golden/%s)", rv.Name, corpus.GoldenRenderErr)
		}
		return
	}
	want, ok := cr.readGolden(r, corpus.GoldenRender(rv.Name))
	if !ok {
		return
	}
	got, err := doc.Render(rv.Options.ToOptions())
	if err != nil {
		r.Errorf("render %q failed: %v", rv.Name, err)
		return
	}
	if cr.cs.Structural() {
		if err := structuralEqual(string(want), got); err != nil {
			cr.dump(opName, []byte(got))
			r.Errorf("render %q differs structurally from %s: %v", rv.Name, corpus.GoldenRender(rv.Name), err)
		}
		return
	}
	if msg := describeMismatch(want, []byte(got)); msg != "" {
		cr.dump(opName, []byte(got))
		r.Errorf("render %q differs from %s:\n%s", rv.Name, corpus.GoldenRender(rv.Name), msg)
	}
}

func (cr *caseRun) checkRender(r reporter, rv corpus.RenderVariant) {
	doc, ok := cr.doc(r)
	if !ok {
		return
	}
	cr.compareRender(r, "render."+rv.Name, doc, rv)
}

func (cr *caseRun) checkJSON(r reporter) {
	doc, ok := cr.doc(r)
	if !ok {
		return
	}
	cr.compareJSON(r, "json", doc)
}

func (cr *caseRun) compareJSON(r reporter, opName string, doc Document) bool {
	r.Helper()
	want, ok := cr.readGolden(r, corpus.GoldenAST)
	if !ok {
		return false
	}
	got, err := doc.JSON()
	if err != nil {
		r.Errorf("JSON failed: %v", err)
		return false
	}
	if msg := describeMismatch(want, got); msg != "" {
		cr.dump(opName, got)
		r.Errorf("JSON differs from %s:\n%s", corpus.GoldenAST, msg)
		return false
	}
	return true
}

func (cr *caseRun) checkPrint(r reporter, opName, golden string, get func(Document) string) {
	doc, ok := cr.doc(r)
	if !ok {
		return
	}
	cr.comparePrint(r, opName, golden, doc, get)
}

func (cr *caseRun) comparePrint(r reporter, opName, golden string, doc Document, get func(Document) string) {
	r.Helper()
	want, ok := cr.readGolden(r, golden)
	if !ok {
		return
	}
	got := get(doc)
	if msg := describeMismatch(want, []byte(got)); msg != "" {
		cr.dump(opName, []byte(got))
		r.Errorf("output differs from %s:\n%s", golden, msg)
	}
}

// checkFromJSON: FromJSON(golden ast.json) must give back the same JSON,
// render the first variant identically (or fail to render it, for
// render-error cases) and keep title and preview.
func (cr *caseRun) checkFromJSON(r reporter) {
	ast, ok := cr.readGolden(r, corpus.GoldenAST)
	if !ok {
		return
	}
	doc, err := cr.c.FromJSON(ast)
	if err != nil {
		r.Errorf("FromJSON(golden %s) failed: %v", corpus.GoldenAST, err)
		return
	}
	if doc == nil {
		r.Errorf("FromJSON returned a nil Document and no error")
		return
	}
	cr.compareJSON(r, "fromjson", doc)
	cr.compareRender(r, "fromjson", doc, cr.cs.Renders()[0])
	if g, err := cr.parseGolden(); err != nil {
		r.Errorf("golden: %v", err)
	} else {
		checkMetaValue(r, "title", doc, Document.Title, g.Title)
		checkMetaValue(r, "preview", doc, Document.Preview, g.Preview)
	}
}

// checkReparseDense: parsing the golden dense print (with the same loader)
// must print densely to the same bytes and render the first variant
// identically.
func (cr *caseRun) checkReparseDense(r reporter) {
	dense, ok := cr.readGolden(r, corpus.GoldenDense)
	if !ok {
		return
	}
	opts, err := buildParseOptions(cr.c, cr.cs)
	if err != nil {
		r.Errorf("building loader: %v", err)
		return
	}
	doc, _, err := cr.c.Parse(string(dense), opts)
	if err != nil {
		r.Errorf("Parse(golden %s) failed: %v", corpus.GoldenDense, err)
		return
	}
	if doc == nil {
		r.Errorf("Parse returned a nil Document and no error")
		return
	}
	cr.comparePrint(r, "reparse.dense", corpus.GoldenDense, doc, Document.PrintDense)
	cr.compareRender(r, "reparse.dense", doc, cr.cs.Renders()[0])
}

// checkError checks the error contract (README "Errors") against the
// manifest's error object.
func (cr *caseRun) checkError(r reporter) {
	spec := cr.cs.Manifest.Error
	p := cr.parse()
	if cr.cs.JSONInput {
		if p.err == nil {
			r.Errorf("FromJSON succeeded, want an error wrapping mgml.ErrInvalidJSON")
		} else if !errors.Is(p.err, mgml.ErrInvalidJSON) {
			r.Errorf("FromJSON error %q (%T) does not wrap mgml.ErrInvalidJSON", p.err, p.err)
		}
		return
	}
	if p.err == nil {
		r.Errorf("Parse succeeded, want a %s error", spec.Kind)
		return
	}
	var pe *mgml.ParseError
	if !errors.As(p.err, &pe) {
		r.Errorf("error %q (%T) is not a *mgml.ParseError (want kind %s)", p.err, p.err, spec.Kind)
		return
	}
	if string(pe.Kind) != spec.Kind {
		r.Errorf("kind: got %q, want %q (error: %v)", pe.Kind, spec.Kind, pe)
	}
	if want := spec.Origin.ToOrigin(); pe.Origin != want {
		r.Errorf("origin: got %s, want %s (error: %v)", fmtOrigin(pe.Origin), fmtOrigin(want), pe)
	}
	if spec.Span != nil {
		want := mgml.Span{Start: spec.Span[0], End: spec.Span[1]}
		switch {
		case pe.Span == nil:
			r.Errorf("span: got none, want %s (error: %v)", want, pe)
		case *pe.Span != want:
			r.Errorf("span: got %s, want %s (error: %v)", *pe.Span, want, pe)
		}
	}
	if spec.Attribute != nil && pe.Attribute != *spec.Attribute {
		r.Errorf("attribute: got %q, want %q", pe.Attribute, *spec.Attribute)
	}
	if spec.IncludeType != nil && pe.IncludeType != *spec.IncludeType {
		r.Errorf("include type: got %q, want %q", pe.IncludeType, *spec.IncludeType)
	}
	if spec.Path != nil || spec.Reason != nil {
		var le *mgml.LoaderError
		if !errors.As(p.err, &le) {
			r.Errorf("include-load error does not wrap a *mgml.LoaderError (cause: %v)", pe.Err)
			return
		}
		if spec.Path != nil && le.Path != *spec.Path {
			r.Errorf("loader error path: got %q, want %q", le.Path, *spec.Path)
		}
		if spec.Reason != nil && string(le.Reason) != *spec.Reason {
			r.Errorf("loader error reason: got %q, want %q", le.Reason, *spec.Reason)
		}
	}
}

func fmtOrigin(o mgml.Origin) string {
	if !o.Include {
		return "{root}"
	}
	return fmt.Sprintf("{include %q}", o.Path)
}

// dump writes an actual output to $MGML_ACCEPTANCE_DUMP/<case-id>/<op>.actual.
func (cr *caseRun) dump(opName string, data []byte) {
	dir := dumpDir()
	if dir == "" {
		return
	}
	d := filepath.Join(dir, filepath.FromSlash(cr.cs.ID))
	if err := os.MkdirAll(d, 0o755); err == nil {
		_ = os.WriteFile(filepath.Join(d, opName+".actual"), data, 0o644)
	}
}

// buildParseOptions maps the manifest loader spec to ParseOptions.
func buildParseOptions(c Compiler, cs *corpus.Case) (mgml.ParseOptions, error) {
	if cs.Manifest.Loader == nil {
		return mgml.ParseOptions{}, nil
	}
	l, err := buildLoader(c, cs.Manifest.Loader, cs.Dir)
	return mgml.ParseOptions{IncludeLoader: l}, err
}

func buildLoader(c Compiler, s *corpus.LoaderSpec, caseDir string) (mgml.IncludeLoader, error) {
	switch s.Type {
	case "noop":
		return nil, nil
	case "memory", "custom":
		files, err := corpus.ResolveFiles(s, caseDir)
		if err != nil {
			return nil, err
		}
		if s.Type == "custom" {
			return corpus.MapLoader(files), nil
		}
		return c.MemoryLoader(files), nil
	case "local":
		return c.LocalLoader(corpus.LocalRoot(s, caseDir)), nil
	case "multi":
		routes := make([]mgml.LoaderRoute, 0, len(s.Routes))
		for _, rt := range s.Routes {
			sub, err := buildLoader(c, rt.Loader, caseDir)
			if err != nil {
				return nil, err
			}
			routes = append(routes, mgml.LoaderRoute{Prefix: *rt.Prefix, Loader: sub})
		}
		return c.MultiLoader(routes), nil
	}
	return nil, fmt.Errorf("unknown loader type %q", s.Type)
}
