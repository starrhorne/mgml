# mgml port plan

> **Historical.** This is the plan the port was built from. The port is
> complete; see `docs/port/STATUS.md` for the final state. Sections 2-6 still
> describe the design. Sections 7 and 8 (work packages, file ownership, stubs,
> foundation exit criteria) describe the parallel build process and are out of
> date: there are no stubs left, `column_like.go` and `social_network.go` hold
> the shared code, and `docs/port/FOUNDATION.md` was replaced by `STATUS.md`.

Plan for porting mrml (patched, commit `22a0237`) to Go in this repository
(`github.com/starrhorne/mgml`, Go 1.24, standard library only).

The goal is fixed: `go test . -run TestAcceptance` passes all 1,632 corpus cases
byte for byte.

## 0. Sources of truth, in order

1. The corpus goldens in `acceptance/testdata/cases/` and the contract in
   `acceptance/README.md` (deviations D1-D28, bug fixes B1-B17).
2. The patched Rust source in
   `tools/goldengen/vendor/mrml/packages/mrml-core/src` (called `SRC` below) and
   the tokenizer in
   `/root/.cargo/registry/src/index.crates.io-1949cf8c6b5b557f/htmlparser-0.2.1/src`.
   Port from the source, function by function, in the same statement order.
3. The notes in `docs/explore/` (`parser.md`, `render-core.md`, `json-print.md`,
   `components.md`). They are a map of the source. Where a note and the source
   disagree, the source wins. One known disagreement: `parser.md` 5.6 lists
   mj-button under raw children; the source (`mj_button/mod.rs`) and
   `components.md` say mj-button and mj-table have **body** children.
4. This plan, for structure, names, file ownership and interfaces.

`api.go` stays as it is. Nothing under `acceptance/` or `tools/` is edited.

## 1. Package layout

```
mgml/                         package mgml (public API)
  api.go                      contract types (exists, unchanged)
  mgml.go                     Parse, FromJSON, Document and its methods, conversions
  loader.go                   NewMemoryLoader, NewLocalLoader, NewMultiLoader
  acceptance_test.go          package mgml_test: the adapter and TestAcceptance
  internal/htmltok/           tokenizer: a port of htmlparser 0.2.1 (no mgml imports)
  internal/units/             float32 Pixel/Percent/Size/Spacing, Rust float parse and format
  internal/jsonx/             strict ordered JSON tree decoder, serde_json string writer
  internal/mjml/              everything else: AST, parser, includes, render, JSON codec, printer
```

Decisions:

- **One core package, `internal/mjml`.** The AST, the parser, the renderer, the
  JSON codec and the printer of an element sit in one file per element
  (`mj_text.go`, `mj_section.go`, ...). Each behaviour is a method on the element
  type or a function in that file. This gives one owner per element for all four
  aspects, no import cycles and no registration at run time.
- **Internal packages never import the root package** (the root imports them).
  `internal/mjml` therefore has its own `Span`, `Origin`, `Warning` and `Error`
  types with the same fields and the same string kinds as `api.go`; `mgml.go`
  converts them (section 4.7).
- **Dispatch tables are fixed in the foundation** (`tables.go`): tag name to parse
  function, and JSON `type` to decode function, per context. Every function they
  name exists from the foundation on (as a full implementation or a stub), so no
  work package edits a shared table.
- Leaf packages (`htmltok`, `units`, `jsonx`) are pure and have their own unit
  tests.

### 1.1 Public API (`mgml.go`, `loader.go`)

```go
func Parse(src string, opts ParseOptions) (*Document, []Warning, error) // error is *ParseError
func FromJSON(data []byte) (*Document, error)                           // error wraps ErrInvalidJSON

type Document struct{ root *mjml.Mjml }

func (d *Document) Render(opts RenderOptions) (string, error) // error is always nil today
func (d *Document) Title() (string, bool)
func (d *Document) Preview() (string, bool)
func (d *Document) JSON() ([]byte, error)
func (d *Document) PrintDense() string
func (d *Document) PrintPretty() string

func NewMemoryLoader(files map[string]string) IncludeLoader
func NewLocalLoader(root string) IncludeLoader
func NewMultiLoader(routes []LoaderRoute) IncludeLoader
```

### 1.2 Adapter (`acceptance_test.go`, package `mgml_test`)

```go
type adapter struct{}

func (adapter) Parse(src string, o mgml.ParseOptions) (doc acceptance.Document, w []mgml.Warning, err error) {
	defer recoverTo(&err) // a panic becomes an error, so one bug does not kill the run
	d, w, err := mgml.Parse(src, o)
	if err != nil {
		return nil, nil, err
	}
	return safeDoc{d}, w, nil
}
func (adapter) FromJSON(data []byte) (acceptance.Document, error)          // same pattern
func (adapter) MemoryLoader(m map[string]string) mgml.IncludeLoader        { return mgml.NewMemoryLoader(m) }
func (adapter) LocalLoader(root string) mgml.IncludeLoader                 { return mgml.NewLocalLoader(root) }
func (adapter) MultiLoader(r []mgml.LoaderRoute) mgml.IncludeLoader        { return mgml.NewMultiLoader(r) }

func TestAcceptance(t *testing.T) { acceptance.Run(t, adapter{}) }
```

`safeDoc` wraps `*mgml.Document` and recovers panics in `Render` (returned as an
error) and in `JSON`, `PrintDense`, `PrintPretty`, `Title`, `Preview` (returned as
a string starting with `PANIC:`). The library itself does not recover.

Note that `acceptance/acceptance_test.go` already has a `TestAcceptance` that
runs the golden-backed fake. The port is tested with `go test .` (the root
package), not `go test ./acceptance`.

## 2. AST (`internal/mjml/ast.go`, frozen after the foundation)

### 2.1 Decisions

- One Go struct per element. Elements with the generic mrml shape embed
  `Element` (attribute map plus children) or `Leaf` (attribute map only).
- One ordered attribute map type, `AttrMap`, whose values are `Opt[string]`
  (a valueless attribute has `OK == false`).
- **One child interface, `Child`**, for every node that can sit in a children
  list. mrml has about a dozen child enums (`MjBodyChild`, `MjRawChild`,
  `MjHeadChild`, ...). They differ only in which variants are allowed, and that is
  enforced where nodes are created: by the parser's per-context dispatch and by
  the JSON decoder's per-context variant lists (`tables.go`). Go slices are not
  covariant, so one slice type `[]Child` keeps the generic parse, JSON, print and
  render helpers free of type parameters. The allowed set per container is
  documented in 2.3 and is an invariant every producer must keep.
- Elements with a fixed child structure use typed fields (`Mjml.Head`,
  `Mjml.Body`, `MjAccordionElement.Title`, `.Text`).
- Types are exported for readability; behaviour methods are unexported.

### 2.2 Core types

```go
package mjml

// Opt is Rust's Option<T>.
type Opt[T any] struct {
	V  T
	OK bool
}

func Some[T any](v T) Opt[T] { return Opt[T]{V: v, OK: true} }
func None[T any]() Opt[T]    { return Opt[T]{} }
func (o Opt[T]) Or(def T) T  // V if OK, else def

// Attr is one attribute. Value.OK is false for a valueless attribute
// (`<input disabled>`), which is JSON null and prints as a bare name.
type Attr struct {
	Name  string // qualified name: "prefix:local" or "local"
	Value Opt[string]
}

// AttrMap is mrml's AttributeMap (IndexMap<String, Option<String>>):
// insertion-ordered, unique names. The zero value is an empty map.
type AttrMap struct{ items []Attr }

func (m *AttrMap) Len() int
func (m *AttrMap) Items() []Attr                        // insertion order; read-only
func (m *AttrMap) Has(name string) bool                 // present, with or without a value
func (m *AttrMap) Lookup(name string) (Opt[string], bool) // (value, present)
func (m *AttrMap) Get(name string) Opt[string]          // Some only if present WITH a value (raw_attribute)
func (m *AttrMap) Add(name string, v Opt[string]) bool  // parser: first wins; false = duplicate, map unchanged
func (m *AttrMap) Set(name string, v Opt[string])       // JSON: replace the value in place, else append
func (m *AttrMap) Remove(name string) (Opt[string], bool) // shift_remove (mj-class "name")

// Child is any node that can appear in a children list.
type Child interface {
	appendJSON(dst []byte) []byte            // serde_json::to_string form of this node
	print(p *printer)                        // MJML printer (dense or pretty, see p)
	isRaw() bool                             // Renderable::is_raw: true for Comment, Text, MjRaw only
	newRenderer(ctx *renderContext) renderer // Renderable::renderer; called exactly once per render
}

// headOnly is embedded by elements that are never rendered through a renderer
// (mj-attributes, mj-all, mj-class, mj-element, mj-font, mj-breakpoint, mj-style,
// mj-title, mj-preview, mj-include in head). isRaw is false, newRenderer panics.
type headOnly struct{}

// Element is Component<Tag, AttributeMap, Vec<Child>>.
type Element struct {
	Attributes AttrMap
	Children   []Child
}

// Leaf is Component<Tag, AttributeMap, ()>.
type Leaf struct{ Attributes AttrMap }

// ---- root, head ----

type Mjml struct {
	Attributes MjmlAttributes
	Head       *MjHead // nil when absent
	Body       *MjBody // nil when absent
}

type MjmlAttributes struct{ Owa, Lang, Dir Opt[string] } // JSON order owa, lang, dir; print order dir, lang, owa

type MjHead struct{ Children []Child }       // Comment, MjAttributes, MjBreakpoint, MjFont, MjIncludeHead, MjPreview, MjRaw, MjStyle, MjTitle
type MjAttributes struct {                   // children: *MjAll, *MjClass, *MjElement
	headOnly
	Children []Child
}
type MjAll struct {
	headOnly
	Leaf
}
type MjClass struct { // attributes always serialized: {"name": ..., others...}
	headOnly
	Name       string
	Attributes AttrMap // the others; "name" removed
}
type MjElement struct { // any other tag inside mj-attributes; JSON type "mj-element"
	headOnly
	Name       string
	Attributes AttrMap
}
type MjBreakpoint struct {
	headOnly
	Width string
}
type MjFont struct {
	headOnly
	Name, Href string
}
type MjStyle struct {
	headOnly
	Inline  Opt[string]
	Content string
}
type MjTitle struct {
	headOnly
	Content string
}
type MjPreview struct { // children: *Comment, *Text
	headOnly
	Children []Child
	One      bool // OneOrMany::One: JSON-decoded from a bare child; then len(Children) == 1. The parser always gives Many.
}
type MjRaw struct{ Children []Child } // raw children; used in head and body

// ---- body ----

type MjBody struct{ Element }    // body children
type MjSection struct{ Element } // body children
type MjWrapper struct{ Element } // body children
type MjColumn struct{ Element }  // body children
type MjGroup struct{ Element }   // body children
type MjHero struct{ Element }    // body children
type MjButton struct{ Element }  // body children (not raw children)
type MjTable struct{ Element }   // body children
type MjText struct{ Element }    // raw children
type MjImage struct{ Leaf }
type MjDivider struct{ Leaf }
type MjSpacer struct{ Leaf }

type MjAccordion struct{ Element } // children: *Comment, *MjAccordionElement
type MjAccordionElement struct {
	Attributes AttrMap
	Title      *MjAccordionTitle // nil when absent; last one wins
	Text       *MjAccordionText
}
type MjAccordionTitle struct{ Element } // children: *Text only
type MjAccordionText struct{ Element }  // raw children
type MjCarousel struct{ Element }       // children: *Comment, *MjCarouselImage
type MjCarouselImage struct{ Leaf }
type MjNavbar struct{ Element }         // children: *Comment, *MjNavbarLink
type MjNavbarLink struct{ Element }     // raw children
type MjSocial struct{ Element }         // children: *Comment, *MjSocialElement
type MjSocialElement struct{ Element }  // raw children

// ---- includes ----

type IncludeKind uint8

const (
	IncludeMjml      IncludeKind = iota // default; "type" omitted in JSON and print
	IncludeHTML                         // "html"
	IncludeCSS                          // head only: {"css":{"inline":false}}
	IncludeCSSInline                    // head only: {"css":{"inline":true}}; JSON input only
)

type MjIncludeBody struct { // children: body components except mj-include, plus Comment, Node, Text
	Path     string
	Kind     IncludeKind // IncludeMjml or IncludeHTML
	Children []Child
}
type MjIncludeHead struct { // children: Comment, MjAttributes, MjBreakpoint, MjFont, MjPreview, MjRaw, MjStyle, MjTitle, Text
	headOnly
	Path     string
	Kind     IncludeKind
	Children []Child
}

// ---- generic nodes ----

type Node struct { // raw HTML element, Node<T>; Tag keeps its prefix ("o:p")
	Tag        string
	Attributes AttrMap
	Children   []Child // body children or raw children, depending on where it was created
}
type Comment struct{ Content string }            // text between <!-- and -->
type Text struct{ Content string }               // verbatim, never decoded or escaped
type ConditionalComment struct{ Content string } // the marker only, e.g. "<!--[if mso]>"

// IsVoidElement: area base br col embed hr img input link meta param source track wbr.
func IsVoidElement(local string) bool
```

Tag name constants (`TagMjText = "mj-text"`, ...) are also in `ast.go`.

An mj-include directly under `<mjml>` or inside mj-attributes has no AST node:
its content is merged at parse time.

### 2.3 Allowed children per context (invariants)

| context | produced by | allowed |
|---|---|---|
| body children (mj-body, section, wrapper, column, group, hero, button, table, html-kind include, body `Node`) | `parseBodyChildren`, `decodeBodyChildren` | Comment, Text, Node, MjIncludeBody, and the 16 body components |
| raw children (mj-raw, mj-text, mj-navbar-link, mj-social-element, mj-accordion-text, raw `Node`) | `parseRawChildren`, `decodeRawChildren` | Comment, Text, ConditionalComment, Node |
| mj-head | head parser and decoder | see `MjHead` |
| include body / include head | include parsers and decoders | see the structs |

The 16 body components: mj-accordion, mj-button, mj-carousel, mj-column,
mj-divider, mj-group, mj-hero, mj-image, mj-navbar, mj-raw, mj-section,
mj-social, mj-spacer, mj-table, mj-text, mj-wrapper.

## 3. Tokenizer (`internal/htmltok`)

A line-for-line port of htmlparser 0.2.1 (`lib.rs`, `stream.rs`, `xmlchar.rs`),
following `docs/explore/parser.md` section 1. It must give the same token
sequence, the same byte spans and an error in the same situations.

```go
package htmltok

type Span struct{ Start, End int } // byte offsets into the tokenized string

type Kind uint8

const (
	ElementStart     Kind = iota // Span "<name" incl. "<" and prefix; Prefix, Local set
	Attribute                    // Span name..closing quote (name only if valueless); Prefix, Local, Value, HasValue
	ElementEndOpen               // ">"
	ElementEndEmpty              // "/>"
	ElementClose                 // "</name   >"; Prefix, Local set
	Text                         // Span = the text run up to the next "<"
	Comment                      // Span whole comment; Text = between "<!--" and "-->"
	CondCommentStart             // Span = the opening marker only
	CondCommentEnd               // Span = the closing marker only
	Declaration                  // the kinds below are valid tokens that mrml rejects (unexpected-token)
	ProcessingInstruction
	Doctype                      // EmptyDtd or DtdStart
	DtdEnd
	EntityDecl
	Cdata
)

type Token struct {
	Kind     Kind
	Span     Span
	Prefix   Span // empty span when there is no prefix
	Local    Span
	Value    Span // attribute value, between the quotes
	HasValue bool
	Text     Span // Comment: inner text
}

type Error struct{ Code string } // InvalidName, UnknownToken, InvalidAttribute, ...; always kind "syntax"

func New(src string) *Tokenizer                    // skips a leading BOM; offsets stay absolute (+3)
func NewFragment(src string, start int) *Tokenizer // B4 restart: state Elements, depth 0, fragment mode, no BOM logic
func (t *Tokenizer) Next() (tok Token, ok bool, err error) // ok false and err nil at the end of input
```

Rules that must be exact (all detailed in `parser.md` 1.2-1.9):

- The eight states and their transitions, including the purely numeric depth
  counter (a close tag decrements before it is parsed; names are never compared,
  D28; `<br>` counts as an open element).
- Lazy iteration: at end of input `Next` returns `ok == false` in any state;
  after an error the stream jumps to the end.
- `parse_attribute` order of checks (`/`, `>`, then the required space, then the
  qname, `=`, quote, value). `<mjml ` + EOF is a syntax error; `<mjml` + EOF and
  `<mjml a` + EOF are end of input.
- Names: `consume_qname` with the XML name-start and name-char tables, one colon
  at most.
- `is_xml_char` on text, attribute values, comments, CDATA and PI content.
- Comments: no `--` inside, no trailing `-`, must be closed.
- Conditional comments are recognised before comments: `<!--[if`, `<![if`,
  `<![endif`, `<!--<![endif`; four possible endings (`>-->`, `><!-->`, `-->`,
  `>`). Where Rust panics (malformed or unterminated marker) return an `Error`.
- Text: the `]]>` rule is applied only before the first `>`, by byte compare
  (Rust would panic on a char boundary there; we do not).
- Declaration, PI, DOCTYPE and CDATA are tokenized with their grammar so that
  well-formed ones give a token with the right span and malformed ones an error.
- BOM: skipped only at the very start of the tokenized string; spans are not
  rebased (`syntax/bom-before-root`).
- Decode with `utf8.DecodeRuneInString`; an invalid byte is a syntax error.

The B4 void tracker is not part of `htmltok`; it lives in the cursor (4.1) and
uses `NewFragment`.

Unit tests in `htmltok` cover the corner cases of `parser.md` 1.3-1.6 and 12.

## 4. Parser

### 4.1 Diagnostics and cursor (`diag.go`, `parse_cursor.go`)

```go
type Span struct{ Start, End int }
type Origin struct {
	Include bool
	Path    string
}
type Warning struct {
	Kind   string // same strings as mgml.WarningKind
	Origin Origin
	Span   Span
}
type Error struct { // implements error
	Kind        string // same strings as mgml.ErrorKind
	Origin      Origin
	Span        *Span
	Attribute   string
	IncludeType string
	Err         error // include-load: the loader's error, untouched
}

type Loader interface{ Resolve(path string) (string, error) } // mgml.IncludeLoader satisfies it

type token struct { // the cursor's token (MrmlToken)
	kind        htmltok.Kind // only the nine kinds mrml accepts
	span        Span         // raw span in the tokenized string
	prefix      string
	local       string
	localSpan   Span
	value       Opt[string] // attribute value
	valueSpan   Span
	text        string // Text content; Comment inner text; conditional marker
}
func (t token) qualifiedName() string // "prefix:local" or "local"

type cursor struct {
	src          string
	tz           *htmltok.Tokenizer
	tracker      voidTracker // depth, openVoids, lastStartVoid, fragment, afterRoot (B4)
	buf          []token     // LIFO pushback
	origin       Origin
	offset       int         // wrapper length of this include (0 for the root)
	elementDepth int         // shared along the include chain; limit 64
	includeDepth int         // limit 8
	st           *parseState // loader and the warnings list, shared by all cursors of one Parse
}

func (c *cursor) next() (token, bool, error) // next_token: false at end of input
func (c *cursor) rewind(t token)
func (c *cursor) assertNext() (token, error)             // end of input -> unexpected-eof
func (c *cursor) nextAttribute() (token, bool, error)
func (c *cursor) assertElementStart() (token, error)
func (c *cursor) assertElementEnd() (empty bool, err error)
func (c *cursor) assertElementClose() error              // skips blank text; any close name
func (c *cursor) nextText() (token, bool, error)
func (c *cursor) warn(kind string, span Span)            // span is shifted here
func (c *cursor) errAt(kind string, span Span) *Error    // span is shifted here
func (c *cursor) errNoSpan(kind string) *Error
func (c *cursor) enterNested() error                     // depth-limit when > 64
func (c *cursor) leaveNested()
func (c *cursor) newChild(path, wrapped string, offset int) (*cursor, error) // depth-limit when include depth > 8
```

Decisions:

- `readNextToken` = tokenizer, then the B4 tracker (`parser.md` 1.7; it may swap
  the tokenizer for `htmltok.NewFragment(src, span.End)` and may skip or reject
  tokens after the root), then conversion (Declaration, PI, DOCTYPE, CDATA and
  entity tokens become `unexpected-token` with the token span), then the blank
  text filter (text that starts with `\n` or `\r` and is all Unicode whitespace
  is dropped; `strings.TrimFunc(s, unicode.IsSpace)`).
- A tokenizer error becomes `Error{Kind: "syntax", Origin: c.origin}`.
- **Span shifting (B2, D15):** every span is shifted at creation, in `warn` and
  `errAt`: `start = max(0, start-c.offset)`, the same for `end`. Spans are then
  offsets into the file named by the origin at every include depth, and no
  adjustment is needed when an error propagates. This is equivalent to the
  patched `finish_sub` logic (`parser.md` 7.2).
- Warnings go to one shared list in emission order, which equals mrml's order
  (parent so far, child, parent later). They are returned only on success.
- The tracker and the tokenizer are per cursor; `elementDepth` is inherited by
  `newChild`.

### 4.2 Generic helpers (`parse_helpers.go`)

```go
func parseAttrsMap(c *cursor) (AttrMap, error) // first wins; duplicate-attribute warning at the later attribute's span
func parseAttrsEmpty(c *cursor) error          // every attribute: unexpected-attribute warning (B12)
func isDuplicateAttr(c *cursor, seen *bool, span Span) bool // hand-written attribute parsers (B16)

// Generic Component parse with children: enterNested, attrs, element end,
// children unless "/>", assertElementClose, leaveNested.
func parseWithChildren(c *cursor, attrs func() error, children func() error) error
// Generic Component parse with () children: attrs, element end, assertElementClose unless "/>". No depth.
func parseLeaf(c *cursor, attrs func() error) error
func parseStringChildren(c *cursor) (string, error) // mj-title, mj-style: one optional Text token

func parseElement(c *cursor, e *Element, children func(*cursor) ([]Child, error)) error // AttrMap + children
func parseLeafElement(c *cursor, l *Leaf) error
```

### 4.3 Children parsers and element parsers

Every element has a parse function in its own file with this signature, where
`tag` is the `ElementStart` token (its `span` includes `<`, its `localSpan` is
the name only):

```go
func parseMjText(c *cursor, tag token) (*MjText, error)
```

Shared children parsers (`parse_body.go`, `parse_raw.go`):

```go
func parseBodyChildren(c *cursor) ([]Child, error) // parser.md 5.5: comments, text, components, raw nodes, stray void closes; B11 prefixes
func parseBodyNode(c *cursor, tag token, name string) (*Node, error)
func parseRawChildren(c *cursor) ([]Child, error)  // parser.md 5.6: also conditional comments
func parseRawNode(c *cursor, tag token) (*Node, error)
```

Dispatch tables (`tables.go`):

```go
type parseFn func(c *cursor, tag token) (Child, error)

var bodyParsers        map[string]parseFn // the 16 body components + mj-include (parseIncludeBody)
var includeBodyParsers map[string]parseFn // the 16 body components only
var headParsers        map[string]parseFn // mj-attributes mj-breakpoint mj-font mj-include mj-preview mj-raw mj-style mj-title
var includeHeadParsers map[string]parseFn // headParsers without mj-include
```

Per-element rules are in `parser.md` sections 5-10. Points to keep exact:

- Which span each diagnostic uses (`parser.md` section 11): tag name span
  (`localSpan`) for mj-head children, mj-include children, `missing-attribute`
  and loader errors in body, head and mj-attributes; `ElementStart` span (with
  `<`) for accordion, carousel, navbar and social children, for the warning under
  `<mjml>` and for the loader error of an include under `<mjml>`; the value span
  for an invalid include `type`.
- `enterNested` placement: generic elements with children count before their
  attributes are read (even `<mj-text/>`); raw nodes count only when they have
  children; leaves, mj-class, mj-element and mj-include never count.
- Blank text is an error in contexts without a text arm (mj-head, mj-attributes,
  accordion, carousel, navbar, social) when it starts with a space or tab.
- Unknown attributes warn only on `mjml`, mj-head, mj-title, mj-preview, mj-raw,
  mj-attributes, mj-font, mj-breakpoint, mj-style, mj-include. Valueless known
  attributes: D27 for mj-font and mj-breakpoint.

### 4.4 Root (`parse_root.go`, `mjml_parse.go`)

```go
func Parse(src string, loader Loader) (*Mjml, []Warning, error) // loader is never nil (the root passes a noop)
```

- Root loop (`parser.md` 6.1): comments are dropped; an `ElementStart` whose local
  name is `mjml` is parsed; anything else is `unexpected-token`; the loop runs
  until the stream ends, so trailing garbage is seen; no `mjml` gives
  `no-root-element` with the root origin.
- `<mjml>` attributes: owa, lang, dir by local name; duplicates and unknown ones
  warn. Children (`parser.md` 6.2): mj-head and mj-body (last wins), mj-include
  (4.5), a prefixed or unknown element gives an `unexpected-element` warning and
  is parsed as a body child and dropped, blank text and comments are ignored,
  only a close tag named `mjml` ends the element.

### 4.5 Includes (`include_parse.go`, `mj_include_body.go`, `mj_include_head.go`)

Shared machinery in `include_parse.go`:

```go
// loadInclude resolves path with the loader, wraps the content and returns a
// child cursor positioned after the wrapper's start tag.
//   wrapper "mrml-fragment" (offset 15) or "mjml" (offset 6)
//   loader failure -> include-load at span (Err = the loader's error)
//   include depth > 8 -> depth-limit, origin = the include being opened
func (c *cursor) loadInclude(path string, span Span, wrapper string) (*cursor, error)
// finishInclude consumes the wrapper's close tag (any close tag).
func (sub *cursor) finishInclude() error

func parseIncludePath(c *cursor, tag token) (string, error)               // mjml-level and mj-attributes-level: "path" only
func parseMjmlInclude(c *cursor, tag token) (head *MjHead, body *MjBody, err error) // called from mjml_parse.go
func parseAttributesInclude(c *cursor, tag token) ([]Child, error)        // called from mj_attributes.go; result is spliced
func parseIncludeBody(c *cursor, tag token) (Child, error)                // in mj_include_body.go
func parseIncludeHead(c *cursor, tag token) (Child, error)                // in mj_include_head.go
```

The order of steps is fixed (`parser.md` 7 and 8): attributes, then inline
children and the close tag, then `Resolve`, then wrapping, then `newChild`, then
the context's children parser on the child cursor, then the close.

- An include with non-empty inline children is never loaded (D9). A newline-only
  body is filtered and loads; a single space is a text child.
- Body include, mjml kind: the loaded file accepts only the 16 body components,
  comments and text at its top level (D11). html kind: parsed with
  `parseBodyChildren` and wrapped in one default `MjWrapper` (D10).
- Head include: css kind turns the raw file content into one `*MjStyle` with no
  tokenizing and no depth use; html kind is `unsupported-include` after loading
  (D4); mjml kind uses the head-include children parser.
- mj-attributes include: an empty open/close form loads (B17); children are
  spliced into the parent's list.
- `<mjml>` level: no inline children allowed; always loads; wrapper `<mjml>`; an
  included head or body replaces the current one.
- The path goes to the loader as written (D8). The origin of everything raised
  inside the file is `Origin{Include: true, Path: path}`.
- The loaded text is tokenized lazily, so anything after the first top-level
  close tag in the file is never looked at.

### 4.6 Loaders (`loader.go`, root package)

All three return `*LoaderError` with `Path` set to the path as passed in.

- **Memory:** exact key lookup; a miss is `LoaderNotFound`.
- **Multi:** the first route with `strings.HasPrefix(path, Prefix)` is final; a
  nil route loader is `LoaderNotFound`; no route is `LoaderNoMatchingLoader`.
- **Local** (`parser.md` section 9): resolve the root (`filepath.Abs` then
  `EvalSymlinks`; a missing root is not-found, other failures unreadable); strip
  the prefix `file:///` repeatedly; if the rest is absolute it replaces the root,
  otherwise join; `EvalSymlinks` (not-exist is not-found, other errors such as
  ENOTDIR are unreadable); the result must be the root or below it,
  component-wise, else not-found; read the file (any error, a directory, or
  invalid UTF-8 is unreadable).

### 4.7 Root conversions (`mgml.go`)

- `opts.IncludeLoader == nil`: pass a noop loader that returns
  `&LoaderError{Path: path, Reason: LoaderNotFound}`.
- `*mjml.Error` to `*mgml.ParseError`: copy kind, origin (`mgml.Origin(o)`),
  span, attribute and include type. For `include-load`, `Err` is the loader's
  error if `errors.As` finds a `*LoaderError` in it; otherwise it is wrapped in
  `&LoaderError{Path: path, Reason: LoaderUnreadable, Err: err}`.
- Warnings are converted field by field.
- `FromJSON` errors: `fmt.Errorf("%w: %v", ErrInvalidJSON, err)`.
- `RenderOptions` to `mjml.RenderOptions`: `Fonts == nil` becomes
  `DefaultFonts()`; `SocialIconOrigin == ""` becomes `DefaultSocialIconOrigin`.

## 5. Render framework

All of it follows `docs/explore/render-core.md` and `SRC/prelude/render/`.

### 5.1 Context, cursor, buffer (`render_core.go`, `render_buffer.go`)

```go
type RenderOptions struct {
	DisableComments  bool
	SocialIconOrigin string            // never empty
	Fonts            map[string]string // never nil; lookup only
}

type renderContext struct {
	opts   RenderOptions
	header *header // immutable, built from mj-head
	nextID uint16  // generator
}
func (c *renderContext) newID() string // "00000000", "00000001", ...; taken in newRenderer, not in render

type renderCursor struct {
	buf    *buffer
	header *variableHeader // filled while the body renders
}

type buffer struct{ sb strings.Builder }
func (b *buffer) pushStr(s string)
func (b *buffer) pushAttr(name, value string)         // ` name="value"`, `"` -> `&quot;` only (B3)
func (b *buffer) pushOptAttr(name string, v Opt[string]) // None -> ` name`
func (b *buffer) openTag(name string)                 // "<name"
func (b *buffer) closeTag()                           // ">"
func (b *buffer) closedTag()                          // " />"
func (b *buffer) endTag(name string)                  // "</name>"
func (b *buffer) startConditional()                   // <!--[if mso | IE]>
func (b *buffer) startMsoConditional()                // <!--[if mso]>
func (b *buffer) endConditional()                     // <![endif]-->
func (b *buffer) startNegationConditional()           // <!--[if !mso | IE]><!-->
func (b *buffer) startMsoNegationConditional()        // <!--[if !mso]><!-->
func (b *buffer) endNegationConditional()             // <!--<![endif]-->
func writeAttrValue(sb *strings.Builder, v string)    // quoted, `"` -> `&quot;`
```

There is no indentation or newline logic. Newlines come only from literals
copied from the source (`STYLE_BASE`, the accordion, navbar and carousel CSS).

### 5.2 Tag builder (`render_tag.go`)

```go
type Tag struct {
	name    string
	attrs   []kv     // insertion order; adding an existing key replaces its value in place
	classes []string // ordered set; a duplicate is dropped
	styles  []kv     // no dedup
}

func newTag(name string) *Tag
func tagTable() *Tag             // <table>
func tagTableBorderless() *Tag   // border="0" cellpadding="0" cellspacing="0"
func tagTablePresentation() *Tag // borderless + role="presentation"
func tagTbody() *Tag
func tagTr() *Tag
func tagTd() *Tag
func tagDiv() *Tag

func (t *Tag) addAttr(k, v string) *Tag
func (t *Tag) maybeAttr(k string, v Opt[string]) *Tag // only None is skipped; Some("") gives k=""
func (t *Tag) addClass(c string) *Tag                 // one entry, not split on spaces
func (t *Tag) maybeClass(c Opt[string]) *Tag
func (t *Tag) addSuffixedClass(v, suffix string) *Tag // "{v}-{suffix}"
func (t *Tag) maybeSuffixedClass(v Opt[string], suffix string) *Tag
func (t *Tag) addStyle(k, v string) *Tag              // "k:v;"
func (t *Tag) maybeStyle(k string, v Opt[string]) *Tag
func (t *Tag) clone() *Tag

func (t *Tag) open(b *buffer)               // <name attrs class style>
func (t *Tag) close(b *buffer)              // </name>
func (t *Tag) closed(b *buffer)             // <name attrs class style />
func (t *Tag) text(b *buffer, s string)     // open + s + close
func (t *Tag) with(b *buffer, body func())  // open + body + close
```

Output order is fixed: attributes in insertion order, then `class` if any class
was added, then `style` if any style was added. An attribute literally named
`class` or `style` added with `addAttr` stays in the attribute section (mj-body
and mj-hero do this). The Rust builder is passed by value; `*Tag` is mutable, so
call `clone()` wherever the Rust code reuses a tag after adding to a copy.

### 5.3 Renderer interface (`render_core.go`)

```go
type renderer interface {
	context() *renderContext

	// attribute sources, in lookup order (see attr)
	rawAttribute(key string) Opt[string]      // own attribute with a value
	rawExtraAttribute(key string) Opt[string] // pushed by the parent
	tag() string                              // "" = no per-tag lookup (mj-body, mj-include)
	defaultAttribute(key string) Opt[string]

	// context pushed by the parent before render
	setContainerWidth(w Opt[units.Pixel])
	setIndex(i int)
	setSiblings(n int)
	setRawSiblings(n int)
	addExtraAttribute(key, value string)

	// hooks called by a parent on its child
	setStyle(name string, t *Tag)   // "td-outlook": column and group add vertical-align and width
	getWidth() Opt[units.Size]      // default attrSize(r, "width"); column and group override

	render(c *renderCursor)
}

// base gives every default. Each component renderer embeds it and calls init.
type base struct {
	self           renderer // the embedding renderer, for virtual calls
	ctx            *renderContext
	containerWidth Opt[units.Pixel]
	siblings       int // starts at 1
	rawSiblings    int
	index          int
}

func (b *base) init(self renderer, ctx *renderContext)
// base implements: context; tag "" ; rawAttribute, rawExtraAttribute and
// defaultAttribute returning None; the four setters (they store the value);
// addExtraAttribute as a no-op; setStyle as a no-op; getWidth via attrSize.
// Shorthands that go through b.self: b.attr(key), b.attrPixel(key), ...

// extras is embedded by the seven renderers that keep parent extras:
// MjColumn, MjAccordionElement, MjAccordionTitle, MjAccordionText,
// MjCarouselImage, MjNavbarLink, MjSocialElement.
type extras struct{ m map[string]string }
func (e *extras) addExtraAttribute(key, value string) // later add replaces
func (e *extras) rawExtraAttribute(key string) Opt[string]
```

A component renderer looks like this (the pattern every package follows):

```go
type mjTextRenderer struct {
	base
	e *MjText
}

func (e *MjText) isRaw() bool { return false }
func (e *MjText) newRenderer(ctx *renderContext) renderer {
	r := &mjTextRenderer{e: e}
	r.init(r, ctx)
	return r
}
func (r *mjTextRenderer) tag() string                         { return TagMjText }
func (r *mjTextRenderer) rawAttribute(k string) Opt[string]    { return r.e.Attributes.Get(k) }
func (r *mjTextRenderer) defaultAttribute(k string) Opt[string] { ... switch k ... }
func (r *mjTextRenderer) render(c *renderCursor)               { ... }
```

Storing the four context values in `base` for every renderer is harmless: a
component that ignores one in Rust simply never reads it. The exceptions are
explicit: `MjIncludeBody` ignores the parent's index and sibling counts and
recomputes them from its own children; extras are opt-in through `extras`.

Render has no error path. `render` returns nothing.

### 5.4 Attribute resolution (`render_attr.go`)

```go
func attr(r renderer, key string) Opt[string]
```

First hit wins (D20): `rawAttribute`; `rawExtraAttribute`; mj-class (the own
`mj-class` attribute split on single spaces, each piece trimmed, the first class
that defines the key); per-tag defaults when `tag() != ""`; mj-all;
`defaultAttribute`.

```go
func attrExists(r renderer, key string) bool
func attrEquals(r renderer, key, value string) bool
func attrPixel(r renderer, key string) Opt[units.Pixel]   // a parse failure gives None, no fall-through
func attrSize(r renderer, key string) Opt[units.Size]
func attrSpacing(r renderer, key string) Opt[units.Spacing]
func borderLeft(r renderer) Opt[units.Pixel]      // border-left, else border (PixelFromBorder)
func borderRight(r renderer) Opt[units.Pixel]
func borderHorizontal(r renderer) units.Pixel
func innerBorderLeft(r renderer) Opt[units.Pixel] // inner-border-left, else inner-border (B9)
func innerBorderRight(r renderer) Opt[units.Pixel]
func paddingTop(r renderer) Opt[units.Pixel]      // padding-top as px, else the padding shorthand
func paddingBottom(r renderer) Opt[units.Pixel]
func paddingLeft(r renderer) Opt[units.Pixel]
func paddingRight(r renderer) Opt[units.Pixel]
func paddingHorizontal(r renderer) units.Pixel
func paddingVertical(r renderer) units.Pixel
```

### 5.5 Header and VariableHeader (`render_header.go`)

```go
type header struct { // immutable; built once per render from mj-head and the <mjml> attributes
	all        omap[string]              // mj-all
	class      omap[*omap[string]]       // mj-class name -> attributes
	element    omap[*omap[string]]       // tag -> attributes
	breakpoint units.Pixel               // last mj-breakpoint that parses as px, else 480px
	fonts      omap[string]              // mj-font name -> href, last wins
	preview    Opt[string]
	title      Opt[string]
	lang, dir  string                    // defaults "und", "auto"
}
func newHeader(head *MjHead, lang, dir string) *header
func (h *header) attributeAll(key string) Opt[string]
func (h *header) attributeClass(name, key string) Opt[string]
func (h *header) attributeElement(tag, key string) Opt[string]

type variableHeader struct {
	usedFonts    oset                  // first-use order
	mediaQueries omap[units.Size]      // class -> size; a repeat replaces the size, keeps the position
	styles       oset                  // exact-string dedup
}
func (v *variableHeader) addFontFamilies(value string)
func (v *variableHeader) maybeAddFontFamilies(value Opt[string])
func (v *variableHeader) addMediaQuery(class string, size units.Size)
func (v *variableHeader) addStyle(css string)
func (v *variableHeader) maybeAddStyle(css Opt[string])
```

`omap[V]` and `oset` (`omap.go`) are insertion-ordered; inserting an existing key
replaces the value and keeps the first position.

- Header builders (`render-core.md` 1.7): head children in order; each child
  contributes its mj-attributes, then, for an mjml-kind include, the include's
  mj-attributes. Valueless attributes are skipped. Fonts come from mj-font
  children and from the mj-font children of includes of any kind.
- Title, preview and breakpoint are the last ones, looking through mjml-kind
  includes. The title is raw; the preview is the concatenation of its text
  children.
- Font families: replace `&quot;` by `"` first (B3), split on commas outside
  quotes, trim, strip one layer of matching quotes, drop empty tokens, insert
  each (case-sensitive). A component registers its fonts when its `render` runs,
  before its children render.

### 5.6 Document skeleton and head (`mjml_render.go`, `mj_head.go`)

`(*Mjml).Render(opts RenderOptions) string`:

1. Build the header and the context.
2. Render the body into the buffer first (this fills the variable header). No
   body gives the literal `<body></body>`.
3. Write `<!doctype html>`, the `<html ...>` tag (lang, dir and the three xmlns
   attributes, each value through `writeAttrValue`), the head, the body string,
   `</html>`. No newline anywhere outside literals.

Head (`render-core.md` 5.2): `<head>`, `<title>`, the two meta blocks, the
viewport meta, `STYLE_BASE` (copied verbatim from `SRC/mj_head/render.rs`),
fonts, media queries, styles, mj-raw, `</head>`.

- **Fonts:** for each used family in first-use order, look in the mj-font map,
  then in `opts.Fonts`; unknown names are skipped. Output
  `<!--[if !mso]><!-->` + all `<link href=... rel="stylesheet" type="text/css">`
  + one `<style type="text/css">` with all `@import url(href);` + 
  `<!--<![endif]-->`. The link href is escaped (B3); the import is verbatim.
- **Media queries:** only if any was registered; sorted by class name
  (byte-wise); two `<style>` blocks with the exact spacing of
  `render-core.md` 5.2. The size is printed with `Size.String()`.
- **Styles:** one `<style type="text/css">` with all component styles
  concatenated; then each mj-style (and css-kind include text) as its own
  `<style>`, trimmed with Unicode whitespace.
- **mj-raw** in the head, including those inside head includes. Head comments
  are never rendered.

`Title()` and `Preview()` on `*Mjml` use the same accessors as the header.

### 5.7 How children get their context

The parent creates each child's renderer exactly once, sets the context, then
renders. The id generator advances in `newRenderer` (navbar, carousel), so
creating a renderer twice shifts ids.

| parent | what each child receives |
|---|---|
| mj-body | container width (the body `width` as px; unitless gives None), index, siblings (all children), raw siblings |
| mj-section, mj-wrapper | siblings, raw siblings, container width = own container - horizontal border - horizontal padding; non-raw children are wrapped in the Outlook td built with `child.setStyle("td-outlook", td)`, `attr(child, "align")` and the child's `css-class` |
| mj-column, mj-group | index, siblings, raw siblings, container width = the column's current width; the group also adds the extra `mobile-width`; the column wraps each non-raw child in `<tr><td ...>` using the child's `attr` (padding, align, css-class, container-background-color) |
| mj-hero | index, siblings, raw siblings, container width = hero width - horizontal padding (B8) |
| mj-raw | index, siblings and raw siblings = child count, its own container width |
| mj-include (body) | index, siblings and raw siblings from its own children, its container width |
| mj-accordion, mj-social, mj-carousel, mj-navbar | extras (the resolved values of the parent, defaults included) |
| Node, mj-text, mj-button, mj-table | index only |

Raw children (`isRaw()`: Comment, Text, MjRaw) are rendered without the parent's
wrapper and do not count as non-raw siblings. A Node and a body include are not
raw.

### 5.8 Units (`internal/units`)

```go
type Pixel float32
type Percent float32
type SizeKind uint8 // SizePixel, SizePercent, SizeRaw
type Size struct {
	Kind SizeKind
	V    float32
}
type Spacing struct{ Top, Right, Bottom, Left Pixel }

func ParseF32(s string) (float32, bool)    // Rust f32::from_str
func FormatF32(v float32) string           // Rust `{}` for f32
func ParsePixel(s string) (Pixel, bool)    // "<f32>px" or exactly "0"; no trimming
func ParsePercent(s string) (Percent, bool)
func ParseSize(s string) (Size, bool)      // px, %, else a bare f32 (Raw)
func ParseSpacing(s string) (Spacing, bool) // split on single spaces; 1-4 px values
func PixelFromBorder(s string) (Pixel, bool) // first whitespace token as px
func (p Pixel) String() string             // "{v}px"
func (p Pixel) Lower() Pixel               // v <= 1 ? 0 : v-1
func (p Percent) String() string           // "{v}%"
func (s Size) String() string              // px, %, or the bare number
func (s Size) Value() float32
func Round(v float32) float32              // half away from zero
```

- `ParseF32`: validate first with the Rust grammar,
  `[+-]?(inf|infinity|nan|(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?)` case-insensitive,
  then `strconv.ParseFloat(s, 32)`. On `ErrRange` keep the returned value (Rust
  gives infinity or zero, not an error). Go alone would also accept hex floats.
- `FormatF32`: `strconv.FormatFloat(float64(v), 'f', -1, 32)`; special-case
  `NaN`, `inf`, `-inf`.
- All arithmetic is `float32`, in the source's order of operations, with an
  explicit `float32(...)` around every product or quotient that feeds a sum or
  difference, which forbids fused multiply-add on arm64 and other targets.

## 6. JSON and printer

### 6.1 `internal/jsonx`

```go
type Kind uint8 // Null, Bool, Number, String, Array, Object

type Value struct {
	Kind Kind
	Bool bool
	Str  string   // String: decoded; Number: the raw text
	Arr  []Value
	Obj  []Member // source order, duplicates kept
}
type Member struct {
	Key   string
	Value Value
}

func Parse(data []byte) (Value, error)        // strict; exactly one value
func AppendString(dst []byte, s string) []byte // serde_json compact string
```

- Strict JSON: whitespace is space, tab, LF, CR; no trailing commas, single
  quotes or trailing data; empty input is an error; invalid UTF-8 is an error;
  raw control characters in strings are errors; `\uXXXX` with surrogate pairs; a
  lone surrogate is an error; a number that overflows f64 (`1e999`) is an error.
- Depth: a counter that starts at 128 and is decremented at every `[` and `{`;
  reaching 0 is an error, so at most 127 nested containers
  (`json/errors/recursion-limit`, `upstream/issues/depth-limit-legitimate-nesting`).
- `AppendString`: `"` and `\` escaped; `\b \t \n \f \r`; other bytes below 0x20
  as `\u00xx` in lowercase hex; everything else raw (no HTML escaping, non-ASCII
  untouched).

### 6.2 Encoding (`json_codec.go` and element files)

Each node implements `appendJSON`. Generic helpers:

```go
func appendComponentJSON(dst []byte, tag string, attrs *AttrMap, children []Child) []byte
// {"type":tag[,"attributes":{...}][,"children":[...]]}: attributes iff non-empty, children iff non-empty
func appendAttrMapJSON(dst []byte, m *AttrMap) []byte // insertion order; valueless -> null
func appendChildrenJSON(dst []byte, cs []Child) []byte
```

Special shapes (`json-print.md` 1.3-1.8) are written in the element's own file:
mjml root, mj-class and mj-font (attributes always present), mj-element (`name`
always), mj-breakpoint, mj-style, mj-preview (bare child when `One`), comment
(string children), Text and ConditionalComment (bare strings), the includes
(attributes always present, `type` only when not mjml), mj-accordion-element
(title then text).

`(*Mjml).JSON() []byte` is the entry point.

### 6.3 Decoding (`json_codec.go` and element files)

```go
func DecodeJSON(data []byte) (*Mjml, error)

type decodeFn func(v jsonx.Value) (Child, error)

type fields struct{ attrs, children *jsonx.Value } // nil = key absent
// componentFields checks the generic rules: v is an object; only the keys type,
// attributes, children; no duplicate of those; type is a string equal to tag.
func componentFields(v jsonx.Value, tag string) (fields, error)
func decodeAttrMap(v *jsonx.Value) (AttrMap, error)  // absent -> empty; object of string or null; a duplicate key replaces the value at the first position; anything else is an error
func decodeNoAttrs(v *jsonx.Value) error             // absent or null only
func decodeNoChildren(v *jsonx.Value) error          // absent or null only ([] is an error)
func decodeChildArray(v *jsonx.Value, one func(jsonx.Value) (Child, error)) ([]Child, error) // absent -> empty; must be an array
func decodeBodyChild(v jsonx.Value) (Child, error)
func decodeRawChild(v jsonx.Value) (Child, error)
func decodeNode(v jsonx.Value, child func(jsonx.Value) (Child, error)) (*Node, error)
```

serde's "try each untagged variant in order" is implemented without
backtracking, because the typed variants are mutually exclusive by `type`:

1. A JSON string is `*Text` in body, head-include and accordion-title contexts
   and `*ConditionalComment` in raw contexts. Head and the other restricted
   contexts reject strings.
2. An object with a string `type` that has an entry in the context's table is
   decoded by that function.
3. If that fails, or there is no entry, the context's fallback is tried:
   `decodeNode` in body, include-body and raw contexts (D24); no fallback
   elsewhere, so the error propagates.
4. Anything else (number, bool, null, array) is an error.

Tables in `tables.go`:

```go
var bodyDecoders        map[string]decodeFn // comment, the 16 body components, mj-include
var includeBodyDecoders map[string]decodeFn // comment, the 16 body components
var rawDecoders         map[string]decodeFn // comment only
var headDecoders        map[string]decodeFn // comment, mj-attributes, mj-breakpoint, mj-font, mj-include, mj-preview, mj-raw, mj-style, mj-title
var includeHeadDecoders map[string]decodeFn // headDecoders without mj-include
```

The children of mj-attributes, mj-accordion, mj-accordion-element, mj-carousel,
mj-navbar, mj-social and mj-preview are decoded inside the parent's own file.

Root rules (`json-print.md` 1.4, 1.11): object only; `type` must be `mjml`;
unknown keys are errors; inside the root `attributes` unknown keys are dropped
and null means absent; `children` must be an array of mj-head and mj-body
objects, later ones replace earlier ones.

### 6.4 Printer (`print.go` and element files)

```go
type printer struct {
	sb     strings.Builder
	pretty bool
	level  int
}
func (p *printer) indent()                         // pretty: 2 spaces per level
func (p *printer) newline()                        // pretty: "\n"
func (p *printer) pushStr(s string)
func (p *printer) openTag(name string)             // "<name"
func (p *printer) closeTag()                       // ">"
func (p *printer) closedTag()                      // " />"
func (p *printer) endTag(name string)              // "</name>"
func (p *printer) attr(name string, v Opt[string]) // ` name="v"` with `"` -> `&quot;`; None -> ` name`
func printComponent(p *printer, tag string, attrs *AttrMap, children []Child)
// indent <tag attrs; with children: ">" NL, children one level deeper, indent </tag>; else " />"; NL

func (m *Mjml) PrintDense() string
func (m *Mjml) PrintPretty() string // ends with "\n"
```

Special printers (`json-print.md` 2.3-2.6): Node (` />` only when childless and
the tag is void or starts with `mj`), Text and ConditionalComment (indent, raw
string, newline), Comment, mj-title, mj-preview, mj-style (dense verbatim, B14;
pretty re-indents each line), mj-font, mj-breakpoint, mj-class, mj-element,
mj-accordion-element, mj-include (always ` />`, children never printed, D14),
the root (attributes in the order dir, lang, owa).

## 7. Work packages

One blocking package, **F (foundation)**, then eight parallel packages, then a
short sequential **Z (integration)**.

Rules for the parallel packages:

- Every file has exactly one owner (7.2). A package edits only its own files. A
  package may add new files only with a prefix it owns (`mj_carousel_*.go`,
  `section_like_*.go`, `*_test.go` next to its files).
- The API in `ast.go`, `tables.go`, `opt.go`, `omap.go` and every signature
  listed in sections 2-6 is frozen. If a package needs a change there, or finds
  a bug in a file it does not own, it writes the issue to
  `docs/port/issues/<package>.md` (what, where, failing case ids, proposed fix)
  and tells the orchestrator. It does not edit the file.
- Each package works on its own branch (ideally its own git worktree) created
  from the foundation commit, and keeps `go build ./... && go vet ./...` green on
  every commit. Because files do not overlap, branches merge without conflicts.
- A package is done when the cases in its "must pass" list pass on its own
  branch, except those listed as depending on another package; those must pass
  after the merge.

### 7.1 F: foundation (blocking)

F creates **every file listed in 7.2** and makes the whole module compile. What
is complete after F, and what is a stub:

Complete:

- `internal/htmltok` and `internal/units`, with unit tests.
- `internal/jsonx`: parser and string writer.
- `ast.go`, `opt.go`, `omap.go`, `diag.go`, `tables.go`.
- The cursor, the B4 tracker, the generic helpers, the body and raw children
  parsers, the root parse and the `<mjml>` element parse.
- A parse function for **every** element. For elements with the generic shape
  this is the final code (it is a few lines on top of the helpers). The
  specialised children parsers (mj-head, mj-attributes and its entries, mj-font,
  mj-breakpoint, mj-style, mj-title, mj-preview, accordion family, carousel,
  navbar, social) are implemented on the main path from `parser.md` 5.7 and 10.
- Include parsing: attribute parsing, inline children and the error paths that
  do not need a loaded file. Loading is implemented for the body mjml kind only;
  the other kinds return an internal "not implemented" error until package P.
- JSON encode and decode and print for **every** element (generic helpers plus
  the special shapes on their main path), the root JSON and print, the generic
  nodes.
- The render framework: buffer, Tag, renderer interface, `base`, `extras`,
  `attr` and the typed getters, header build, variable header, font-family
  parsing, the document skeleton and the full head render.
- Renderers for: mj-body (complete), mj-section (the default path: no
  background image, not full-width), mj-column (the default path: no gutter,
  default and explicit widths, media query), mj-text (complete), mj-raw, Node,
  Comment, Text, ConditionalComment (complete).
- `mgml.go`, `loader.go` (memory and multi complete, local on the main path),
  `acceptance_test.go`.
- `tools/acc.sh`: a shell script that runs `go test . -run TestAcceptance/<area>/ -json`
  and prints pass and fail counts per sub-area and the failing case ids.

Stubs: every other renderer is a `stubRenderer` that embeds `base` and renders
nothing, so all areas run without panics.

Exit criteria are in section 8.

### 7.1.1 Deviations recorded by F

F delivered more than 7.1 asks; the interfaces of sections 2-6 are unchanged
except where listed. Details are in `docs/port/FOUNDATION.md`.

- **Include loading is complete for every kind** (body mjml and html, head
  mjml, css and the html/css-inline errors, mj-attributes and `<mjml>`
  includes), not only the body mjml kind.
- **More renderers are complete:** mj-section and mj-wrapper (the whole
  `SectionLikeRender`, backgrounds and full-width included), mj-column (gutter,
  borders, inner borders, mobile width), mj-button. Their owners (L1, L2, C)
  keep them and harden them against their cases.
- `mjml.Error` has one extra field, `IncludePath string`, set on include-load
  errors so `mgml.go` can build a `*LoaderError` when a custom loader returns a
  plain error.
- `sectionLike` (section_like.go) is a struct embedded by the section and
  wrapper renderers; its `wrappedChildren func(*renderCursor)` field is the
  override hook mj-wrapper uses (Go embedding has no virtual dispatch).
- Extra helpers not listed in sections 4-6 (all additive): `decodeInContext`,
  `decodeElement`, `decodeLeaf`, `decodeStringChildren`, `decodeHeadChild`,
  `decodeIncludeHeadChild`, `errJSON` (json_codec.go);
  `parseRestrictedChildren` (parse_helpers.go); `newStub`, `countRaw`,
  `renderChildrenIndexed` and the `base.attr*` shorthands (render_core.go);
  `trimRust`, `isRustWhitespace` (render_attr.go); `renderHead` is a function in
  mj_head.go rather than a renderer type.
- The column logic is entirely in `mj_column.go`; `column_like.go` and
  `social_network.go` exist but are empty placeholders for their owners.

### 7.2 File ownership after the foundation

Files in `internal/mjml/` unless a path is given.

| file | content | owner |
|---|---|---|
| `api.go` | contract types | nobody (unchanged) |
| `mgml.go`, `acceptance_test.go` | public API, conversions, adapter | Z (frozen during the parallel phase) |
| `ast.go`, `opt.go`, `omap.go`, `tables.go` | types, tag constants, dispatch tables | Z (frozen) |
| `loader.go`, `loader_test.go` | the three loaders | P |
| `internal/htmltok/*` | tokenizer | P |
| `diag.go`, `parse_cursor.go`, `parse_helpers.go` | diagnostics, cursor, B4 tracker, generic parse helpers | P |
| `parse_body.go`, `parse_raw.go` | body and raw children parsers, raw node parsers | P |
| `parse_root.go`, `mjml_parse.go` | entry point, root loop, `<mjml>` element | P |
| `include_parse.go`, `mj_include_body.go`, `mj_include_head.go` | include machinery; the two include elements: parse, JSON, print, body-include renderer | P |
| `internal/units/*` | units | H |
| `render_core.go`, `render_buffer.go`, `render_tag.go`, `render_attr.go` | render framework | H (API frozen) |
| `render_header.go` | header build, variable header, font-family parsing | H |
| `mjml_render.go` | document skeleton, `Title`, `Preview` | H |
| `mj_head.go` | mj-head: parse, JSON, print, head render (fonts, media queries, styles, raw), accessors | H |
| `mj_attributes.go` | mj-attributes, mj-all, mj-class, mj-element | H |
| `mj_font.go`, `mj_breakpoint.go`, `mj_style.go`, `mj_title.go`, `mj_preview.go` | head elements | H |
| `internal/jsonx/*` | JSON tree and string writer | J |
| `json_codec.go` | generic encode and decode helpers, contexts, `DecodeJSON` | J |
| `print.go` | printer and generic print helper | J |
| `mjml_codec.go` | root JSON encode, decode and print | J |
| `basic_codec.go` | Node, Comment, Text, ConditionalComment: JSON and print | J |
| `basic_render.go` | Node, Comment, Text, ConditionalComment: renderers | C |
| `mj_raw.go`, `mj_text.go`, `mj_button.go`, `mj_image.go`, `mj_divider.go`, `mj_spacer.go`, `mj_table.go` | content components | C |
| `mj_body.go`, `mj_section.go`, `mj_wrapper.go`, `section_like.go` | body, section, wrapper and their shared code | L1 |
| `mj_column.go`, `mj_group.go`, `mj_hero.go`, `column_like.go` | column, group, hero and the shared width code | L2 |
| `mj_accordion.go`, `mj_accordion_element.go`, `mj_accordion_title.go`, `mj_accordion_text.go` | accordion family | I1 |
| `mj_navbar.go`, `mj_navbar_link.go` | navbar family | I1 |
| `mj_carousel.go`, `mj_carousel_image.go` | carousel family | I2 |
| `mj_social.go`, `mj_social_element.go`, `social_network.go` | social family and the network table | I2 |

Each element file holds, for its element: the parse function, `appendJSON`, the
decode function, `print`, `isRaw`, `newRenderer` and the renderer type. The
owner of the file owns all of them.

### 7.3 Parallel packages

Subtest names are `TestAcceptance/<area>/<sub-area>/...`. Case counts are in
parentheses.

**L1: body, section, wrapper**

- Implements: the full `SectionLikeRender` logic (`SRC/mj_section/render.rs`):
  background styles and position parsing, VML `v:rect` and `v:fill`, full-width,
  `render_wrap`, the Outlook td wrapper; mj-wrapper's override; mj-body
  hardening (preview div, content div, width handling).
- Must pass: `layout/body/` (22), `layout/section/` (77), `layout/wrapper/` (29);
  `upstream/compare/mj-body*`, `mj-section*`, `mj-wrapper*`.
- Depends on: L2 for cases with groups or non-default columns; I1 and I2 for the
  two section cases that hold interactive components.

**L2: column, group, hero**

- Implements: the column width math, classes, media queries, mobile width,
  gutter, borders and inner borders (B9), the per-child td; the group (class
  order, conditional td, `mobile-width` extra); the hero (fixed and fluid modes,
  VML image, B8, D26).
- Must pass: `layout/column/` (56), `layout/group/` (19), `layout/hero/` (43);
  `content/placement/` (18, with C); `upstream/compare/mj-column*`, `mj-group*`,
  `mj-hero*`; `upstream/issues/710-*`.
- Depends on: C for image, divider, button children.

**C: content**

- Implements: mj-button (D25, D23), mj-image (B5, widths, full-width, fluid
  CSS), mj-divider (B6, Outlook width), mj-spacer, mj-table, hardening of
  mj-text, mj-raw and the generic node renderers.
- Must pass: `content/mj-text/` (43), `content/mj-button/` (48),
  `content/mj-image/` (38), `content/mj-divider/` (19), `content/mj-spacer/` (7),
  `content/mj-table/` (22), `content/mj-raw/` (16), `content/fonts/` (26);
  `upstream/compare/mj-text*`, `mj-button*`, `mj-image*`, `mj-divider*`,
  `mj-table*`, `mj-raw*`, `mj-spacer*`.
- Depends on: L2 for `content/placement/` (hero and group parents); H for font
  machinery bugs, if any.

**I1: accordion and navbar**

- Implements: the accordion family (CSS literal, the ten propagated keys, title
  and text defaulting, the label font quirk, icon position), JSON reorder and
  comment drop for mj-accordion-element (D24); the navbar family (hamburger, CSS
  literal with `breakpoint.Lower()`, id, `navbar-base-url`).
- Must pass: `interactive/mj-accordion/` (22), `mj-accordion-element/` (11),
  `mj-accordion-text/` (13), `mj-accordion-title/` (18), `mj-navbar/` (29),
  `mj-navbar-link/` (19); `json/body/accordion*`, `json/body/navbar`;
  `upstream/compare/mj-accordion*`, `mj-navbar*`.

**I2: carousel and social**

- Implements: the carousel (CSS generator, radios, thumbnails, controls,
  fallback, B1 comments, B10 thumbnail width, ids) and the social family (the 14
  propagated keys, horizontal and vertical modes, the network table, share URLs,
  icon origin).
- Must pass: `interactive/mj-carousel/` (31), `mj-carousel-image/` (14),
  `mj-social/` (29), `mj-social-element/` (59); `json/body/carousel*`,
  `json/body/social`; `options/social-icon-origin/` (4);
  `upstream/compare/mj-carousel*`, `mj-social*`.

**H: head, attributes, options, render core**

- Implements: hardening of every head element (parse warnings and D27, JSON
  shapes incl. B13, print), the header builders through includes, attribute
  precedence (D20), fonts (D19, B3), breakpoint (D21), styles, mj-raw in head,
  the `<mjml>` attributes in the output, render options. Maintains the render
  framework and `units`.
- Must pass: `head/` (80), `attributes/` (58), `options/` (19); `json/head/`
  (20); the json error cases about head elements (`json/errors/head-*`,
  `mj-attributes-*`, `mj-breakpoint-*`, `mj-class-*`, `mj-element-*`,
  `mj-font-*`, `mj-title-*`); `upstream/compare/mj-attributes*`,
  `mj-breakpoint*`, `mj-font*`, `mj-head*`, `mj-preview*`, `mj-style*`,
  `mj-title*`, `mjml*`; `upstream/issues/mj-font-*`, `356-*`, `579-*`.
- Depends on: I1, I2, C, L1, L2 for `attributes/element/*`,
  `attributes/mj-class/on-*`, `attributes/precedence/*` and several `options/`
  cases that use those components.

**P: parser, includes, loaders**

- Implements: tokenizer and cursor hardening against every syntax, error and
  warning case; all include contexts (D4, D9-D11, B16, B17), span shifting at
  every depth (B2), depth limits and cycles, the local loader in full, the
  body-include renderer.
- Must pass: `syntax/` (88), `errors/` (71), `warnings/` (44), `include/` (166),
  `sample/` (17); `json/include/` (10) and `json/errors/head-include-*`;
  `print/include-*`; `upstream/issues/` (the remaining ones: 402, 409, 432, 439,
  470, 474, 501, 502, 503, 697, 709, depth-limit-*, local-loading-include,
  mj-head-include), `upstream/cli/`, `upstream/unit/`, `upstream/compare-error/`,
  `upstream/compare/comment*`.
- Depends on: the component packages for the few syntax and include cases that
  render buttons, wrappers or interactive components.

**J: JSON and printer**

- Implements: `jsonx` strictness (every `json/errors/` syntax case, the depth
  limit, surrogates, numbers), the generic decode rules (unknown and duplicate
  keys, null handling, the Node fallback, D24), root decode, serde-compatible
  output, the printer (every rule of `json-print.md` section 2), the generic
  nodes' JSON and print.
- Must pass: `json/attributes/` (6), `json/body/` (the cases not listed under
  I1, I2), `json/errors/` (the cases not listed under H and P), `json/format/`
  (4), `json/mjml/` (9), `print/` (42, except `include-*`);
  `upstream/template/` (3).
- Also: checks the `json`, `fromjson`, `print.dense`, `print.pretty` and
  `reparse.dense` ops across all areas after the merge and reports failures to
  the owning package.

### 7.4 Z: integration (sequential, after the merge)

One agent, no file restrictions. Merges all branches, resolves the issues in
`docs/port/issues/`, runs the full suite, fixes what is left in `upstream/`
(207) and any cross-package case, runs `go vet ./...` and `gofmt -l .`, and
removes `stubRenderer` if nothing uses it.

## 8. Foundation exit criteria

1. `go build ./... && go vet ./... && go test ./...` succeed for everything
   except `TestAcceptance` in the root package; the existing tests in
   `./acceptance` still pass.
2. `go test . -run TestAcceptance` runs to the end with no panic and no hang in
   any area (failures are expected).
3. `TestAcceptance/content/mj-text/`: all 43 cases pass with all ops (parse,
   warnings, title, preview, render, json, print.dense, print.pretty, fromjson,
   reparse.dense). This proves mj-text in mj-column in mj-section in mj-body end
   to end.
4. `TestAcceptance/sample/basic` passes.
5. `TestAcceptance/syntax/`: at least 75 of 88 pass. The allowed failures are
   cases whose render needs a stubbed component (button, wrapper, table, image,
   accordion, navbar, social) and they are listed in the hand-over note.
6. `TestAcceptance/errors/`: at least 55 of 71 pass (all that do not need a
   loaded include).
7. `TestAcceptance/warnings/`: the `parse` and `warnings` ops pass for the cases
   without mj-include.
8. The `json`, `print.dense` and `print.pretty` ops pass for at least 90% of the
   ok cases in `layout/`, `content/` and `interactive/` (they do not depend on
   renderers).
9. Every file of 7.2 exists; every stub compiles; `tools/acc.sh` works.
10. A hand-over note `docs/port/FOUNDATION.md` lists: pass counts per area, the
    known gaps per file, and any deviation from this plan.

## 9. Risks, tricky points, testing workflow

### 9.1 Risks and tricky points

1. **float32 math.** Every size is `float32`. A float64 intermediate changes
   digits (`33.333332%`, `200.33331px`, VML `0.29999998`). Keep the source's
   order of operations and wrap products and quotients in `float32(...)` to
   forbid FMA. Counts convert as `float32(n)`.
2. **Rust float parsing and printing.** `ParseF32` must reject what Rust rejects
   (hex, `" 10"`, `"1_0"`, `""`) and accept `5.`, `.5`, `inf`, `nan`. `FormatF32`
   never uses an exponent. `Pixel` needs the `px` suffix or exactly `0`.
3. **Ordering.** Tag attributes, then classes, then styles; attribute maps,
   mj-attributes layers, used fonts and styles keep insertion order; replacing a
   key keeps its first position; media queries are sorted by class name at
   output. Never range over a Go map for output.
4. **Spans.** Byte offsets, not runes. Different sites use different spans (tag
   name, element start, attribute, value). BOM adds 3. Include spans are shifted
   by the wrapper length exactly once; positions inside the wrapper saturate at
   0.
5. **Lazy tokenizing.** Errors after the point where the parser stops pulling
   tokens are never reported (included files after their first top-level close
   tag). Do not pre-tokenize.
6. **The depth quirk.** An unclosed void element in text leaves the tokenizer
   depth one too high, so text after `</mjml>` is `unexpected-token` rather than
   `syntax`. Copy the counter; do not "fix" it. The B4 tracker changes this only
   after a stray void close.
7. **Blank text.** Only text that starts with `\n` or `\r` is dropped by the
   cursor. Space-led blank text is a token: a child in some contexts, an error in
   others.
8. **Body render before head render.** Fonts, media queries and component styles
   are collected while the body renders; a component registers before its
   children render; ids are taken when the renderer is created.
9. **Attribute precedence.** Inline, extras, mj-class, per-tag, mj-all, default.
   A value that wins and then fails to parse gives None (no fall-through), except
   padding sides (fall back to the shorthand) and borders (fall back to
   `border`). Some components read `rawAttribute` directly on purpose.
10. **Escaping.** Only `"` becomes `&quot;`, only in rendered attribute values
    and printed attributes. Text, titles, previews, styles and `@import` are
    verbatim. Entities are never decoded.
11. **Raw-ness and siblings.** Comment, Text and MjRaw are raw; a Node and a body
    include are not, and an include counts as one sibling in a section.
12. **JSON decode.** `children: []` on a leaf and `attributes: {}` on an
    attribute-less element are errors (and trigger the Node fallback in body
    context); `null` is accepted there. Unknown keys are errors on components
    and ignored inside the struct attributes of mjml, mj-font, mj-breakpoint,
    mj-style and the includes. mj-element allows duplicate keys.
13. **Printer.** mj-include never prints children; mj-style differs between
    dense and pretty; an empty Vec prints ` />`, but a Vec with one empty text
    does not; text is not re-indented.
14. **Literals.** `STYLE_BASE`, the accordion CSS, the navbar CSS and the
    carousel `@media` block contain exact newlines and indentation. Copy the
    bytes from the Rust source and compare against a golden.
15. **`*Tag` is mutable.** Clone where Rust clones.
16. **Unicode whitespace.** Rust `trim()` and Go `unicode.IsSpace` agree; use
    `strings.TrimFunc(s, unicode.IsSpace)`, not `strings.TrimSpace` assumptions
    about ASCII. `split(' ')` in Rust is a split on single spaces
    (`strings.Split`), `split_whitespace` is `strings.Fields`.
17. **Local loader.** Symlink resolution of the root itself (the corpus runs
    from a temp or repo path), `file:///` stripped repeatedly, ENOTDIR is
    unreadable, escaping the root is not-found.
18. **Panics in Rust.** Where Rust would panic (malformed conditional comment,
    char-boundary slicing) the port returns a `syntax` error. No corpus case
    depends on it.
19. **Shared tree.** A compile error in one file breaks every package's tests.
    Use one worktree per package.

### 9.2 Testing workflow

```sh
go build ./... && go vet ./...
go test . -run 'TestAcceptance/content/mj-button/'            # one sub-area
go test . -run 'TestAcceptance/content/mj-button/attr-href/'  # one case, all ops
go test . -run 'TestAcceptance/layout/' 2>&1 | grep -c '^    --- FAIL'
tools/acc.sh layout                                           # pass/fail per sub-area
MGML_ACCEPTANCE_DUMP=/tmp/acc go test . -run 'TestAcceptance/layout/hero/'
diff <(sed 's/>/>\n/g' /tmp/acc/layout/hero/default/render.default.actual) \
     <(sed 's/>/>\n/g' acceptance/testdata/cases/layout/hero/default/golden/render.default.html)
```

- Work case by case: read `input.mjml`, read the golden, port the Rust function,
  run the sub-area. Start with the `default` case of a component, then the
  `attr-*` cases.
- A failing `json` or `print.*` op in a render-focused area usually means a
  parse difference; look at `golden/ast.json` first.
- `<area>/NOTES.md` in the corpus explains surprising goldens.
- Add unit tests next to the leaf packages (`htmltok`, `units`, `jsonx`) and for
  tricky helpers (font-family parsing, background position, column widths).
- Before handing over: `gofmt -l .` prints nothing, `go vet ./...` is clean, the
  package's "must pass" list is green or the remaining failures are listed with
  the package they depend on.
