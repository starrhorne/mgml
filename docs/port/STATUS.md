# Port status

Final state of the Go port of mrml on branch `go-port`. This replaces the
mid-port hand-over note (`FOUNDATION.md`). `docs/PORT_PLAN.md` is the original
plan and is kept for its design notes; its work-package sections (7, 8) are
historical.

## Result

- `go test . -run TestAcceptance` passes all 1,648 corpus cases, every op,
  byte for byte. `tools/acc.sh "" -q` prints `1648/1648`. The reference has
  patches B18 to B25 for the fixes from the mgml spike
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
  mj-raw does not count); include nesting: 8. Both return `depth-limit`.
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

## Known gaps (no corpus case)

- HTML in mj-raw is copied as it is (B19, as in mjml). A self-closing
  non-void tag there (`<div />`) is not expanded to `<div></div>`, so an
  HTML5 browser reads it as a start tag. The README says so.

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
