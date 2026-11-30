# errors/ notes (WP6)

Every reachable error kind at root origin. Include-load, unsupported-include and
JSON errors belong to `include/` and `json/`.

## Kinds

- `invalid-format`: not reachable. `Error::InvalidFormat` is declared but never
  constructed in mrml-core at this commit (grep finds only the enum and
  `adjust_positions`).
- `size-limit`: not tested (needs a 4 GiB input).
- `syntax` (htmlparser errors) has no span. Several inputs you might expect to be
  `unexpected-token` are `syntax`: text before the root (`syntax-text-before-root`),
  text after it (`syntax-text-after-root`), a second root (`syntax-second-root`),
  an extra close tag (`syntax-extra-close-tag`).
- `unexpected-eof`: `<mjml` (input ends inside the start tag) is `unexpected-eof`, not
  `syntax` (`unexpected-eof-in-root-start-tag`). An unterminated attribute value
  inside a tag is `syntax` (`syntax-unterminated-attribute`).

## Surprising mrml behaviour / deviations from mjml

- `syntax-second-root`: a second `<mjml>` root is a tokenizer error. README D16
  says multiple roots are accepted with the first winning; that is wrong for this
  build (`mrml::parse` via htmlparser).
- The former `unexpected-eof-unbalanced-html-in-mj-raw` (the mjml pattern
  `<mj-raw><!--[if mso]><table><tr><td><![endif]--></mj-raw>`) is now the ok
  case `content/mj-raw/unbalanced-html-opaque`: mj-raw content is opaque (B19).
  Stock mrml did not compare close-tag names, so the open tags consumed the
  following close tags and the stream ended (`unexpected-eof`).
- `unexpected-token-mismatched-close-tag`, `unexpected-token-close-tag-prefix`:
  a close tag must name the innermost open element (B18). These were accepted
  or gave `unexpected-eof` before B18. The former
  `unexpected-token-unclosed-html-in-mj-text` is now the ok case
  `content/mj-text/unclosed-html-opaque`: mj-text content is opaque (B26).
- `unexpected-token-conditional-comment-in-body` / `-in-column` / `-in-head`:
  conditional comments are only accepted inside `mj-raw` and ending-tag content
  (mj-text, mj-button content, etc.), not directly in containers.
- `unexpected-token-cdata`, `unexpected-token-doctype`,
  `unexpected-token-xml-declaration`, `unexpected-token-processing-instruction`:
  these token types are always rejected. mjml tolerates an XML declaration and a
  doctype.
- `unexpected-token-second-attribute-on-mj-title` / `-on-mj-head`: elements that
  take no attributes (`mj-head`, `mj-title`, `mj-preview`, `mj-raw`, `mj-attributes`)
  warn about the first attribute only; a second attribute is a hard error whose span
  is that attribute. Suspected mrml bug (`parse_attributes_empty` reads one attribute).
- `unexpected-token-comment-in-mj-attributes`, `-comment-in-mj-title`,
  `-comment-in-mj-accordion-element`: comments are rejected in these elements, while
  most other containers accept them.
- `unexpected-token-text-in-mj-image` / `-in-mj-divider`: childless components with
  content are errors (span = the first child token).
- `syntax-lt-in-text`: an unescaped `<` in text is a tokenizer error (htmlparser is
  XML-like); a bare `&` is accepted (`syntax/bare-ampersand-in-text`).
- `syntax-double-dash-in-comment`: `--` inside a comment is rejected.
- `missing-attribute-include-path-without-value`, `missing-attribute-mj-class-name-without-value`:
  a valueless `path`/`name` counts as missing. For mj-include the valueless `path`
  also produces an unexpected-attribute warning first (not observable on error).
- `invalid-attribute-include-type-case`: `type="MJML"` is invalid (case sensitive).
  The span is the attribute value, not the tag.
- `depth-limit-in-html` (formerly `depth-limit-in-mj-text`): the 64-level limit
  also applies to HTML elements in a column. HTML in mj-raw, mj-text and the
  other ending tags is opaque text and does not count (B19, B26,
  `content/mj-raw/deep-html-not-counted`, `content/mj-text/deep-html-not-counted`).
  `syntax-lt-in-text`, `unexpected-token-cdata`,
  `unexpected-token-processing-instruction`, `unexpected-token-close-tag-prefix`
  and `syntax-malformed-conditional-comment` put their input in an HTML element
  in mj-column for the same reason (they used mj-text before B26).

## Spans

Unexpected-element and missing-attribute errors point at the element start
including `<` (`<mj-text`, `<mj-include`; B24, stock mrml used the tag name),
unexpected-token errors at the offending token (text run, comment, attribute,
close tag, or element start including `<`).

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). In the patched reference:

- `unexpected-token-second-attribute-on-mj-title` / `-on-mj-head` are gone: every
  attribute on an attribute-less element is a warning (B12). They are now
  `warnings/unexpected-attribute-mj-title-several` and
  `warnings/unexpected-attribute-mj-head-several`.
- `syntax-stray-close-br` is gone: a stray `</br>` is read as `<br>` (B4). It is now
  `syntax/stray-close-br`.
