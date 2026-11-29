# upstream/ notes

Counts: compare 157, compare-error 1, template 3, cli 3, issues 38, unit 5 (207 total).

- compare/*: byte copies of mrml-core/resources/compare/success/*.mjml (no .html). Only mj-body has an extra
  `nocomments` render. Upstream's `should_render!` always uses default options, so no other fixture needs variants.
  `compare/mj-body-without-comments.html` is not referenced by any upstream test (mjml's output; unused).
- compare/mj-style and template/air-astana: `roundtrip.print_dense` is false (printed MJML does not reparse to the same bytes).
- compare-error/mj-head-unknown-tag: unexpected-element at the mj-unknown span [24,34].
- cli/empty: empty file -> no-root-element. cli/invalid (`<mjml foo="bar"></mjml>`) is actually valid for mrml and parses;
  the name is upstream's. cli/with-local-include uses the CLI routing (file:// -> local on partials, "" -> noop).
- Skipped: cli with-http-include and with-multi-include (both contain an HTTP include), cli amario.mjml/json
  (byte-identical to resources/template/amario.*), http_loading.rs, async tests (duplicates), css-inline test in mjml/render.rs.
- issues/depth-limit-nested-elements has a 20000-deep input (~220 KB), as upstream does.
- issues/502-error-position-invalid-include-child: error span [1,16] is relative to the included file (not shifted by the
  wrapper), origin is the include path.
- issues/710-*: the px-zero cases are references showing 0 and 0px give equivalent output upstream asserts.
- Issue number mapping: 697 = br end tags, 709 = attribute values verbatim, 710 = unitless zero padding.
- unit/: scenarios from comment/render.rs and conditional_comment/render.rs using disable_comments.
  A comment nested inside a conditional comment is kept by default and stripped from the
  conditional comment output with disable_comments (conditional-comment-inner-comment).
- Local loader unit tests in prelude/parser/local_loader.rs use the repo layout, not ported.

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). Upstream tests that pin a stock bug no
longer match the goldens:

- `issues/501-open-close-include-empty-loads` (renamed from
  `issues/501-open-close-include-does-not-load`): upstream `tests/issue-501.rs`
  asserts that an empty open/close include in mj-attributes is not loaded; the
  reference loads it, as in every other context (B17).
- `compare/mj-style`, `template/air-astana`: the dense print keeps mj-style content
  verbatim and now round-trips (B14).
