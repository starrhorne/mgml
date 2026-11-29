# head/ notes (WP5)

Observed mrml behaviour, with the case that pins it. "mjml" means the
reference JS implementation (mjml 4.x) as documented / as we know it behaves.

## Title and preview
- Last one wins for duplicated `mj-title`, `mj-preview` and `mj-breakpoint`
  (`mj-title/duplicate-last-wins`, `mj-preview/duplicate-last-wins`,
  `mj-breakpoint/duplicate-last-wins`).
- Title text is copied verbatim, never trimmed and never entity-decoded, into both
  `<title>` and the content div's `aria-label` (`mj-title/whitespace`,
  `mj-title/entities`). mjml trims the title; possible deviation.
- With no title (or an empty one) `<title></title>` is still emitted and the
  `aria-label` attribute is omitted (`mj-title/absent`, `mj-title/empty`).
- An empty `mj-preview` still emits the hidden preview `<div>` with no content
  (`mj-preview/empty`). mjml emits nothing for an empty preview; deviation.
- Comments inside `mj-preview` are dropped from the content, leaving the two
  surrounding text pieces concatenated (`mj-preview/with-comment` -> `Before  after`).

## mj-breakpoint
- Only a value that parses as a pixel (`320px`, `320.5px`) is used. Unitless
  (`320`), percent (`50%`), invalid (`wide`) and missing width all silently fall back
  to `480px` (`mj-breakpoint/width-*`). mjml would emit the string as written.
- The breakpoint only appears in the column media queries; with no columns there is
  no trace of it (`mj-breakpoint/no-columns`).
- `whatever="42px"` on mj-breakpoint gives an `unexpected-attribute` warning.

## mj-font
- `mj-font` hrefs take priority over the render-option font map for the same name,
  including default names such as `Lato` (`mj-font/override-default-name`; see also
  `options/fonts/mj-font-beats-option`).
- Duplicate `mj-font` name: last href wins (`mj-font/duplicate-name-last-wins`).
- Fonts are imported in first-use order across the document, each once; links all
  come first, then a single `<style>` with all the `@import`s
  (`mj-font/multiple-used`, `mj-font/with-default-font`).
- Font-family values are split on commas outside quotes, and quotes are stripped:
  `'Open, Sans'` matches an mj-font named `Open, Sans` (`mj-font/quoted-name-with-comma`).
- `<mj-font unknown="whatever" />` parses (warning) into an mj-font with empty
  name/href. Its JSON is `{"type":"mj-font"}`, which mrml cannot deserialize again:
  **`roundtrip.json=false`** for `head/mj-font/unknown-attribute`. The printer writes
  `name="" href=""`.

## mj-style
- Each `mj-style` becomes its own `<style type="text/css">` (content trimmed), in
  source order. mjml concatenates all mj-style blocks into a single `<style>`;
  deviation (`mj-style/multiple`).
- An empty / self-closing `mj-style` still emits an empty `<style type="text/css"></style>`
  (`mj-style/empty`, `mj-style/self-closing`).
- Head order is fixed: base styles, font links/imports, column media queries,
  component-generated styles (e.g. `mj-full-width-mobile` from fluid-on-mobile
  images), mj-style blocks, then head mj-raw content, whatever the source order
  (`mj-style/after-generated-styles`, `mj-style/interleaved-with-raw`,
  `mj-raw/after-styles`).
- mj-style content is not raw text for the tokenizer: `<b>` inside the CSS is an
  `unexpected-token` error (`mj-style/angle-tag-in-css`, error case). `>`, quotes and
  `&amp;` are fine and are kept verbatim (`mj-style/special-characters`).

## mj-raw in head
- Rendered at the very end of `<head>`, after all styles, in source order. Plain
  comments inside it are kept (removed with disable_comments, see options/).

## Structure
- Comments directly in mj-head are parsed (they are in the AST/print) but never
  rendered (`structure/comment-in-head`).
- Two `mj-head` (or two `mj-body`) elements: the last one replaces the first one
  completely, no merge (`structure/two-heads`, `structure/two-bodies`).
- `mj-head` after `mj-body` works the same as before it.
- No body: output is `<body></body>` and the head has no font import or media
  query (`structure/head-only`, `structure/empty-mjml`).

## mjml / mj-body attributes
- `lang` (default `und`) and `dir` (default `auto`) on `<mjml>` go to both `<html>`
  and the content `<div>`. `lang=""` is emitted as `lang=""`.
- `owa="desktop"` is parsed and printed but has no effect on rendering
  (`mjml-attr/owa-desktop`). In mjml, owa=desktop changes the media-query output for
  Outlook web; deviation.
- `lang`, `dir`, `role` and `aria-label` on `mj-body` are accepted silently (no
  warning) and ignored; the content div always uses the `<mjml>` lang/dir, role
  `article` and the title as aria-label (`mj-body-attr/*`).

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). In the patched reference:

- `mj-font/unknown-attribute` serializes as
  `{"type":"mj-font","attributes":{"name":"","href":""}}` and round-trips (B13).
- `mj-font/href-with-double-quote` (new): the `<link href>` writes `"` as `&quot;`
  (B3); the `@import url(...)` is not an attribute and keeps it as written, so this
  case does not round-trip through the dense print.
- The dense print keeps mj-style content verbatim (B14, `mj-style/single`).
- `mj-breakpoint`: a duplicate `width` keeps the first value, with a warning (B16,
  `warnings/duplicate-attribute-mj-breakpoint`).
