# syntax/ notes (WP6)

Parser edge cases that mrml accepts. Rejected inputs live in `errors/`.

## Surprising mrml behaviour

- `mismatched-close-tag`: close-tag names are never checked. `<mj-text>x</mj-button>`
  parses as if `</mj-text>` had been written. mjml would reject or repair this.
- `namespaced-element-in-body`: a prefixed element directly in a body container
  (`<o:p>`) becomes a node named `p`; the prefix is lost. In `mj-raw`/`mj-text`
  content (`namespaced-element-in-mj-raw`), nested nodes keep the qualified name
  `o:p`. Suspected mrml bug (body nodes use the local name, raw nodes the qualified name).
- `void-close-br`, `void-open-close-br-in-body`: `</br>` becomes a second `<br>`, so
  `<br></br>` yields two `br` nodes. A stray `</br>` with no `<br>` before it is a
  tokenizer error (`errors/syntax-stray-close-br`), because htmlparser counts depth
  and treats the document as closed early. `void-close-other-dropped`: `<img></img>`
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

- The carousel-comment render failure is now pinned by `render-error` cases:
  `interactive/mj-carousel/comment-render-error`,
  `interactive/mj-carousel/comment-thumbnails-hidden-render-error`,
  `json/body/carousel-comment-render-error` (README B1).
- `syntax/attribute-value-with-quotes`: the printer does escape `"` as `&quot;`;
  the round trip fails because the parser does not decode it (README B3).
- README D16 is corrected: a second root is a `syntax` error.
