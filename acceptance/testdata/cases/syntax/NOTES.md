# syntax/ notes (WP6)

Parser edge cases that mrml accepts. Rejected inputs live in `errors/`.

## Surprising mrml behaviour

- `mismatched-close-tag` moved to `errors/unexpected-token-mismatched-close-tag`:
  stock mrml never checked close-tag names; the reference now does (B18).
- `namespaced-element-in-body`: a prefixed element directly in a body container
  (`<o:p>`) becomes a node named `p`; the prefix is lost. In `mj-raw`/`mj-text`
  content (`namespaced-element-in-mj-raw`), nested nodes keep the qualified name
  `o:p`. Suspected mrml bug (body nodes use the local name, raw nodes the qualified name).
- `void-close-br`, `void-open-close-br-in-body`: `</br>` becomes a second `<br>`, so
  `<br></br>` yields two `br` nodes. In stock mrml a stray `</br>` with no `<br>` before it is a
  tokenizer error, because htmlparser counts depth and treats the document as closed
  early (fixed by B4, see the update below). `void-close-other-dropped`: `<img></img>`
  is one img (the end tag is dropped).
- `leading-spaces-before-root`, `bom-before-root`: leading spaces and a UTF-8 BOM
  before `<mjml>` are skipped by the tokenizer. Text before the root is a `syntax`
  error (`errors/syntax-text-before-root`).
- `comment-before-mjml`, `comment-after-mjml`: comments around the root are
  accepted and do not appear in the AST or output.
- `two-bodies-last-wins`, `two-heads-last-wins`: a later `mj-body`/`mj-head` replaces
  the earlier one, silently.
- `comment-in-mj-preview`: the comment is kept in the AST but dropped from the
  preview text, leaving two spaces (`"Hello  world"`).
- `newline-only-mj-text`: text that starts with a newline and is all whitespace is
  dropped by the tokenizer layer (`<mj-text />` on print); whitespace-only text that
  starts with a space is kept (`whitespace-only-mj-text`).
- `bare-ampersand-in-text`, `entities-in-text`, `mj-title-entities`: entities and bare
  `&` are kept verbatim (no decoding); `title` in parse.json is `A &amp; B`.
- `crlf-line-endings`: CR characters are kept in text.
- `depth-64`: 62 nested `<div>` inside `<mjml><mj-body>` is exactly the 64-level
  limit (mjml=1, mj-body=2). One more is `errors/depth-limit-65`.

## Round-trip exceptions (for the README list)

- `syntax/depth-64`: `roundtrip.json=false`. serde_json's recursion limit (128)
  rejects the AST JSON of a 64-deep document (each level is an object plus an array).
- `syntax/attribute-value-with-quotes`: `roundtrip.print_dense=false`. The printer
  always wraps values in `"` without escaping, so `font-family='"Helvetica Neue", Arial'`
  prints as invalid markup. Suspected mrml printer bug.

## Not covered here

- Comment as a child of `mj-carousel` parses, but rendering fails with
  `unknown fragment radio` (render error on a valid document). mrml bug. The
  harness has no render-error case type, so there is no case for it.
- Multiple `<mjml>` roots are rejected (see `errors/syntax-second-root`), which
  contradicts README D16.

## Update (verification)

- (Superseded by the update below: the carousel-comment render failure and the
  `attribute-value-with-quotes` round-trip exception are gone.)
- README D16 is corrected: a second root is a `syntax` error.

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). In the patched reference:

- `namespaced-element-in-body` keeps the prefix (`<o:p>`), and a prefixed `mj-*`
  element in a column is a raw node, not the component
  (`namespaced-mj-element-in-body`) (B11).
- A void end tag with no open void element no longer ends the document: a stray
  `</br>` is read as `<br>` (`stray-close-br`, renamed from
  `errors/syntax-stray-close-br`; `stray-close-br-in-column`), any other is dropped
  (`stray-close-img-dropped`) (B4). Text, a second root or a close tag after the
  root are still `syntax` errors.
- `attribute-value-with-quotes`: the rendered `style` writes `"` as `&quot;` and the
  dense print round-trips (B3). New `css-class-with-double-quote` for `class`.
- The mj-carousel comment case under "Not covered here" now renders (B1); see
  `interactive/mj-carousel/comment-child`.
- `mismatched-close-tag` was README deviation D28 (tokenizer design). It is now
  an error (B18), in `errors/`.
