# Port status

Final state of the Go port of mrml on branch `go-port`. This replaces the
mid-port hand-over note (`FOUNDATION.md`). `docs/PORT_PLAN.md` is the original
plan and is kept for its design notes; its work-package sections (7, 8) are
historical.

## Result

- `go test . -run TestAcceptance` passes all 1,712 corpus cases, every op,
  byte for byte. `tools/acc.sh "" -q` prints `1712/1712`. The reference has
  patches B18 to B27 for the fixes from the mgml spike
  (`acceptance/README.md`, "mrml bugs fixed in the reference").
- `go vet ./...` and `gofmt -l .` are clean. One dependency:
  `github.com/customerio/go-juicer` (CSS inlining, see below), which brings
  `github.com/andybalholm/cascadia` and `golang.org/x/net`. Go 1.26 or later
  (go-juicer needs it).
- The public API (`Parse`, `FromJSON`, `Render`, `JSON`, `PrintDense`,
  `PrintPretty`, `Title`, `Preview`, the loaders) is fuzzed (`fuzz_test.go`)
  and returns errors instead of panicking. `Parse`, `FromJSON` and `Render`
  also recover from a panic and return an error that wraps `ErrPanic`.

## Layout

| package | role |
|---|---|
| `mgml` (root) | `api.go` contract types (frozen); `mgml.go` the `Document` API and error conversion; `loader.go` memory, multi and local loaders; `acceptance_test.go` the suite adapter; `fuzz_test.go` fuzz targets |
| `internal/htmltok` | port of the htmlparser 0.2.1 tokenizer (same tokens, spans and failures; returns an error where the Rust crate panics) |
| `internal/units` | `Pixel`, `Percent`, `Size`, `Spacing` with Rust-compatible `f32` parsing and formatting |
| `internal/jsonx` | order-preserving JSON tree decoder (depth limit 128) and serde_json string writer |
| `internal/mjml` | AST, parser, includes, renderer, JSON codec and MJML printer; `inline_css.go` CSS inlining |
| `cmd/mgml` | command-line tool: `render`, `validate`, `json`, `print`, `from-json` (`go install github.com/starrhorne/mgml/cmd/mgml@latest`; `mgml <command> -h` lists the flags) |

Inside `internal/mjml`, each element has one `mj_*.go` file with its parse,
JSON, print and render code. Shared code: `parse_*.go` (cursor, B4 void
tracker, depth limits, generic parsers), `include_parse.go`, `json_codec.go`,
`print.go`, `render_core.go` (renderer interface, `base`, `extras`, child
helpers), `render_attr.go` (attribute lookup and typed getters),
`render_tag.go`, `render_buffer.go`, `render_header.go`, `section_like.go`
(mj-section, mj-wrapper), `column_like.go` (mj-column, mj-group widths),
`social_network.go`, `social_render.go`, `carousel_render.go`, `tables.go`.

## Limits

- Element nesting: 64 (shared along an include chain; the opaque content of
  mj-raw and the other ending tags do not count); include nesting: 8. Both
  return `depth-limit`.
  `ParseOptions.MaxElementDepth` and `MaxIncludeDepth` change them (zero
  keeps the defaults), up to `MaxElementDepthCap` (1000) and
  `MaxIncludeDepthCap` (100); a larger value uses the cap. Parse then
  render takes about 2 KB of goroutine stack per level (mj-hero, the
  deepest) and overflows at about 270,000 levels: Go's 1 GB stack limit
  gives a goroutine at most 512 MiB, as stacks grow by doubling.
- JSON nesting: 128 levels, which bounds the element depth of a document built
  with `FromJSON`, and so the recursion of render, JSON and print.
- Inputs (root or include) over 4 GiB return `size-limit`.
- CSS inlining (only for a document with inline mj-style CSS) refuses HTML
  over 16 MiB or nested deeper than 1,024 elements: `Render` returns an error
  wrapping `ErrInlineCSS`.
- Includes: the loader may return at most `ParseOptions.MaxIncludeBytes`
  (default 8 MiB) in one parse, each load counted, so an include fan-out
  cannot use all the memory. Over it is `size-limit` at the mj-include tag.
- Output: `Render` returns `ErrOutputTooLarge` for HTML over
  `RenderOptions.MaxOutputBytes` (default 32 MiB); the render buffer stops
  growing at the limit. Some components are quadratic like mrml's: an
  mj-carousel with n images builds CSS of size O(n^2) (300 images give about
  2 MB of HTML) before it is written, so callers rendering untrusted
  templates should still bound the input size.

## Deviations from the plan

- All include kinds load (the plan's foundation only loaded body mjml).
- `mjml.Error.IncludePath` lets `mgml.go` wrap a plain error returned by a
  custom loader as `&LoaderError{Path, Reason: LoaderUnreadable, Err}`.
- `sectionLike` is a struct embedded by the section and wrapper renderers; its
  `wrappedChildren` field is the override hook (Go embedding has no virtual
  dispatch).

## CSS inlining (no corpus case)

`<mj-style inline="inline">` is applied to the `style` attributes of the
rendered HTML, as mjml does (mrml does it only with its optional
`css-inline` feature, which the goldens are built without, so the corpus
cannot test it; the tests are `inline_css_test.go`, `FuzzInlineCSS` and
`cmd/mgml`). `Parse` no longer emits the `inline-style-unsupported` warning.

- The head collects the trimmed content of every inline mj-style (direct, or
  from an mjml-type head include) instead of writing a `<style>`. After the
  render, if that CSS is not blank, `inlineCSS` (`internal/mjml/inline_css.go`)
  runs go-juicer, a Go port of juice, the inliner mjml uses, with only that
  CSS. A document without inline CSS is never re-serialized, so its output is
  unchanged byte for byte.
- `<style>` elements already in the document (component CSS, media queries,
  normal mj-style, css includes) are not read and not removed. A head
  include with `css-inline="inline"` is still a normal `<style>` (D4).
- Rules that a style attribute cannot hold (`@media` and other at-rules,
  `:hover` and other dynamic pseudo-classes, pseudo-elements) go to a new
  `<style>` at the end of `<head>`. mjml drops them
  (`insertPreservedExtraCss: false`).
- An existing declaration in a `style` attribute wins over an inlined one,
  unless the inlined one is `!important`. `!important` is kept in the
  attribute (mjml, through juice's defaults, removes it). Inlined
  declarations come first, then the existing ones.
- Only `style` attributes change: unlike mjml, no `width`, `height`,
  `bgcolor`, `align` or `background` attributes are copied from the CSS.
- Rules a browser rejects are skipped; a selector nothing matches is
  harmless. Content inside conditional comments (`<!--[if mso]>`) is comment
  text and is not styled, as in mjml.
- What re-serialization changes in a document with inline CSS (go-juicer
  writes what juice writes, not an HTML5 tree): every touched `style`
  attribute is rewritten as `prop: value; prop: value;`; `attr=""` becomes a
  bare `attr`; `<input ... />` and other void elements lose the `/`;
  unbalanced markup gets implied end tags (an unclosed mj-hero fluid `<td>`,
  a block element inside `<p>`) and stray end tags are dropped; unknown tag
  names are lowercased. Doctype, `<html>` attributes, conditional comments,
  entities (`&nbsp;`, `&amp;`, `&quot;` from B3) and template tags
  (`{{ }}`, `{% %}`, `<% %>`) are kept as written.
- `Render` recovers a panic in the inliner and returns it as an error.
- The printer writes `inline="…"` on mj-style (mrml drops it, D14), so a
  printed document that is parsed again keeps its inlining.

## Opaque ending tags (R11, B26)

mj-text, mj-button, mj-table, mj-navbar-link, mj-social-element and
mj-accordion-text keep their content as one text, as B19 did for mj-raw
(`opaqueChildren` in `internal/mjml/parse_raw.go`, which calls
`cursor.readOpaque`; reference patch
`tools/goldengen/patches/0024-B26-opaque-ending-tags.patch`). Node mjml
copies the source text of these ending tags (mjml-parser-xml `endingTags`),
so input that node accepts no longer fails: misnested tags
(`<b><i>x</b></i>`), a `<` in text, an Outlook ghost table opened in one
mj-text and closed in the next. mj-accordion-title was already text only.
The effects, each checked:

- **JSON AST.** A parsed ending tag has one string child, or none when the
  content is empty or only whitespace (Rust `trim`; mjml trims the content,
  and a blank mj-social-element must render no label). mj-raw keeps its B19
  rule: only empty content gives no child.
- **FromJSON** still accepts element children (raw nodes for mj-text and the
  raw-children tags; body components for mj-button and mj-table), and
  renders them as before (`json/body/mj-text-nested-html`,
  `json/body/mj-button-component-children`). Their print is markup, which
  parses back as one text, so that case is a print_dense round-trip
  exception.
- **Print and pretty print.** The text is printed as it is; the pretty
  print indents its first line only and no longer re-indents the HTML
  (D14 already said the pretty print does not keep text whitespace). A
  dense print parses back to the same text.
- **DisableComments.** Comments (and conditional comments) inside are part
  of the text and stay. `api.go`, `mgml.go`, `README.md` and the CLI flag
  help say so.
- **Depth limit.** HTML inside no longer counts. `TestDepthLimits` and
  `TestDepthCaps` (R6) used HTML in mj-text and mj-table, and nested
  mj-accordion and mj-navbar through mj-accordion-text and mj-navbar-link,
  for depth. Those cases now use HTML elements in mj-column; the deep HTML
  in each ending tag is in the "does not count" list, and nesting through
  an accordion or navbar is no longer possible.
- **Unknown mj-\* warning (S5/B22).** An `mj-*` tag inside is text: no
  component, no `unexpected-element` warning, and an mj-include there is not
  loaded (as in mjml). B27 reports it as `uncompiled-element` (see "Checks on
  opaque content" below). `content/mj-button/mj-text-child` now writes a literal
  `<mj-text>` in the button, as node does.
- **mj-attributes and mj-class** apply to the element's own attributes,
  which are parsed before the content as before (`content/mj-text/mj-class-applies`,
  `TestOpaqueEndingTags`). They never applied to HTML inside.
- **B4, B11, R1/R2 inside.** No longer apply inside: a stray `</br>` or
  `</img>`, a namespaced element, and the case of close or void names are
  written as they are (a browser reads `</br>` as `<br>` and ignores
  `</img>`). They still apply to HTML elsewhere (`syntax/stray-close-br-in-column`,
  `syntax/uppercase-void-in-column`).
- **Warnings on HTML inside.** None from the HTML parser (B27 adds the
  author checks below): no duplicate-attribute warning
  (`warnings/duplicate-attribute-html-in-mj-text` now has none;
  `warnings/duplicate-attribute-valueless` moved its `<input>` to the
  column).
- **Close tag.** The literal `</mj-text` (the element's own lowercase name)
  not followed by a name character, as in B19; `</MJ-TEXT>` is text. No
  such close tag is `unexpected-eof` at the start tag (also for a wrong
  close such as `<mj-text>x</mj-button>`).
- **Renderers.** None inspects these children beyond rendering them in
  order. mj-social-element tests `len(Children) > 0` to render its label
  (hence the blank rule above). mj-table renders its children with
  `renderChildrenIndexed` and computes no width from them. mj-button and
  mj-navbar-link write the children inside the link. Font imports come from
  the `font-family` attribute only (D19). The CSS inliner works on the
  rendered HTML string, not on parsed nodes; HTML in these tags is now
  passed to it as written.
- **Whitespace and entities.** The parser used to drop text that was only
  whitespace and started with a newline (between tags) and wrote every
  element back in a normal form (`<br />`, `"`-quoted attributes, close
  tags in the start tag's case). Now newlines and indentation inside stay,
  and tags are written as in the source. mjml trims the start and end of
  the content; the reference and mgml keep them, as for mj-raw. Entities
  were never decoded and still are not.
- **Error cases.** The cases that used mj-text to reach the strict
  tokenizer (`<` in text, CDATA, processing instruction, malformed
  conditional comment, close-tag prefix and name) now use an HTML element in
  mj-column, and the tests that did the same (`span_test.go`,
  `spike_test.go`, `cmd/mgml` positions and flags) were moved too.

Goldens changed in 114 existing cases, besides the two moved ones (most for whitespace kept inside
mj-text, mj-table, mj-button and mj-accordion-text; then HTML written as in
the source: void tags and self-closing slashes, stray void closes,
close-tag case, single-quoted and duplicate attributes; comments kept with
DisableComments; `mj-*` inside written as text; blank mj-text empty), and
23 cases were added. The full list is entry B26 in `acceptance/README.md`.

## Checks on opaque content (B27)

The opaque content of mj-raw and the other ending tags is copied as
written, so an author error in it used to reach the email with no error.
`readOpaque` now runs `cursor.checkOpaque` on the text it returns
(`internal/mjml/opaque_check.go`; reference patch
`tools/goldengen/patches/0025-B27-opaque-content-checks.patch`, Rust port in
`prelude/parser/opaque_check.rs`). The text and the HTML output do not change:
the checks only add warnings, or errors with `ParseOptions.Strict`. Each
finding has an origin and a span that starts at `<`, so `LineCol` works in the
root and in includes, and a `Message` that tells the author what to do.

- **`uncompiled-element`** (`WarnUncompiledElement`, `ErrUncompiledElement`):
  a start or self-closing tag whose name starts with `mj-`, any case. Silent
  in a plain comment, an attribute value, escaped text, and script, style,
  textarea (raw text). Reported inside an Outlook conditional comment, whose
  markup is real HTML for Outlook. An `mj-include` says it is not loaded.
- **`broken-html`** (`WarnBrokenHTML`, `ErrBrokenHTML`; the reason is in the
  message): unclosed `<!--`; a conditional comment without its end or the
  reverse; a ghost table opened or closed inside a hidden conditional comment
  and not matched in the same element; a `<` before a letter, `/` or `!` that
  does not start a complete tag, end tag, comment or doctype; a self-closing
  non-void element (`<span/>`); `<![CDATA[`.
- **Not reported:** unclosed or misnested formatting tags (`<b>`, `<i>`,
  `<a>`, `<p>`, `<li>`, `<td>`), uppercase tags, unquoted or duplicate
  attributes, `a < b`, `<3`, `1<2`, `&lt;b`, void elements in any case,
  prefixed names (`<o:p/>`, `<v:fill/>`) and svg or math content.
- **mj-raw** is not checked for the balance of conditional comments or for a
  half ghost table: the ghost table split over two mj-raw is supported (B19).
  An unclosed `<!--` is still reported there. In mj-text and the other ending
  tags the same split is reported, because there it is almost always an
  error.
- **Strict** (`ParseOptions.Strict`, `mgml render --strict`, `mgml validate
  --strict`): the first finding, in template order, is a `ParseError`; an
  unknown `mj-*` element in a container (B22) is an `unexpected-element`
  error. The reference has no Strict option, so Strict is tested by Go tests
  and `FuzzParse` only.
- **Cost.** `BenchmarkParse` (the 14 KB amario template): about +6% against
  3a7c0381 (151.6 us to 161.7 us, median of 12 runs, interleaved);
  `BenchmarkParseOpaqueHeavy` (60 blocks of HTML in mj-text, the worst
  case): about +67%. No allocation is added for a template with no finding.
- **Limits of the scan.** It reads the text like an HTML5 browser, but is
  not a full parser: only `table` counts for the ghost table, and a
  `<!--[if ...]>` with no `-->` at all is reported as an unclosed comment,
  not as an unbalanced conditional comment.

## Known gaps (no corpus case)

- HTML in mj-raw and the other ending tags is copied as it is (B19, B26,
  as in mjml). A self-closing non-void tag there (`<div />`) is not
  expanded to `<div></div>`, so an HTML5 browser reads it as a start tag.
  The README says so, and B27 gives a `broken-html` warning for it.
- The content of an ending tag ends at the first `</mj-text` (B19, B26).
  mjml-parser-xml counts nested ending tags, so as far as the port knows
  (not checked against node) mjml ends
  `<mj-text><mj-text>a</mj-text>b</mj-text>` at the second close tag.

- serde's sequence forms of derived structs (`attributes` as an array for
  `<mjml>` or mj-breakpoint, `{"css":[true]}` for includes) are rejected by
  `FromJSON`.
- Error message wording is informative only (the contract checks kinds,
  origins, spans and fields).

## Workflow

```sh
tools/acc.sh                    # every area: pass/total per sub-area, then failing cases and ops
tools/acc.sh layout/column      # one area or sub-area
go test . -count=1 -run 'TestAcceptance/content/mj-image/basic/'          # one case, verbose diff
MGML_ACCEPTANCE_DUMP=/tmp/out go test . -run 'TestAcceptance/content/mj-image/'  # write actual outputs
go test -run '^$' -fuzz FuzzParse -fuzztime 60s .                         # fuzz the parser
go test -run '^$' -fuzz FuzzFromJSON -fuzztime 60s .                      # fuzz the JSON decoder
```

A case's `fromjson` and `reparse.dense` ops also compare the render, so a
render bug shows up as three failing ops.
