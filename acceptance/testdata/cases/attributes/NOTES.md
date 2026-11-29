# attributes/ notes (WP5)

## Precedence (verified)
mrml resolves an attribute in this order (`prelude/render/mod.rs`,
`Render::attribute`), first hit wins:

1. inline attribute on the element (an attribute written without a value does
   not count: `precedence/inline-no-value`; an empty value does count and is
   emitted as `color:;`: `precedence/inline-empty-value`)
2. values propagated by the parent component ("extra" attributes: mj-social ->
   mj-social-element, mj-accordion -> element -> title/text, mj-carousel -> image,
   mj-navbar base-url -> link)
3. mj-class, classes in the order listed on the element (first class that defines
   the key wins: `mj-class/multiple-first-wins`)
4. per-tag defaults (`<mj-text .../>` inside mj-attributes)
5. `mj-all`
6. component default

Declaration order between levels does not matter (`precedence/class-over-element-order`,
`precedence/element-over-all`). Within one level, later definitions override
earlier ones key by key and merge otherwise, also across several mj-attributes
blocks (`element/multiple-blocks`, `element/later-overrides-earlier`,
`mj-class/redefined-merges`, `mj-all/duplicate-later-wins`).
Matrix: `precedence/matrix`.

## Consequences / deviations from mjml
- Parent propagation beats mj-class and per-tag defaults on the child, and the
  parent propagates its own *defaults* too. mj-social always passes color
  `#333333`, font-family, font-size `13px`, line-height `22px`, border-radius `3px`,
  text-decoration and icon-size... so `<mj-social-element color>` in mj-attributes
  or in an mj-class on the element has no effect (`element/mj-social-element`,
  `mj-class/on-social-element`, `precedence/parent-extra-over-class`). Keys the
  parent does not propagate (e.g. background-color) do work. Same for accordion
  font-family: an mj-class font-family on mj-accordion-title loses to the
  accordion default (`mj-class/on-accordion-child`). In mjml the child's own
  attributes (including mj-class / mj-attributes) override what the parent
  passes; suspected deviation.
- `mj-body` has no tag name for lookups: per-tag `<mj-body .../>` defaults are
  ignored (`element/mj-body-ignored`), but `mj-all` and `mj-class` do apply to
  mj-body (`mj-all/background-color` paints body, content div, section and column;
  `mj-class/on-body`).
- `mj-all` reaches everything, including containers: `mj-all padding` changes
  section padding and makes the column render with its padded inner table
  (`mj-all/padding`); `mj-all css-class` lands on body, section, column and text
  (`mj-all/css-class`).
- css-class from mj-class is replaced, not merged, by an inline css-class
  (`mj-class/css-class`). mjml concatenates mj-class css-class with the element's
  css-class; deviation.
- Extra spaces in `mj-class="  a   b "` are harmless (`mj-class/extra-whitespace`).
- `mj-class` with child elements (mjml's nested per-class child defaults) is not
  supported: whitespace/children inside mj-class give `unexpected-token`
  (`mj-class/with-children-error`, error case).
- Unknown names inside mj-attributes (`<mj-unknown/>`, `<p/>`) are accepted as
  per-tag entries and unused; raw HTML nodes in the body never receive them
  (`element/unknown-tag`, `element/raw-html-node`).
- An mj-all attribute without a value is dropped (`mj-all/no-value`).
