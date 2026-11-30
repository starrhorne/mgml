# content/ notes (WP3)

Area layout: `mj-text/`, `mj-button/`, `mj-image/`, `mj-divider/`, `mj-spacer/`,
`mj-table/`, `mj-raw/` (attributes and content of each component), `placement/`
(each component in mj-hero and in an mj-group column), `fonts/` (font-family
imports).

## Suspected mrml bugs

- `fonts/quoted-double`: `font-family='"Roboto", Arial'` is copied verbatim into
  `style="font-family:"Roboto", Arial;..."`. The `"` is not escaped, so the
  rendered HTML attribute is broken. Its `print.dense` round trip is also false:
  the printer writes `&quot;`, the parser keeps entities in attribute values as
  they are, so a reparse sees `&quot;Roboto&quot;`.
- (`mj-raw/stray-br-close` is now opaque text, B19; the note below is about
  stock mrml.)
- `mj-text/stray-br-close`, `mj-raw/stray-br-close`: a void end tag
  such as `</br>` is accepted only right after its start tag (`<br></br>`, see
  `mj-text/void-end-tag-after-start` and upstream issue-697). After text or after
  another element (`a</br>b`, `<p></br>b</p>`, `<i></i></br>`) parsing fails with
  `syntax` ("unknown token" at the end of the input), although
  `parse_raw_children` has a branch meant to read any stray `</br>` as `<br>`.
- `mj-image/attr-border-left`: `border-left` is not emitted as a style, but
  `get_border_left` still subtracts it from the box width (548 instead of 550).
  The img styles are read from attributes named `left`/`right`/`top`/`bottom`
  (`mj-image/attr-border-sides`). As far as I remember, mjml's mj-image has
  the same `getAttribute('left')` code, so the styling part may be inherited.
- `mj-divider/mj-attributes-align`: the `<p>` margin and the outlook table `align`
  use `raw_attribute("align")`, so an align set through mj-attributes/mj-class
  only reaches the column td `align` attribute (`left`), while the divider stays
  centered (`margin:0px auto`, `align="center"`).
- `mj-button/attr-rel-without-href`: `rel` (and `name`) are emitted on the `<p>`
  used when there is no href. `target` is dropped in that case.

## Differences from mjml

- `mj-button/attr-title`: mjml renders `title` on the button link; mrml ignores it.
- `mj-image/attr-sizes`: mjml renders `sizes` on the img; mrml ignores it.
- `mj-image/attr-full-width-false`: any `full-width` value (even `"false"`) enables
  full width, since mrml only checks that the attribute exists.
- `mj-image/attr-fluid-on-mobile-invalid`: only a Rust-parsable bool `true` enables
  fluid-on-mobile; `yes` is false.
- `mj-image/attr-height-percent`: the img `height` attribute is the number without
  the unit (`50` for `50%`); `auto` and other unparsable values give `auto`.
- `mj-divider/attr-width-raw-number`: unitless `width="300"` goes verbatim into the
  `<p>` style (`width:300`) while the outlook width falls back to the container
  width minus padding. `width="auto"` falls back to 100%.
- `fonts/raw-font-style-ignored`: mjml scans the generated HTML for
  `font-family:` declarations, so fonts used in mj-raw or inline HTML styles get
  imported. mrml only imports fonts named in the `font-family` attribute of
  mj-text, mj-button, mj-table (and accordion), after mj-attributes resolution.
- `fonts/case-sensitive`: names match the font map case-sensitively (`lato` is not
  imported). Quoted names are unquoted; a quoted name with a comma is one name
  (`fonts/quoted-with-comma`). Empty entries are skipped (`fonts/empty-entries`).
- Import order is first use in render order, deduplicated (`fonts/multiple-order`).
- `fonts/empty-value`: `font-family=""` renders `font-family:;` and imports nothing.
- `mj-button/attr-width-inner-padding-left`: `inner-padding-left/right` only feed
  the content width calc; they are not rendered as styles.
- `mj-button/attr-width-invalid-inner-padding`: an unparsable `inner-padding`
  (double space) counts as 0 in the width calc but is still copied into styles.

## Other observations

- Every mj-image adds the `mj-full-width-mobile` media-query block to the head,
  even without fluid-on-mobile.
- The column/hero td of mj-button carries a non-standard `vertical-align="middle"`
  attribute (button default). Hero child tds also carry a `background` attribute
  from `container-background-color` (`placement/hero-css-class-and-background`).
- mj-raw in a column or hero renders directly inside `<tbody>`, not wrapped in a
  `<tr><td>`.
- `mj-raw/with-attribute`: attributes on mj-raw are dropped with an
  `unexpected-attribute` warning.
- `mj-button/mj-text-child`: mj-button children are body children, so an mj-text
  is rendered as a component (a div inside the `<p>`). Inside mj-text, `<mj-divider>`
  is raw HTML (`mj-text/mj-divider-inside`).

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). The findings above describe stock mrml;
in the patched reference:

- `fonts/quoted-double`: the `"` is written as `&quot;` in the rendered `style`, and
  the dense print round-trips (B3). New `fonts/quoted-entity`: a family written
  with `&quot;` is matched like one written with `"`.
- `mj-text/stray-br-close`, `mj-raw/stray-br-close` (renamed from `*-error`) are ok
  cases: a stray `</br>` is read as `<br>` (B4).
- mj-image renders `border-left`/`-right`/`-top`/`-bottom` and ignores `left` etc.
  (B5): `mj-image/attr-border-left`, `mj-image/attr-border-sides` (renamed from
  `-quirk`, now using the `border-*` attributes), `mj-image/attr-left-unknown-ignored`.
  If MJML really has the same `getAttribute('left')` code, this is a fix beyond MJML.
- mj-divider uses the resolved `align` everywhere (B6): `mj-divider/mj-attributes-align`,
  `mj-divider/mj-class-align`.
- `mj-button/attr-rel-without-href` is unchanged: MJML does the same, so it is
  README deviation D25, not a bug.
