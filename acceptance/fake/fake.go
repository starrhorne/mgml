// Package fake provides a golden-backed acceptance.Compiler. It exists to
// prove that the acceptance harness works: it answers every call from the
// goldens of the corpus, addressed purely by the content of the arguments
// (input text plus a digest of the loader), never by case name.
package fake

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/starrhorne/mgml"
	"github.com/starrhorne/mgml/acceptance"
	"github.com/starrhorne/mgml/acceptance/internal/corpus"
)

// Compiler is the golden-backed fake.
type Compiler struct {
	index    map[[32]byte]*entry
	problems []error
	skipped  []error
}

var _ acceptance.Compiler = (*Compiler)(nil)

type entry struct {
	caseID string // first case registering the key (diagnostics only)
	// conflict is set when two cases with this key disagree; every lookup
	// of the key then fails with it, so neither case is silently answered
	// from the other's goldens.
	conflict string

	errSpec  *corpus.ErrorSpec
	jsonErr  bool
	warnings []mgml.Warning
	warnKnow bool // warnings are known (key is a case input)

	title, preview *string
	ast            []byte
	dense, pretty  []byte
	renders        map[string]string // canonical options -> golden html path, or renderFails
}

// renderFails marks a render variant that mrml fails to render
// (expect "render-error"); Render returns an error for it.
const renderFails = ""

// New loads every case under casesDir and indexes its goldens. Cases that
// cannot be loaded or indexed (bad manifest, missing goldens, conflicting
// goldens) are skipped and listed by Problems; the harness then reports them
// in their own subtests, so one broken area does not hide the others. New
// fails only when no case at all can be indexed.
func New(casesDir string) (*Compiler, error) {
	cases, problems := corpus.Load(casesDir)
	c := &Compiler{index: map[[32]byte]*entry{}, problems: problems}
	indexed := 0
	for _, cs := range cases {
		if err := c.addCase(cs); err != nil {
			err = fmt.Errorf("fake: case %s skipped: %w", cs.ID, err)
			c.problems = append(c.problems, err)
			c.skipped = append(c.skipped, err)
			continue
		}
		indexed++
	}
	if indexed == 0 {
		return nil, fmt.Errorf("fake: no usable case under %s (%d problems: %v)", casesDir, len(c.problems), c.problems)
	}
	return c, nil
}

// Problems lists the corpus problems and skipped cases found by New.
func (c *Compiler) Problems() []error { return c.problems }

// Skipped lists only the cases New could not index: missing or unreadable
// goldens, and cases whose input and loader equal another case's while
// their expected results disagree (see register). Load problems of the
// corpus itself are not included; corpus.Load reports those.
func (c *Compiler) Skipped() []error { return c.skipped }

func parseKey(source, loaderDigest string) [32]byte {
	return sha256.Sum256([]byte("mjml\x00" + source + "\x00" + loaderDigest))
}

func jsonKey(data []byte) [32]byte {
	return sha256.Sum256(append([]byte("json\x00"), data...))
}

func (c *Compiler) addCase(cs *corpus.Case) error {
	digest := corpus.DigestNoop
	if !cs.JSONInput {
		d, err := corpus.SpecDigest(cs.Manifest.Loader, cs.Dir)
		if err != nil {
			return err
		}
		digest = d
	}
	inputKey := jsonKey(cs.Input)
	if !cs.JSONInput {
		inputKey = parseKey(string(cs.Input), digest)
	}
	if cs.ExpectError() {
		return c.register(inputKey, &entry{caseID: cs.ID, errSpec: cs.Manifest.Error, jsonErr: cs.JSONInput})
	}

	g, err := cs.ReadParseGolden()
	if err != nil {
		return err
	}
	e := &entry{caseID: cs.ID, title: g.Title, preview: g.Preview, renders: map[string]string{}}
	if e.ast, err = cs.ReadGolden(corpus.GoldenAST); err != nil {
		return err
	}
	if e.dense, err = cs.ReadGolden(corpus.GoldenDense); err != nil {
		return err
	}
	if e.pretty, err = cs.ReadGolden(corpus.GoldenPretty); err != nil {
		return err
	}
	for _, rv := range cs.Renders() {
		if cs.ExpectRenderError() {
			e.renders[canonicalOptions(rv.Options.ToOptions())] = renderFails
			continue
		}
		p := filepath.Join(cs.Dir, corpus.GoldenDir, corpus.GoldenRender(rv.Name))
		if _, err := os.Stat(p); err != nil {
			return err
		}
		e.renders[canonicalOptions(rv.Options.ToOptions())] = p
	}

	withWarnings := *e
	withWarnings.warnings = g.ContractWarnings()
	withWarnings.warnKnow = !cs.JSONInput
	if err := c.register(inputKey, &withWarnings); err != nil {
		return err
	}
	if g.Roundtrip.JSON {
		if err := c.register(jsonKey(e.ast), cloneEntry(e)); err != nil {
			return err
		}
	}
	if g.Roundtrip.PrintDense {
		if err := c.register(parseKey(string(e.dense), digest), cloneEntry(e)); err != nil {
			return err
		}
	}
	return nil
}

func cloneEntry(e *entry) *entry {
	n := *e
	n.renders = make(map[string]string, len(e.renders))
	for k, v := range e.renders {
		n.renders[k] = v
	}
	return &n
}

// register adds e under key, merging with an existing entry. mrml is
// deterministic, so entries under the same key must agree.
func (c *Compiler) register(key [32]byte, e *entry) error {
	old, ok := c.index[key]
	if !ok {
		c.index[key] = e
		return nil
	}
	conflict := func(what string) error {
		err := fmt.Errorf("same input and loader as case %s but different %s", old.caseID, what)
		if old.conflict == "" {
			old.conflict = fmt.Sprintf("fake: cases %s and %s have the same input and loader but disagree on %s", old.caseID, e.caseID, what)
		}
		return err
	}
	if (old.errSpec == nil) != (e.errSpec == nil) {
		return conflict("outcome (ok vs error)")
	}
	if old.errSpec != nil {
		merged, what := mergeErrSpec(old.errSpec, e.errSpec)
		if what != "" {
			return conflict("expected error (" + what + ")")
		}
		old.errSpec = merged
		return nil
	}
	if !eqStrPtr(old.title, e.title) || !eqStrPtr(old.preview, e.preview) {
		return conflict("title/preview")
	}
	if !bytes.Equal(old.ast, e.ast) || !bytes.Equal(old.dense, e.dense) || !bytes.Equal(old.pretty, e.pretty) {
		return conflict("JSON or print output")
	}
	if e.warnKnow && !old.warnKnow {
		old.warnings, old.warnKnow = e.warnings, true
	}
	for opts, p := range e.renders {
		if prev, ok := old.renders[opts]; ok {
			if (prev == renderFails) != (p == renderFails) {
				return conflict("render outcome (render-error vs ok) for the same options")
			}
			if p == renderFails {
				continue
			}
			a, err1 := os.ReadFile(prev)
			b, err2 := os.ReadFile(p)
			if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
				return conflict("rendered HTML for the same options")
			}
			continue
		}
		old.renders[opts] = p
	}
	return nil
}

// mergeErrSpec combines the expected errors of two cases with the same
// input and loader. mrml is deterministic, so they must describe the same
// error: kind, origin, attribute, include type, loader path and reason must
// be equal, and spans must be equal where both cases give one. A span given
// by only one case (the other omits it or uses span_unchecked) is kept, so
// that the case checking it gets it. It returns a non-empty description of
// the first disagreement instead.
func mergeErrSpec(a, b *corpus.ErrorSpec) (*corpus.ErrorSpec, string) {
	switch {
	case a.Kind != b.Kind:
		return nil, fmt.Sprintf("kind %s vs %s", a.Kind, b.Kind)
	case a.Origin == nil || b.Origin == nil:
		if (a.Origin == nil) != (b.Origin == nil) {
			return nil, "origin"
		}
	case a.Origin.ToOrigin() != b.Origin.ToOrigin():
		return nil, "origin"
	}
	if !eqStrPtr(a.Attribute, b.Attribute) {
		return nil, "attribute"
	}
	if !eqStrPtr(a.IncludeType, b.IncludeType) {
		return nil, "include_type"
	}
	if !eqStrPtr(a.Path, b.Path) || !eqStrPtr(a.Reason, b.Reason) {
		return nil, "loader path/reason"
	}
	m := *a
	switch {
	case a.Span != nil && b.Span != nil:
		if *a.Span != *b.Span {
			return nil, fmt.Sprintf("span %v vs %v", *a.Span, *b.Span)
		}
	case b.Span != nil:
		m.Span, m.SpanUnchecked = b.Span, nil
	}
	return &m, ""
}

func eqStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// canonicalOptions is the lookup key of a render variant.
func canonicalOptions(o mgml.RenderOptions) string {
	fonts := "nil"
	if o.Fonts != nil {
		keys := make([]string, 0, len(o.Fonts))
		for k := range o.Fonts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%q=%q", k, o.Fonts[k])
		}
		fonts = "{" + strings.Join(parts, ",") + "}"
	}
	return fmt.Sprintf("dc=%t;sio=%q;fonts=%s", o.DisableComments, o.SocialIconOrigin, fonts)
}

// Parse implements acceptance.Compiler.
func (c *Compiler) Parse(source string, opts mgml.ParseOptions) (acceptance.Document, []mgml.Warning, error) {
	digest, err := loaderDigest(opts.IncludeLoader)
	if err != nil {
		return nil, nil, err
	}
	key := parseKey(source, digest)
	e, ok := c.index[key]
	if !ok {
		return nil, nil, fmt.Errorf("fake: no golden for input (sha256 %x)", key)
	}
	if e.conflict != "" {
		return nil, nil, errors.New(e.conflict)
	}
	if e.errSpec != nil {
		return nil, nil, parseError(e.errSpec)
	}
	return &Document{e: e}, append([]mgml.Warning(nil), e.warnings...), nil
}

// FromJSON implements acceptance.Compiler.
func (c *Compiler) FromJSON(data []byte) (acceptance.Document, error) {
	key := jsonKey(data)
	e, ok := c.index[key]
	if !ok {
		return nil, fmt.Errorf("fake: no golden for JSON input (sha256 %x)", key)
	}
	if e.conflict != "" {
		return nil, errors.New(e.conflict)
	}
	if e.errSpec != nil {
		return nil, fmt.Errorf("fake: golden says invalid: %w", mgml.ErrInvalidJSON)
	}
	return &Document{e: e}, nil
}

func parseError(s *corpus.ErrorSpec) error {
	pe := &mgml.ParseError{Kind: mgml.ErrorKind(s.Kind), Origin: s.Origin.ToOrigin()}
	if s.Span != nil {
		pe.Span = &mgml.Span{Start: s.Span[0], End: s.Span[1]}
	}
	if s.Attribute != nil {
		pe.Attribute = *s.Attribute
	}
	if s.IncludeType != nil {
		pe.IncludeType = *s.IncludeType
	}
	if s.Path != nil && s.Reason != nil {
		pe.Err = &mgml.LoaderError{Path: *s.Path, Reason: mgml.LoaderErrorReason(*s.Reason)}
	}
	return pe
}

// Document is a golden-backed document.
type Document struct{ e *entry }

// Render implements acceptance.Document.
func (d *Document) Render(opts mgml.RenderOptions) (string, error) {
	key := canonicalOptions(opts)
	p, ok := d.e.renders[key]
	if !ok {
		return "", fmt.Errorf("fake: no golden render for options %s", key)
	}
	if p == renderFails {
		return "", fmt.Errorf("fake: golden says rendering fails for options %s", key)
	}
	b, err := os.ReadFile(p)
	return string(b), err
}

// Title implements acceptance.Document.
func (d *Document) Title() (string, bool) { return deref(d.e.title) }

// Preview implements acceptance.Document.
func (d *Document) Preview() (string, bool) { return deref(d.e.preview) }

// JSON implements acceptance.Document.
func (d *Document) JSON() ([]byte, error) { return append([]byte(nil), d.e.ast...), nil }

// PrintDense implements acceptance.Document.
func (d *Document) PrintDense() string { return string(d.e.dense) }

// PrintPretty implements acceptance.Document.
func (d *Document) PrintPretty() string { return string(d.e.pretty) }

func deref(s *string) (string, bool) {
	if s == nil {
		return "", false
	}
	return *s, true
}

// ---------------------------------------------------------------------------
// Loaders. The fake never calls them while parsing (results come from
// goldens); it only digests them. They still behave like real loaders.
// ---------------------------------------------------------------------------

type memLoader struct{ files map[string]string }

func (l *memLoader) Resolve(path string) (string, error) {
	return corpus.MapLoader(l.files).Resolve(path)
}

type localLoader struct{ root string }

func (l *localLoader) Resolve(path string) (string, error) {
	rel := path
	for strings.HasPrefix(rel, "file:///") {
		rel = strings.TrimPrefix(rel, "file:///")
	}
	root, err := filepath.EvalSymlinks(l.root)
	if err != nil {
		return "", &mgml.LoaderError{Path: path, Reason: mgml.LoaderNotFound, Err: err}
	}
	full, err := filepath.EvalSymlinks(filepath.Join(l.root, rel))
	if err != nil {
		return "", &mgml.LoaderError{Path: path, Reason: mgml.LoaderNotFound, Err: err}
	}
	if r, err := filepath.Rel(root, full); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", &mgml.LoaderError{Path: path, Reason: mgml.LoaderNotFound}
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return "", &mgml.LoaderError{Path: path, Reason: mgml.LoaderUnreadable, Err: err}
	}
	return string(b), nil
}

type multiLoader struct{ routes []mgml.LoaderRoute }

func (l *multiLoader) Resolve(path string) (string, error) {
	for _, r := range l.routes {
		if strings.HasPrefix(path, r.Prefix) {
			if r.Loader == nil {
				return "", &mgml.LoaderError{Path: path, Reason: mgml.LoaderNotFound}
			}
			return r.Loader.Resolve(path)
		}
	}
	return "", &mgml.LoaderError{Path: path, Reason: mgml.LoaderNoMatchingLoader}
}

// MemoryLoader implements acceptance.Compiler.
func (c *Compiler) MemoryLoader(files map[string]string) mgml.IncludeLoader {
	m := make(map[string]string, len(files))
	for k, v := range files {
		m[k] = v
	}
	return &memLoader{files: m}
}

// LocalLoader implements acceptance.Compiler.
func (c *Compiler) LocalLoader(root string) mgml.IncludeLoader { return &localLoader{root: root} }

// MultiLoader implements acceptance.Compiler.
func (c *Compiler) MultiLoader(routes []mgml.LoaderRoute) mgml.IncludeLoader {
	return &multiLoader{routes: append([]mgml.LoaderRoute(nil), routes...)}
}

func loaderDigest(l mgml.IncludeLoader) (string, error) {
	switch l := l.(type) {
	case nil:
		return corpus.DigestNoop, nil
	case *memLoader:
		return corpus.DigestMap(l.files), nil
	case corpus.MapLoader:
		return corpus.DigestMap(l), nil
	case *localLoader:
		return corpus.DigestLocal(l.root)
	case *multiLoader:
		routes := make([]corpus.RouteDigest, 0, len(l.routes))
		for _, r := range l.routes {
			d, err := loaderDigest(r.Loader)
			if err != nil {
				return "", err
			}
			routes = append(routes, corpus.RouteDigest{Prefix: r.Prefix, Digest: d})
		}
		return corpus.DigestMulti(routes), nil
	}
	return "", fmt.Errorf("fake: unknown loader type %T", l)
}
