# json/ notes (WP8)

JSON input is decoded with `serde_json::from_str::<Mjml>`. Every failure maps to
`{"kind":"invalid-json"}`. Most child lists are `#[serde(untagged)]` enums, so a
nested error is reported only as "data did not match any variant of untagged enum
MjmlChild". The cause in each `json/errors/*` case was checked by an ok
counterpart that differs only in the field under test (for example
`head/mj-breakpoint-no-attributes` against `errors/mj-breakpoint-empty-attributes`).

## Surprising decoding behaviour

- **Fallback to a generic node in body context.** `MjBodyChild` ends with
  `Node<MjBodyChild>`, which accepts any `type` string. Anything that fails its
  own variant becomes a raw html node, rendered verbatim as `<tag ...>`:
  - `body/unknown-mj-tag-becomes-node`: `{"type":"mj-unknown"}`.
  - `body/mj-image-with-children-becomes-node`: `"children": []` on a leaf. A leaf's
    children type is `()`, which accepts only absent or `null`
    (`body/mj-image-children-null`). The AST serializes identically to a real
    mj-image, so `roundtrip.json` is false: re-decoding gives an MjImage, which
    renders differently.
  - `body/comment-array-children-becomes-node`: `comment` with array children
    becomes an html `<comment>` element.
  - `include/body-no-attributes-becomes-node` and
    `include/body-css-type-becomes-node`: a body `mj-include` with no attributes,
    or with `type: "css"`, becomes a node and renders as a literal `<mj-include>` tag.
- **No fallback in head, mjml, mj-attributes or list components.** The same
  mistakes there are hard errors (`errors/head-unknown-type`,
  `errors/mjml-child-unknown`, `errors/mj-attributes-unknown-child`).
- **Unknown keys** on any component (`type`/`attributes`/`children` only) are
  rejected, also on the node fallback (`errors/root-unknown-field`,
  `errors/body-element-unknown-field`). By contrast, **unknown keys inside the mjml
  `attributes`** are silently dropped (`mjml/attribute-unknown-ignored`), because
  `MjmlAttributes` is a plain derived struct.
- **Null attribute values** are accepted (`AttributeMap` is
  `Map<String, Option<String>>`). They survive in the AST as `null` and print as a
  bare attribute name (`attributes/null-value`). On `mjml`, `null` means absent
  (`mjml/attribute-null`).
- **Duplicate keys inside `attributes`**: the last value wins at the first key's
  position (IndexMap insert) (`attributes/duplicate-key`). Duplicate
  `type`/`attributes`/`children` keys are errors.
- **mjml children**: order does not matter and the output is always head then body
  (`mjml/body-before-head`). A second mj-body silently replaces the first
  (`mjml/duplicate-body-last-wins`).
- **mj-accordion-element children**: comments are silently dropped, the title is
  always output before the text, and a later title replaces an earlier one
  (`body/accordion-element-reorder-and-drop`).
- **mj-breakpoint**: no `attributes` key gives width `""` (accepted;
  `head/mj-breakpoint-no-attributes`), but `"attributes": {}` is an error (missing
  `width`).
- **mj-font**: `attributes` with both fields is required. With
  `{"name":"","href":""}` it is accepted, but is serialized as `{"type":"mj-font"}`,
  which cannot be decoded again, so `roundtrip.json` is false
  (`head/mj-font-empty-fields`).
- **mj-element without `name`** is accepted with an empty tag name, and prints as
  `< color="red" />` (`head/mj-element-no-name`).
- **mj-preview** children may be a single string or an array of strings and
  comments.
- **Head mj-include** `type` is `"html"`, `"mjml"` (the default, omitted on
  output), or the object `{"css":{"inline":bool}}`. The plain string `"css"` is
  rejected (`errors/head-include-css-string-type`). A head include with
  `type: "html"` is accepted from JSON (it cannot come from parsing), and its
  `mj-title` child is ignored for `<title>` (`include/head-html`).
- **Strings in `mj-text`/`mj-raw` children** decode as the `ConditionalComment`
  variant, which is first in `MjRawChild` and accepts any string. Output is
  unaffected (both print and render verbatim).
- **Nesting depth**: serde_json's recursion limit (128) applies, giving
  "recursion limit exceeded" (`errors/recursion-limit`).

## print_dense round-trip false (JSON input)

- All `include/*`: the printer emits `<mj-include ... />` and drops the resolved
  children, so re-parsing without a loader cannot succeed.
- `attributes/empty-string`, `body/mj-text-markup-in-string`,
  `body/void-node-with-children`, `body/mj-image-with-children-becomes-node`,
  `head/mj-element-no-name`, `head/mj-style-multiline`: text is printed raw (no
  escaping), and an empty text child or a void element with children cannot be
  reproduced by the parser.

## Suspected mrml bug (no case possible)

- A `comment` child inside `mj-carousel` makes rendering fail with
  `unknown fragment radio`. This happens both from JSON and from MJML
  (`<mj-carousel><!-- c --><mj-carousel-image .../></mj-carousel>`). The
  carousel's radio/thumbnail loop calls `render_fragment` on every child, comments
  included. Rendering errors are not part of the contract, so there is no case.
  `body/carousel` has no comment child.

## Update (verification)

- (Superseded by the update below.)

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). In the patched reference:

- A comment child of mj-carousel renders (B1): `body/carousel-comment` (renamed from
  `body/carousel-comment-render-error`) is an ok case.
- An mj-font with empty name and href serializes as
  `{"type":"mj-font","attributes":{"name":"","href":""}}` and round-trips (B13):
  `head/mj-font-empty-fields`.
- `head/mj-style-multiline` round-trips through the dense print: the dense print
  keeps mj-style content verbatim (B14).
