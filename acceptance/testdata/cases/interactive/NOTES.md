# interactive/ notes (WP4)

Components: mj-accordion (+element, +title, +text), mj-carousel (+image),
mj-navbar (+link), mj-social (+element). Parse error cases for these components
(unknown child, text child, comment in mj-accordion-element, element in
mj-accordion-title) are in `errors/` (WP6), so they are not repeated here.

## Suspected mrml bugs

- **A comment inside mj-carousel makes rendering fail.** `<mj-carousel><!-- c --><mj-carousel-image .../></mj-carousel>`
  parses fine (mrml's own parser test `with_all_children` accepts it), but render
  returns `Error::UnknownFragment("radio")`. `mj_carousel/render.rs` calls
  `render_fragment("radio")` and `render_fragment("thumbnail")` on every child, and the
  comment renderer only knows `"main"`. `disable_comments` does not help, because the
  comment is still in the children. The corpus cannot express a render error for an
  ok case, so there is no case for this. It contradicts "Rendering never fails for
  valid documents in this build" in the README.
- Comments are also counted as carousel children: the thumbnail width divides by
  `children.len()`, and the generated CSS uses the comment count. You can only see
  this in combination with the render error above.
- `mj-carousel-image tb-width` adds `width` to the thumbnail `<a>` twice:
  `...;width:40px;width:110px;` (`mj-carousel-image/attr-tb-width`). The image's own
  `tb-width` comes first, then the computed thumbnail width. mj-carousel does not pass
  its `tb-width` down. It only uses it for the computed width
  (`mj-carousel/attr-tb-width`).

## Deviations from MJML

- **Fonts are registered only by some components.** MJML scans the rendered HTML for
  every default font name used in a `font-family`. mrml imports a font only when a
  component calls `add_font_families`: mj-accordion, mj-accordion-title,
  mj-accordion-text, mj-navbar-link and mj-social do this. mj-social-element and the
  mj-navbar `ico-font-family` do not.
  - `mj-social-element/attr-font-family` (`Roboto`) only imports Ubuntu, which comes
    from mj-social's default.
  - `mj-navbar/hamburger-ico-font-family` (`Roboto`) only imports Ubuntu, which comes
    from the link default.
- **mj-accordion-element label font-family**: mrml uses `raw_attribute("font-family")`,
  so only a font-family written on the element itself reaches the
  `<label class="mj-accordion-element">` style. The accordion-level font-family is
  passed to title and text, but not to the label (`mj-accordion/attr-font-family` vs
  `mj-accordion-element/attr-font-family`). mjml uses the resolved attribute.
- **mj-social defaults suppress mj-attributes on mj-social-element.** mj-social passes
  `color`, `font-family`, `font-size`, `line-height`, `text-decoration`,
  `border-radius` and `icon-size` down as "extra" attributes, including its own
  defaults. Extra attributes rank above mj-class, mj-attributes and mj-all, so
  `<mj-attributes><mj-social-element color=.../>` never applies when the element is
  inside an mj-social. Attributes that mj-social does not pass (`background-color`) do
  apply. See `mj-social/inherit-mj-attributes`. The same holds for mj-accordion
  defaults such as border, font-family and icon-*, which override mj-attributes for
  the title and text. mj-carousel defaults (`border-radius`, `tb-border`,
  `tb-border-radius`) override mj-attributes for the images. Inline attributes on the
  child always win.

## Other observed behaviour (consistent with MJML, but worth knowing)

- Generated ids come from one per-render counter shared by carousels and navbars.
  A navbar takes an id even without `hamburger`
  (`mj-navbar/two-navbars-plain`: the following carousel gets `00000002`).
  See also `mj-carousel/carousel-and-navbar` and `mj-carousel/two-carousels`.
- Header styles are deduplicated: two navbars or two accordions emit their shared
  style block once (`mj-navbar/two-navbars`, `mj-accordion/two-accordions`). Each
  carousel's style is id-specific, so each one adds its own block.
- The navbar media query uses `breakpoint - 1px` (`320px` gives `max-width:319px`, in
  `mj-navbar/hamburger-breakpoint`). The navbar style is emitted even without
  hamburger.
- `hamburger` must be exactly `hamburger`. Any other value means no menu. Without
  hamburger the `ico-*` attributes are ignored.
- `icon-position`: anything other than `right` renders the icons first. `mode` on
  mj-social: anything other than `horizontal` renders vertically. `thumbnails`:
  anything other than `visible` hides the thumbnails.
- `base-url` is concatenated to `href` as is, even when the href is absolute
  (`https://example.comhttps://other.com/p`). Links without href get no href.
- `-noshare` is accepted for every network, even those without a share url
  (`github-noshare`). Unknown names get no icon src and no background. Share urls
  substitute `[[URL]]` with the raw href. Nothing is URL-encoded, and the `&amp;`
  entity stays as written in the source (`mj-social-element/href-with-query`).
- In horizontal mode an mj-social comment child is wrapped in the same per-element
  `<td>`/`<table>` as an element. With `disable_comments` the empty wrapper remains
  (`mj-social/comment-child`).
- mj-accordion-element: a missing title or text is rendered from an empty default
  element. Children are always rendered title first, whatever the source order. A
  second `mj-accordion-title` replaces the first.
- `icon-size="50%"` on mj-social gives `width:50%` styles and `width="50"` on the img.
- The thumbnail width is `min(container / count, 110px)` in f32 (`85.71429px` for 7
  images in 600px).

## Update (verification)

- (Superseded by the update below: the carousel-comment render failure was briefly
  pinned by `render-error` cases; the reference now fixes it.)

## Update (reference patched)

The goldens now come from mrml plus the patches in `tools/goldengen/patches/`
(README "mrml bugs fixed in the reference"). The two carousel findings above describe
stock mrml; in the patched reference:

- A comment in mj-carousel renders in place inside `div.mj-carousel-images` (dropped
  with `disable_comments`) and is not counted as an image anywhere: radios,
  thumbnails, controls, thumbnail width and generated CSS (B1). Cases:
  `mj-carousel/comment-child`, `mj-carousel/comment-child-thumbnails-hidden`,
  `mj-carousel/comment-only` (no image: no carousel CSS),
  `mj-carousel/comment-first-three-images`, `json/body/carousel-comment`.
- `mj-carousel-image/attr-tb-width`: one `width` in the thumbnail link style; the
  image's own px `tb-width` sets its thumbnail width and the thumbnail img `width`
  attribute (B10). A non-px `tb-width` on an image is ignored.
