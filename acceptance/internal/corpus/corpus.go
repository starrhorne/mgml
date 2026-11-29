// Package corpus reads the acceptance corpus: case discovery, the case.json
// manifest schema (strict decoding and semantic validation), golden files,
// loader digests and the suite-owned MapLoader.
//
// The manifest schema and its validation are mirrored by tools/goldengen
// (Rust). Any change here must be made there too.
package corpus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/starrhorne/mgml"
)

// Input file names; a case directory contains exactly one of them.
const (
	InputMJML    = "input.mjml"
	InputJSON    = "input.json"
	ManifestFile = "case.json"
	FilesDir     = "files"
	GoldenDir    = "golden"
)

// Golden file names.
const (
	GoldenParse      = "parse.json"
	GoldenAST        = "ast.json"
	GoldenDense      = "print.dense.mjml"
	GoldenPretty     = "print.pretty.mjml"
	GoldenMrmlError  = "mrml_error.json"
	GoldenRenderErr  = "render_error.json"
	goldenRenderPref = "render."
	goldenRenderSuf  = ".html"
)

// GoldenRender is the golden file name of a render variant.
func GoldenRender(name string) string { return goldenRenderPref + name + goldenRenderSuf }

var (
	segmentRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	renderNameRE = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// ValidSegment reports whether s is a valid case path segment.
func ValidSegment(s string) bool { return segmentRE.MatchString(s) }

// ---------------------------------------------------------------------------
// Manifest schema
// ---------------------------------------------------------------------------

// Manifest is the content of case.json. Absent file == zero value.
type Manifest struct {
	Description *string         `json:"description"`
	Loader      *LoaderSpec     `json:"loader"`
	Renders     []RenderVariant `json:"renders"`
	Expect      *string         `json:"expect"`
	Error       *ErrorSpec      `json:"error"`
	Compare     *CompareSpec    `json:"compare"`
}

// LoaderSpec describes an include loader (recursive for multi).
type LoaderSpec struct {
	Type      string            `json:"type"`
	Files     map[string]string `json:"files"`
	FilesFrom map[string]string `json:"files_from"`
	Root      *string           `json:"root"`
	Routes    []RouteSpec       `json:"routes"`
}

// RouteSpec is one route of a multi loader spec.
type RouteSpec struct {
	Prefix *string     `json:"prefix"`
	Loader *LoaderSpec `json:"loader"`
}

// RenderVariant is one named set of render options.
type RenderVariant struct {
	Name    string     `json:"name"`
	Options RenderOpts `json:"options"`
}

// RenderOpts mirrors mgml.RenderOptions in manifest form.
type RenderOpts struct {
	DisableComments  bool              `json:"disable_comments"`
	SocialIconOrigin *string           `json:"social_icon_origin"`
	Fonts            map[string]string `json:"fonts"` // nil: default fonts; non-nil (even empty): replacement
}

// ToOptions converts to the contract type.
func (o RenderOpts) ToOptions() mgml.RenderOptions {
	r := mgml.RenderOptions{DisableComments: o.DisableComments}
	if o.SocialIconOrigin != nil {
		r.SocialIconOrigin = *o.SocialIconOrigin
	}
	if o.Fonts != nil {
		r.Fonts = make(map[string]string, len(o.Fonts))
		for k, v := range o.Fonts {
			r.Fonts[k] = v
		}
	}
	return r
}

// ErrorSpec is the hand-authored expected error of an error case.
type ErrorSpec struct {
	Kind          string      `json:"kind"`
	Origin        *OriginSpec `json:"origin"`
	Span          *[2]int     `json:"span"`
	SpanUnchecked *string     `json:"span_unchecked"`
	Attribute     *string     `json:"attribute"`
	IncludeType   *string     `json:"include_type"`
	Path          *string     `json:"path"`
	Reason        *string     `json:"reason"`
}

// OriginSpec is the JSON form of mgml.Origin.
type OriginSpec struct {
	Include bool    `json:"include"`
	Path    *string `json:"path"`
}

// ToOrigin converts to the contract type.
func (o OriginSpec) ToOrigin() mgml.Origin {
	if !o.Include {
		return mgml.Origin{}
	}
	p := ""
	if o.Path != nil {
		p = *o.Path
	}
	return mgml.Origin{Include: true, Path: p}
}

// CompareSpec selects the comparison mode of render ops.
type CompareSpec struct {
	Mode   string  `json:"mode"`
	Reason *string `json:"reason"`
}

// Contract error kinds, plus the JSON-input pseudo kind.
const KindInvalidJSON = "invalid-json"

var mjmlErrorKinds = []mgml.ErrorKind{
	mgml.ErrUnexpectedElement, mgml.ErrUnexpectedToken, mgml.ErrMissingAttribute,
	mgml.ErrInvalidAttribute, mgml.ErrInvalidFormat, mgml.ErrUnexpectedEOF,
	mgml.ErrSizeLimit, mgml.ErrSyntax, mgml.ErrNoRootElement, mgml.ErrIncludeLoad,
	mgml.ErrUnsupportedInclude, mgml.ErrDepthLimit,
}

// KindHasSpan reports whether mrml reports a position for the kind.
func KindHasSpan(k mgml.ErrorKind) bool {
	switch k {
	case mgml.ErrUnexpectedEOF, mgml.ErrSyntax, mgml.ErrNoRootElement, mgml.ErrDepthLimit, mgml.ErrSizeLimit:
		return false
	}
	return true
}

// DecodeManifest strictly decodes case.json content.
func DecodeManifest(data []byte) (Manifest, error) {
	var m Manifest
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return m, errors.New("manifest must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return m, errors.New("trailing data after the JSON object")
	}
	return m, nil
}

// Validate applies the semantic rules of the manifest. jsonInput is true for
// input.json cases. It returns one message per problem.
func (m *Manifest) Validate(jsonInput bool) []string {
	var errs []string
	add := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }
	expect := "ok"
	if m.Expect != nil {
		expect = *m.Expect
	}
	if expect != "ok" && expect != "error" && expect != "render-error" {
		add("expect: %q (want \"ok\", \"error\" or \"render-error\")", expect)
	}
	if m.Loader != nil {
		if jsonInput {
			add("loader: not allowed for input.json cases")
		}
		validateLoader(m.Loader, "loader", add)
	}
	if m.Description != nil && strings.Contains(*m.Description, "\n") {
		add("description: must be a single line")
	}
	if expect == "error" {
		if m.Renders != nil {
			add("renders: not allowed when expect is \"error\"")
		}
		if m.Compare != nil {
			add("compare: not allowed when expect is \"error\"")
		}
		if m.Error == nil {
			add("error: required when expect is \"error\"")
		} else {
			validateErrorSpec(m.Error, jsonInput, add)
		}
	} else if m.Error != nil {
		add("error: only allowed when expect is \"error\"")
	}
	if expect == "render-error" && m.Compare != nil {
		add("compare: not allowed when expect is \"render-error\"")
	}
	if m.Renders != nil {
		if len(m.Renders) == 0 {
			add("renders: must not be empty (omit it for the default variant)")
		}
		seen := map[string]bool{}
		for i, r := range m.Renders {
			if !renderNameRE.MatchString(r.Name) {
				add("renders[%d].name: %q must match [a-z0-9-]+", i, r.Name)
			}
			if seen[r.Name] {
				add("renders[%d].name: duplicate %q", i, r.Name)
			}
			seen[r.Name] = true
			if r.Options.SocialIconOrigin != nil && *r.Options.SocialIconOrigin == "" {
				add("renders[%d].options.social_icon_origin: must not be empty (omit it for the default)", i)
			}
		}
	}
	if c := m.Compare; c != nil {
		switch c.Mode {
		case "exact":
			if c.Reason != nil {
				add("compare.reason: only allowed with mode \"structural\"")
			}
		case "structural":
			if c.Reason == nil || strings.TrimSpace(*c.Reason) == "" {
				add("compare.reason: required (non-empty) for mode \"structural\"")
			}
		default:
			add("compare.mode: %q (want \"exact\" or \"structural\")", c.Mode)
		}
	}
	return errs
}

// ValidRelPath reports whether p is a relative slash path with only normal
// components (no "", ".", ".."), i.e. it stays inside the case directory.
func ValidRelPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func validateLoader(s *LoaderSpec, at string, add func(string, ...any)) {
	forbid := func(name string, present bool) {
		if present {
			add("%s: field %q is not allowed for loader type %q", at, name, s.Type)
		}
	}
	switch s.Type {
	case "noop":
		forbid("files", s.Files != nil)
		forbid("files_from", s.FilesFrom != nil)
		forbid("root", s.Root != nil)
		forbid("routes", s.Routes != nil)
	case "memory", "custom":
		forbid("root", s.Root != nil)
		forbid("routes", s.Routes != nil)
		for _, k := range sortedKeys(s.Files) {
			if _, ok := s.FilesFrom[k]; ok {
				add("%s: key %q is in both \"files\" and \"files_from\"", at, k)
			}
		}
		for _, k := range sortedKeys(s.FilesFrom) {
			if p := s.FilesFrom[k]; !ValidRelPath(p) {
				add("%s: files_from[%q] = %q must be a relative path inside the case directory", at, k, p)
			}
		}
	case "local":
		forbid("files", s.Files != nil)
		forbid("files_from", s.FilesFrom != nil)
		forbid("routes", s.Routes != nil)
		if s.Root == nil {
			add("%s: loader type \"local\" requires \"root\"", at)
		} else if !ValidRelPath(*s.Root) {
			add("%s: root %q must be a relative path inside the case directory", at, *s.Root)
		}
	case "multi":
		forbid("files", s.Files != nil)
		forbid("files_from", s.FilesFrom != nil)
		forbid("root", s.Root != nil)
		if s.Routes == nil {
			add("%s: loader type \"multi\" requires \"routes\"", at)
		}
		for i, r := range s.Routes {
			if r.Prefix == nil {
				add("%s.routes[%d]: missing field \"prefix\"", at, i)
			}
			if r.Loader == nil {
				add("%s.routes[%d]: missing field \"loader\"", at, i)
			} else {
				validateLoader(r.Loader, fmt.Sprintf("%s.routes[%d].loader", at, i), add)
			}
		}
	default:
		add("%s: unknown loader type %q (want noop|memory|custom|local|multi)", at, s.Type)
	}
}

func validateErrorSpec(e *ErrorSpec, jsonInput bool, add func(string, ...any)) {
	if jsonInput {
		if e.Kind != KindInvalidJSON {
			add("error.kind: %q; input.json error cases must use \"invalid-json\"", e.Kind)
		}
		if e.Origin != nil || e.Span != nil || e.SpanUnchecked != nil || e.Attribute != nil ||
			e.IncludeType != nil || e.Path != nil || e.Reason != nil {
			add("error: input.json error cases allow only {\"kind\":\"invalid-json\"}")
		}
		return
	}
	k := mgml.ErrorKind(e.Kind)
	if !slices.Contains(mjmlErrorKinds, k) {
		add("error.kind: unknown kind %q", e.Kind)
	}
	if e.Origin == nil {
		add("error.origin: required")
	} else {
		o := e.Origin
		if o.Include && (o.Path == nil || *o.Path == "") {
			add("error.origin.path: required when include is true")
		}
		if !o.Include && o.Path != nil {
			add("error.origin.path: only allowed when include is true")
		}
		if k == mgml.ErrNoRootElement && o.Include {
			add("error.origin: no-root-element is always at the root")
		}
	}
	if e.Span != nil && e.SpanUnchecked != nil {
		add("error: give either span or span_unchecked, not both")
	}
	if e.SpanUnchecked != nil && strings.TrimSpace(*e.SpanUnchecked) == "" {
		add("error.span_unchecked: must be a non-empty reason")
	}
	if e.Span != nil {
		if e.Span[0] < 0 || e.Span[1] < 0 {
			add("error.span: negative offset")
		} else if e.Span[0] > e.Span[1] {
			add("error.span: start %d > end %d", e.Span[0], e.Span[1])
		}
	}
	if !KindHasSpan(k) && (e.Span != nil || e.SpanUnchecked != nil) {
		add("error: kind %q has no position; remove span/span_unchecked", e.Kind)
	}
	only := func(name string, present bool, want mgml.ErrorKind) {
		if present && k != want {
			add("error.%s: only allowed for kind %q", name, want)
		}
		if !present && k == want {
			add("error.%s: required for kind %q", name, want)
		}
	}
	only("attribute", e.Attribute != nil, mgml.ErrMissingAttribute)
	only("include_type", e.IncludeType != nil, mgml.ErrUnsupportedInclude)
	only("path", e.Path != nil, mgml.ErrIncludeLoad)
	only("reason", e.Reason != nil, mgml.ErrIncludeLoad)
	if t := e.IncludeType; t != nil && *t != "html" && *t != "css-inline" {
		add("error.include_type: %q (want \"html\" or \"css-inline\")", *t)
	}
	if r := e.Reason; r != nil {
		switch mgml.LoaderErrorReason(*r) {
		case mgml.LoaderNotFound, mgml.LoaderNoMatchingLoader, mgml.LoaderUnreadable:
		default:
			add("error.reason: %q (want not-found|no-matching-loader|unreadable)", *r)
		}
	}
}

// ---------------------------------------------------------------------------
// Cases
// ---------------------------------------------------------------------------

// Case is one loaded corpus case.
type Case struct {
	ID        string // slash path relative to the corpus root
	Area      string // first path segment
	Dir       string // absolute directory
	JSONInput bool   // input.json rather than input.mjml
	Input     []byte
	Manifest  Manifest
}

// ExpectError reports whether the case expects a parse error.
func (c *Case) ExpectError() bool { return c.Manifest.Expect != nil && *c.Manifest.Expect == "error" }

// ExpectRenderError reports whether the case parses but every render variant
// must fail (expect "render-error").
func (c *Case) ExpectRenderError() bool {
	return c.Manifest.Expect != nil && *c.Manifest.Expect == "render-error"
}

// Renders returns the render variants (the default variant when absent).
func (c *Case) Renders() []RenderVariant {
	if c.Manifest.Renders == nil {
		return []RenderVariant{{Name: "default"}}
	}
	return c.Manifest.Renders
}

// Structural reports whether render ops use the structural comparator.
func (c *Case) Structural() bool {
	return c.Manifest.Compare != nil && c.Manifest.Compare.Mode == "structural"
}

// ExpectedGoldenFiles lists the golden file names the manifest implies.
func (c *Case) ExpectedGoldenFiles() []string {
	if c.ExpectError() {
		return []string{GoldenMrmlError}
	}
	files := []string{GoldenParse, GoldenAST, GoldenDense, GoldenPretty}
	if c.ExpectRenderError() {
		files = append(files, GoldenRenderErr)
	} else {
		for _, r := range c.Renders() {
			files = append(files, GoldenRender(r.Name))
		}
	}
	sort.Strings(files)
	return files
}

// ReadGolden reads a golden file of the case.
func (c *Case) ReadGolden(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(c.Dir, GoldenDir, name))
}

// ParseGolden is golden/parse.json.
type ParseGolden struct {
	Title     *string         `json:"title"`
	Preview   *string         `json:"preview"`
	Warnings  []WarningGolden `json:"warnings"`
	Roundtrip struct {
		JSON       bool `json:"json"`
		PrintDense bool `json:"print_dense"`
	} `json:"roundtrip"`
}

// WarningGolden is one warning in parse.json.
type WarningGolden struct {
	Kind   string     `json:"kind"`
	Origin OriginSpec `json:"origin"`
	Span   [2]int     `json:"span"`
}

// ToWarning converts to the contract type.
func (w WarningGolden) ToWarning() mgml.Warning {
	return mgml.Warning{Kind: mgml.WarningKind(w.Kind), Origin: w.Origin.ToOrigin(), Span: mgml.Span{Start: w.Span[0], End: w.Span[1]}}
}

// ContractWarnings returns the golden warnings as contract values (never nil).
func (g *ParseGolden) ContractWarnings() []mgml.Warning {
	out := make([]mgml.Warning, 0, len(g.Warnings))
	for _, w := range g.Warnings {
		out = append(out, w.ToWarning())
	}
	return out
}

// ReadParseGolden reads and strictly decodes golden/parse.json.
func (c *Case) ReadParseGolden() (*ParseGolden, error) {
	data, err := c.ReadGolden(GoldenParse)
	if err != nil {
		return nil, err
	}
	var g ParseGolden
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&g); err != nil {
		return nil, fmt.Errorf("%s/golden/%s: %w", c.ID, GoldenParse, err)
	}
	return &g, nil
}

// LoadError describes a problem found while loading the corpus.
type LoadError struct {
	Path string // case id or slash path relative to the root
	Msg  string
}

func (e *LoadError) Error() string { return e.Path + ": " + e.Msg }

// Load discovers and loads every case under root, in sorted order. Problems
// (bad names, bad manifests, unreadable inputs) are returned separately; the
// affected cases are skipped.
func Load(root string) ([]*Case, []error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, []error{err}
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return nil, []error{&LoadError{Path: root, Msg: "corpus root is not a directory"}}
	}
	var cases []*Case
	var problems []error
	var walk func(rel string)
	walk = func(rel string) {
		dir := filepath.Join(abs, filepath.FromSlash(rel))
		if rel != "" && (isFile(filepath.Join(dir, InputMJML)) || isFile(filepath.Join(dir, InputJSON))) {
			c, err := loadCase(abs, rel)
			if err != nil {
				problems = append(problems, err)
			} else {
				cases = append(cases, c)
			}
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			problems = append(problems, &LoadError{Path: rel, Msg: err.Error()})
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			child := path.Join(rel, e.Name())
			if !ValidSegment(e.Name()) {
				problems = append(problems, &LoadError{Path: child, Msg: fmt.Sprintf("invalid path segment %q (want [a-z0-9][a-z0-9._-]*)", e.Name())})
				continue
			}
			walk(child)
		}
	}
	walk("")
	return cases, problems
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func loadCase(root, id string) (*Case, error) {
	fail := func(format string, args ...any) error {
		return &LoadError{Path: id, Msg: fmt.Sprintf(format, args...)}
	}
	dir := filepath.Join(root, filepath.FromSlash(id))
	c := &Case{ID: id, Area: strings.SplitN(id, "/", 2)[0], Dir: dir}
	hasM, hasJ := isFile(filepath.Join(dir, InputMJML)), isFile(filepath.Join(dir, InputJSON))
	if hasM && hasJ {
		return nil, fail("case has both %s and %s", InputMJML, InputJSON)
	}
	c.JSONInput = hasJ
	name := InputMJML
	if hasJ {
		name = InputJSON
	}
	in, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, fail("%v", err)
	}
	if !utf8.Valid(in) {
		return nil, fail("%s is not valid UTF-8", name)
	}
	c.Input = in
	data, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fail("%v", err)
	default:
		if c.Manifest, err = DecodeManifest(data); err != nil {
			return nil, fail("case.json: %v", err)
		}
	}
	if probs := c.Manifest.Validate(c.JSONInput); len(probs) > 0 {
		return nil, fail("invalid case.json:\n\t%s", strings.Join(probs, "\n\t"))
	}
	if c.Manifest.Loader != nil {
		if err := checkLoaderFiles(c.Manifest.Loader, dir); err != nil {
			return nil, fail("loader: %v", err)
		}
	}
	return c, nil
}

func checkLoaderFiles(s *LoaderSpec, dir string) error {
	switch s.Type {
	case "memory", "custom":
		_, err := ResolveFiles(s, dir)
		return err
	case "multi":
		for _, r := range s.Routes {
			if err := checkLoaderFiles(r.Loader, dir); err != nil {
				return err
			}
		}
	}
	return nil
}

// ResolveFiles returns the key -> content map of a memory/custom loader spec
// (files plus files_from contents, read relative to the case dir).
func ResolveFiles(s *LoaderSpec, caseDir string) (map[string]string, error) {
	m := make(map[string]string, len(s.Files)+len(s.FilesFrom))
	for k, v := range s.Files {
		m[k] = v
	}
	for _, k := range sortedKeys(s.FilesFrom) {
		p := s.FilesFrom[k]
		data, err := os.ReadFile(filepath.Join(caseDir, filepath.FromSlash(p)))
		if err != nil {
			return nil, fmt.Errorf("files_from[%q]: %v", k, err)
		}
		if !utf8.Valid(data) {
			return nil, fmt.Errorf("files_from[%q]: %s is not valid UTF-8", k, p)
		}
		m[k] = string(data)
	}
	return m, nil
}

// LocalRoot returns the absolute root directory of a local loader spec.
func LocalRoot(s *LoaderSpec, caseDir string) string {
	return filepath.Join(caseDir, filepath.FromSlash(*s.Root))
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
