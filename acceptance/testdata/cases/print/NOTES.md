# print/ notes (WP8)

## Printer behaviour pinned by these cases

- Attribute values are always double-quoted. A `"` inside a value becomes
  `&quot;`; nothing else is escaped, and entities written in the source are kept
  as written (`attr-single-quoted-with-double-quote`, `attr-special-chars`,
  `attr-entity-quot`). A newline in a value is printed raw (`attr-newline-in-value`).
- Valueless attributes are kept valueless (`attr-without-value`,
  `attr-without-value-mj`).
- Void html elements always print as `<br />` (`void-elements-in-raw`). An empty
  non-void html element prints as `<span></span>`, even if self-closed in the
  source. An empty `mj-*` element prints self-closed (`empty-elements`).
- `<mjml>` attributes always print in the order dir, lang, owa
  (`mjml-attributes-order`). Other attributes keep their source order.
- The pretty printer puts every text node and inline element on its own line,
  which changes whitespace inside `mj-text`/`mj-button` (`text-mixed-inline`). Only
  the dense output can round-trip.
- `mj-style` content is split on `\n`, each line is trimmed, and the lines are
  joined without a separator in dense mode. Pretty mode puts each on its own
  indented line, including blank lines that are only indentation (trailing
  spaces).
- In pretty mode, `mj-preview` text stays inline, but a comment child is printed
  with indent and newline in the middle of the text (`mj-preview-with-comment`).
- `mj-include` prints as `<mj-include path=... [type=...] />` and never prints the
  loaded content (`include-body`, `include-head-css`, `include-body-html`).

## Parser behaviour seen through the printer

- A comment directly under `<mjml>` (before `mj-head`) is dropped without a
  warning (`comments-everywhere`).
- A whitespace-only text node is kept when it has no newline
  (`whitespace-between-elements`: `"      "` and `"\t"` become text children of
  mj-section/mj-column) and dropped when it has one.
- **Deviation from MJML:** mrml parses the html inside a downlevel-hidden
  conditional comment as real elements, with only `<!--[if mso]>` and
  `<![endif]-->` as raw strings (`conditional-comment-self-contained`). The common
  MJML pattern of opening `<table><tr><td>` in one `mj-raw` and closing it in a
  later one (`conditional-comments`) works because mj-raw content is opaque
  text, as in mjml (B19); it prints as written. Stock mrml nested the following
  `mj-section` and the second `mj-raw` inside the unclosed `<table>/<tr>`. In
  mj-text and the other ending tags the HTML is still parsed as elements.
- `--` inside a comment is a hard `syntax` error in mrml ("'--' is not allowed in
  comments"). HTML and mjml accept it.

## print_dense round-trip false (MJML input)

- `mj-style-multiline`: in stock mrml the dense form `.a {color: red;}` re-renders
  with different CSS text.
- `mj-style-newline-between-tokens` (formerly `mj-style-newline-joins-tokens`): in
  stock mrml `.a\n.b {...}` prints densely as `.a.b {...}`, which changes the
  selector's meaning.

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). In the patched reference the dense
print writes mj-style content verbatim (B14), so `mj-style-multiline` and
`mj-style-newline-between-tokens` round-trip; the pretty print still trims and
re-indents each line. mj-include children are still not printed (README D14).
