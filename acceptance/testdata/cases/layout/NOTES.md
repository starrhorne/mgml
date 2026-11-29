# layout/ notes (WP2)

Case inputs are generated; the goldens come from mrml via goldengen. Case ids
below are relative to `layout/`.

## Suspected mrml bugs and deviations from MJML

- **mj-hero `mode="fluid-height"` is not recognised.** mrml switches to fluid
  mode only for `mode="fluid"` (`render_mode` checks `inner.eq("fluid")`). The
  documented MJML value `fluid-height` renders as fixed-height
  (`hero/attr-mode-fluid-height`). Fluid output only appears with `mode="fluid"`.
- **mj-hero fluid `padding-bottom` has no unit.** The ratio is emitted as a bare
  number, e.g. `padding-bottom:66.666664;`. MJML emits
  `66.66...%`. The ratio ignores units, so a percent background-height still gives
  a number (`hero/attr-mode-fluid-percent-height`: `8.333333`). The fluid spacer
  cells are written as self-closing `<td ... />`.
- **mj-hero `align` is written as a `width` attribute** on the
  `div.mj-hero-content` (`<div width="left" ...>`), as well as `float:left` in
  its style and `align` on the outer div and outlook table
  (`hero/attr-align-*`). MJML puts `align` on that div.
- **mj-hero children get the full hero width.** Hero padding is not subtracted
  from the width passed to children: an image in a hero with `padding="10px 50px"`
  gets `width="550"` (600 - 2x25 image padding), not 450
  (`hero/image-child-with-padding`). The outlook inner table does subtract it.
- **mj-hero fixed-height** uses `height - vertical padding`. The default height
  is `0px`, so the default hero renders `height="0"` / `height:0px`
  (`hero/default`). A unitless `height="300"` does not parse and also gives 0
  (`hero/attr-height-unitless`); `hero/attr-mode-unknown` falls back to fixed.
- **Column `inner-border` with a style does not reduce the width.**
  `get_inner_border_left/right` parse `inner-border` as a pixel spacing, so
  `"4px solid red"` fails to parse and counts as 0 (`column/attr-inner-border`:
  image width 530, the same as with no inner border). Only bare px values reduce the
  width (`column/attr-inner-border-px-only` 522, `column/attr-inner-border-left-px-only`
  524). The `inner-border-*` side attributes behave the same way. MJML parses
  the border width out of the shorthand.
- **Border keywords** (`border="thin solid red"`) count as 0 width
  (`section/attr-border-non-px`). Percent padding counts as 0
  (`section/attr-padding-percent`).
- **Unparseable mj-body width.** `width="640"`, `"100%"` and `"wide"` do not
  parse as Pixel, so the container width becomes None: no `width`/`max-width` on
  section tables/divs, column outlook tds get `width:100%`, and columns stay
  `mj-column-per-50` (`body/attr-width-unitless`, `-percent`, `-invalid`).
- **Unitless column width** `width="200"` parses as `Size::Raw`: class
  `mj-column-px-200`, outlook td `width:200;` and media query
  `width:200 !important; max-width:200;` with no unit (`column/attr-width-unitless`).
- **float32 arithmetic (D13):** 601px / 3 columns gives class
  `mj-column-per-33-333332` and td `width:200.33331px`
  (`body/attr-width-fractional-601px-3-cols`); 613px / 7 gives `87.57143px`. VML
  fill positions such as `0.29999998, 0.7` and `-0.19999999, 0.19999999`
  (`section/attr-background-position-percent-*`).
- **full-width is enabled by presence:** `full-width="false"` still renders the
  full-width layout (`section/attr-full-width-any-value`).

## Other behaviour worth knowing (consistent with mjml or harmless)

- With the default `background-size` (`auto`), the VML fill is always
  `position="0.5, 0" origin="0.5, 0"`, whatever the position, so the position
  cases that exercise the VML math also set `cover` or `contain`. CSS background
  position parsing ("top left" -> "left top", single keyword -> other axis
  `center`, empty -> `center top`) shows in the `background` shorthand.
- `background-repeat` / `-position` without `background-url` are ignored. The
  section then renders `background:<color>;background-color:<color>`.
- VML `type` is `frame` only for `no-repeat` with a size other than `auto`.
  `aspect` is `atleast` for cover, `atmost` for contain and for a single size
  value (`100px`, `50%`), and absent for two values. `size` replaces spaces with commas.
- A raw HTML node (`<p>`) inside a section is **not** raw for width
  calculation: it counts as a sibling, so a single column becomes
  `mj-column-per-50` (`section/raw-node-sibling`). `mj-raw` and comments are not
  counted (`section/mj-raw-sibling`, `column/comment-siblings`).
- Every container accepts any body child: column/group directly in body, text
  directly in body or section, section in section, column in column, wrapper in
  wrapper, hero in section/wrapper, all render without warnings.
- `mj-group background-color="none"` is kept in the div style but dropped from
  the outlook `bgcolor` (`group/attr-background-color-none`).
- Wrapper child outlook tds get `width="600px"` (the wrapper's container width,
  with a unit) regardless of wrapper padding (`wrapper/attr-padding`).
- Section `text-padding` has a default but is never rendered
  (`section/attr-text-padding`).

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). The hero and inner-border findings
above describe stock mrml; in the patched reference (B8, B9):

- `mode="fluid-height"` selects the fluid layout (`hero/attr-mode-fluid-height`);
  `mode="fluid"` is not an MJML value and renders fixed, like any unknown mode
  (`hero/attr-mode-fluid-unrecognised`, renamed from `hero/attr-mode-fluid`). The
  other `hero/attr-mode-fluid-*` cases now use `fluid-height`.
- The fluid `padding-bottom` is a whole percent, rounded as MJML does (`67%`,
  `hero/attr-mode-fluid-height`; `8%` in `hero/attr-mode-fluid-percent-height`).
- `div.mj-hero-content` gets `align`, no longer `width` (`hero/attr-align-*`).
- Children get the hero width minus its horizontal padding: 450 in
  `hero/image-child-with-padding` and `content/placement/hero-image-width`.
- The default height stays `0px` (`hero/default`): MJML has the same default, README
  deviation D26.
- Column `inner-border` and `inner-border-left`/`-right` with a style reduce the
  width by their border width (`column/attr-inner-border`: 522;
  `column/attr-inner-border-left-styled-image`: 521). The `-left`/`-right` cases
  without a width-sensitive child are unchanged.
