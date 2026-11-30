# Port status

Final state of the Go port of mrml on branch `go-port`. This replaces the
mid-port hand-over note (`FOUNDATION.md`). `docs/PORT_PLAN.md` is the original
plan and is kept for its design notes; its work-package sections (7, 8) are
historical.

## Result

- `go test . -run TestAcceptance` passes all 1,632 corpus cases, every op,
  byte for byte. `tools/acc.sh "" -q` prints `1632/1632`.
- `go vet ./...` and `gofmt -l .` are clean. Standard library only.
- The public API (`Parse`, `FromJSON`, `Render`, `JSON`, `PrintDense`,
  `PrintPretty`, `Title`, `Preview`, the loaders) is fuzzed (`fuzz_test.go`)
  and returns errors instead of panicking.

## Layout

| package | role |
|---|---|
| `mgml` (root) | `api.go` contract types (frozen); `mgml.go` the `Document` API and error conversion; `loader.go` memory, multi and local loaders; `acceptance_test.go` the suite adapter; `fuzz_test.go` fuzz targets |
| `internal/htmltok` | port of the htmlparser 0.2.1 tokenizer (same tokens, spans and failures; returns an error where the Rust crate panics) |
| `internal/units` | `Pixel`, `Percent`, `Size`, `Spacing` with Rust-compatible `f32` parsing and formatting |
| `internal/jsonx` | order-preserving JSON tree decoder (depth limit 128) and serde_json string writer |
| `internal/mjml` | AST, parser, includes, renderer, JSON codec and MJML printer |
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

- Element nesting: 64 (shared along an include chain); include nesting: 8.
  Both return `depth-limit`.
- JSON nesting: 128 levels, which bounds the element depth of a document built
  with `FromJSON`, and so the recursion of render, JSON and print.
- Inputs (root or include) over 4 GiB return `size-limit`.
- Output size is not limited. Some components are quadratic like mrml's: an
  mj-carousel with n images emits CSS of size O(n^2) (300 images give about
  2 MB of HTML). Callers rendering untrusted templates should bound the input
  size.

## Deviations from the plan

- All include kinds load (the plan's foundation only loaded body mjml).
- `mjml.Error.IncludePath` lets `mgml.go` wrap a plain error returned by a
  custom loader as `&LoaderError{Path, Reason: LoaderUnreadable, Err}`.
- `sectionLike` is a struct embedded by the section and wrapper renderers; its
  `wrappedChildren` field is the override hook (Go embedding has no virtual
  dispatch).

## Known gaps (no corpus case)

- serde's sequence forms of derived structs (`attributes` as an array for
  `<mjml>` or mj-breakpoint, `{"css":[true]}` for includes) are rejected by
  `FromJSON`.
- `mj-style inline="inline"` has no inlining effect: the reference is built
  without mrml's `css-inline` feature, so the style is emitted as a normal
  `<style>` with an `inline-style-unsupported` warning.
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
