# warnings/ notes (WP6)

## Coverage

- `unexpected-attribute`: mjml, mj-head, mj-title, mj-preview, mj-attributes, mj-raw
  (attribute-less elements), mj-style, mj-font, mj-breakpoint, and mj-include in
  body / head / mj-attributes. The include cases give the mj-include children so no
  loader is involved (D9); the include directly under `<mjml>` always loads and is
  left to `include/`.
- `duplicate-attribute`: components, childless components, HTML nodes in body,
  mj-raw and mj-text, mj-all, mj-class (including `name`), component defaults in
  mj-attributes.
- `unexpected-element`: mj-style, mj-section, mj-title and an unknown tag directly
  in `<mjml>`. The span is the element start (`<mj-style`, starting at `<`), unlike
  error spans, which start at the tag name.
- `inline-style-unsupported`: NOT covered. It needs `mj-style inline="inline"`,
  which the corpus rules forbid outside error cases, and error cases have no
  warnings.

## Surprising mrml behaviour

- Stock mrml (see the update below): mjml and mj-font have hand-written attribute
  parsers that overwrite. The LAST
  value wins and there is no warning. This contradicts README D7 ("first wins, with
  a warning") for these two elements.
- `duplicate-attribute-mj-class-name`: the first `name` is used; the duplicate is
  warned about and not added to the class attributes.
- `unexpected-attribute-mj-font-valueless-name`, `unexpected-attribute-mj-breakpoint-valueless-width`:
  a known attribute without a value is reported as unexpected.
- `unexpected-attribute-mjml-several`: every unknown attribute on mjml is warned
  about, but attribute-less elements only warn about the first one (in stock
  mrml a second one is an error; see the update below).
- `warning-inside-ignored-element`: warnings inside an element that mjml then
  ignores (mj-section directly under mjml) are still reported, after the
  unexpected-element warning.
- `unexpected-element-mj-title-in-mjml`: the ignored mj-title does not set the title.

## Round-trip exceptions (for the README list)

- `warnings/unexpected-attribute-mj-include-with-children`,
  `warnings/unexpected-attribute-mj-include-in-head-with-children`:
  `roundtrip.print_dense=false`. The printer drops the children of an mj-include
  (and the unknown attribute), so reparsing the print tries to load the file.

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). In the patched reference:

- Duplicate attributes behave the same on every element: the first value wins and
  each later one gets `duplicate-attribute` (B16). Cases `duplicate-attribute-mjml`
  and `duplicate-attribute-mj-font` (renamed from `*-no-warning`), and new
  `duplicate-attribute-mj-breakpoint`, `duplicate-attribute-mj-include-path`,
  `duplicate-attribute-mj-include-type` (a duplicate `type` is not validated).
- Attribute-less elements warn about every attribute (B12):
  `unexpected-attribute-mj-title-several`, `unexpected-attribute-mj-head-several`
  (moved from `errors/unexpected-token-second-attribute-on-*`).
- Valueless known attributes still warn `unexpected-attribute`; that is README
  deviation D27.
