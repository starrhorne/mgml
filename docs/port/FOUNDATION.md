# Foundation (package F): hand-over note

Branch `go-port`. Everything in plan section 7.2 exists and compiles;
`go vet ./...` and `gofmt -l .` are clean. `go test ./acceptance/... ./internal/...`
and the root unit tests pass. `go test . -run TestAcceptance` runs every area
to the end with no panic and no hang (about 1 s).

## How to run an area

```sh
tools/acc.sh                    # every area: pass/total per sub-area, then failing cases and ops
tools/acc.sh layout/column      # one area or sub-area (the subtest path after TestAcceptance/)
tools/acc.sh interactive -q     # counts only
go test . -count=1 -run 'TestAcceptance/content/mj-image/basic/'          # one case, verbose diff
MGML_ACCEPTANCE_DUMP=/tmp/out go test . -run 'TestAcceptance/content/mj-image/'  # write actual outputs
```

A case's `fromjson` and `reparse.dense` ops also compare the render, so a
render bug shows up as three failing ops.

## Pass counts after F (cases, all ops)

| area | pass | | area | pass |
|---|---|---|---|---|
| errors | 71/71 | | json | 102/112 |
| warnings | 43/44 | | print | 39/42 |
| syntax | 80/88 | | sample | 16/17 |
| head | 79/80 | | options | 12/19 |
| include | 161/166 | | attributes | 37/58 |
| content | 130/237 | | layout | 170/246 |
| interactive | 0/245 | | upstream | 129/207 |
| **total** | **1069/1632** | | | |

Notable sub-areas: `content/mj-text` 43/43, `content/mj-button` 48/48,
`content/mj-raw` 16/16, `layout/section` 76/77, `layout/wrapper` 28/29,
`layout/column` 46/56, `layout/body` 20/22, `head/*` all but one.

Every remaining failure is a `render.*` op (plus the `fromjson` and
`reparse.dense` ops that re-render) of a case that renders a stubbed
component. **No `parse`, `warnings`, `error`, `title`, `preview`, `json`,
`print.dense` or `print.pretty` op fails anywhere in the corpus.**

Exit criteria (plan section 8): 1-4 and 6-10 met. Criterion 5: syntax is
80/88; the 8 failures all render stubbed components:
`comment-in-mj-accordion`, `comment-in-mj-navbar`, `comment-in-mj-social`
(I1/I2), `html-in-mj-table` (C), `long-attribute-value`,
`non-ascii-attribute`, `open-close-empty-components`,
`self-closing-components` (mj-image and friends, C).

## What is complete

- `internal/htmltok`, `internal/units`, `internal/jsonx` with unit tests.
- `ast.go`, `opt.go`, `omap.go`, `diag.go`, `tables.go`.
- Parser: cursor, B4 tracker, span shifting, depth limits, every element's
  parse function, every children parser, root and `<mjml>`.
- Includes: **all kinds load** (deviation, see below): `<mjml>`-level,
  mj-attributes, body (mjml and html), head (mjml, css, html and css-inline
  errors). The body-include renderer is complete.
- JSON encode/decode and print for every element, the root and generic nodes.
- Render framework: buffer, Tag, renderer interface, `base`, `extras`,
  `attr` and typed getters, header, variable header, font families, document
  skeleton, full head render (fonts, media queries, styles, mj-raw).
- Renderers complete: mj-body, mj-section and mj-wrapper (whole
  `SectionLikeRender`, including backgrounds and full-width), mj-column (gutter,
  borders, inner borders, mobile width), mj-text, mj-button, mj-raw, Node,
  Comment, Text, ConditionalComment, mj-include (body).
- Root package: `mgml.go`, `loader.go` (memory, multi and local all complete,
  with `loader_test.go`), `acceptance_test.go` (adapter, `safeDoc`, panic
  recovery). `tools/acc.sh`.

## Stubs: what each one expects

Each stub is `func (e *MjX) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }`.
Replace it with a renderer type following `mj_text.go` / `mj_button.go`:
embed `base` (and `extras` if the Rust renderer keeps parent extras), call
`r.init(r, ctx)`, implement `tag`, `rawAttribute` (`e.Attributes.Get`),
`defaultAttribute`, `render`, and any hook the Rust code overrides
(`setStyle`, `getWidth`, `addExtraAttribute`/`rawExtraAttribute`).
Take ids with `ctx.newID()` inside `newRenderer` (navbar, carousel).

| file | owner | stubbed | notes |
|---|---|---|---|
| `mj_image.go`, `mj_divider.go`, `mj_spacer.go`, `mj_table.go` | C | renderer | parse/JSON/print done; `renderChildrenIndexed` exists for mj-table |
| `mj_group.go`, `mj_hero.go` | L2 | renderer | group must implement `setStyle("td-outlook")` and `getWidth`; see `mj_column.go` for the width math; `column_like.go` is an empty placeholder |
| accordion files, `mj_navbar*.go` | I1 | renderers | JSON reorder/drop for mj-accordion-element and title-only-strings decode are done |
| `mj_carousel*.go`, `mj_social*.go`, `social_network.go` | I2 | renderers | `RenderOptions.SocialIconOrigin` is never empty; `social_network.go` is empty |

## Interface changes and deviations (also in PORT_PLAN.md 7.1.1)

- All include kinds load in F (plan said body mjml only).
- `mjml.Error.IncludePath` added: the path of a failed include-load, used by
  `mgml.go` to wrap a non-`*LoaderError` loader error as
  `&LoaderError{Path, Reason: unreadable, Err}`.
- `sectionLike` struct (section_like.go) embedded by the section and wrapper
  renderers; `wrappedChildren` is the override hook (no virtual dispatch in Go).
- Additive helpers: `decodeInContext`, `decodeElement`, `decodeLeaf`,
  `decodeStringChildren`, `decodeHeadChild`, `decodeIncludeHeadChild`,
  `childrenOnly`, `errJSON` (json_codec.go); `parseRestrictedChildren`
  (parse_helpers.go); `newStub`, `countRaw`, `renderChildrenIndexed`, the
  `base.attr/attrPixel/attrSize/attrExists/attrEquals` shorthands
  (render_core.go); `trimRust`, `isRustWhitespace`, `attrBorder`
  (render_attr.go); `renderHead` is a function in mj_head.go.
- `mj_button.go` and `mj_wrapper.go` renderers are complete (owners C and L1
  keep them).

## Known gaps per file

- `parse_root.go`: the 4 GiB `size-limit` error is not implemented (no case).
- `json_codec.go`, `mjml_codec.go`, `mj_breakpoint.go`, `mj_include_*.go`:
  serde's sequence forms of derived structs (`attributes` as a 3-element array
  for `<mjml>`, a 1-element array for mj-breakpoint, `{"css":[true]}`) are not
  accepted; no corpus case uses them. Error messages are informative only.
- `mj_head.go`: `css-inline` has no effect (the reference is built without
  the css-inline feature); inline mj-style is rendered as a normal style.
- `render_core.go`: `stubRenderer` should be deleted by Z when unused.
- Everything else: no known gap; failures in the table above are stubbed
  renderers only.
