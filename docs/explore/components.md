# Component-by-component port notes (mrml-core, patched) for the Go port


All paths are relative to `SRC = tools/goldengen/vendor/mrml/packages/mrml-core/src`. Line refs are `file:line`. "RC" = `prelude/render/mod.rs`.

Contents:
- 0. Cross-cutting mechanics
- 1. Shared-code map
- 2. Header and media-query contributions, fonts
- 3. Components
- 4. Social network table
- 5. Effort table
- 6. Quirks and traps

---------------------------------------------------------------------

## 0. Cross-cutting mechanics every component port needs

### 0.1 Struct shape
Every element is `Component<PhantomData<XTag>, Attributes, Children>` (`prelude/mod.rs:15`). It has a `tag` marker, `attributes` and `children`. The tag name is `pub const NAME` in each `mod.rs`, returned by `StaticTag::static_tag`. Attribute type per component:
- `AttributeMap = IndexMap<String, Option<String>>`. This is insertion-ordered. A valueless attribute is `None`. Duplicates keep the first value (B16/D7).
- `()` for mj-head, mj-title, mj-preview, mj-attributes, mj-raw and comment (attribute-less).
- Bespoke structs for mj-font, mj-breakpoint, mj-style, mj-include and mj-class.

Leaf components have `children = ()`: mj-image, mj-divider, mj-spacer, mj-carousel-image, mj-font, mj-breakpoint.

### 0.2 Attribute lookup (RC 150-190, `Render::attribute`)
Order, first hit wins:
1. `raw_attribute(key)`: the element's own attribute. A valueless attribute is NOT found.
2. `raw_extra_attribute(key)`: values pushed by the parent via `add_extra_attribute`. Only some components keep extras (see below).
3. mj-class: split `mj-class` on `' '`, trim each, take the first class that defines the key (`header.attribute_class`).
4. per-tag: `header.attribute_element(self.tag(), key)`.
5. mj-all (`attribute_all`).
6. `default_attribute(key)`, the per-component table.

Details that matter:
- Components WITHOUT `tag()` skip step 4. These are MjBody (`mj_body/render.rs`, no `tag()`) and MjIncludeBody. This is D20 "mj-body per-tag ignored".
- Node's `tag()` is its element name. So `<mj-attributes><div padding="3px"/></mj-attributes>` applies to raw `<div>` nodes when the column reads `renderer.attribute("padding")`. mj-all applies too. See the quirk list.
- Components WITH extras: MjColumn, MjAccordionElement, MjAccordionTitle, MjAccordionText, MjCarouselImage, MjNavbarLink, MjSocialElement. Each has `extra.attributes: Map<&str,&str>` and `add_extra_attribute` inserts, so the last insert per key wins.
- Others ignore `add_extra_attribute` (no-op default).

Helpers (RC):
- `attribute_as_pixel` parses with `Pixel::from_str`: needs the `px` suffix, or exactly `"0"`.
- `attribute_as_size`: `px` gives Pixel, `%` gives Percent, otherwise `parse::<f32>` gives `Size::Raw`, else None.
- `attribute_as_spacing`: split on a single `' '`, 1-4 px values, must all parse. Anything else gives None.
- `get_border_left/right`: border-left/right shorthand, else `border`. `Pixel::from_border` = first whitespace token parsed as px.
- `get_inner_border_*` (B9): `inner-border-left/right`, else `inner-border`, same parse.
- `get_padding_top/...`: `padding-top` as px, else spacing of `padding`. Horizontal and vertical sums use 0 for missing.
- `get_width` = `attribute_as_size("width")`, overridden by column/group/accordion/navbar/social/carousel.

### 0.3 Renderer fields
`Renderer{context, element, container_width: Option<Pixel>, siblings=1, raw_siblings=0, index=0, extra}` (RC 58-67).

Setters (`set_container_width`, `set_index`, `set_siblings`, `set_raw_siblings`) are no-ops unless the component overrides them. Overrides:

| Setter | Components that implement it |
|---|---|
| container_width | all content components, section, wrapper, hero, column, group, mj-raw, include, carousel, carousel-image |
| siblings / raw_siblings | column, group, hero, accordion, carousel, navbar, social |
| index | only carousel-image (also used for the thumbnail/radio index) |

Everything else relies on the trait defaults.

### 0.4 Raw-ness
`Renderable::is_raw` is true for exactly these:
- Comment, Text and MjRaw.
- A Node is NOT raw. ConditionalComment is not raw but only occurs inside mj-raw or raw children.
- MjIncludeBody is NOT raw, which is a quirk.

Parents render raw children directly. They wrap every non-raw child in the parent-specific td/tr.

### 0.5 Tag builder (`prelude/render/tag.rs`)
- Attributes are an insertion-ordered map. Re-adding a key keeps the original position and replaces the value. Then `class="a b"` (classes joined by space), then `style="k:v;k:v;"`.
- Styles are an ordered Vec with no dedupe. Each is `k:v;` with no space.
- `Tag::table()` is `<table>`. `table_borderless` adds `border="0" cellpadding="0" cellspacing="0"`. `table_presentation` adds that plus `role="presentation"`, in this order.
- `render_closed` appends ` />`. `render_text(v)` is open + raw v + close.
- Attribute values: `"` becomes `&quot;` (B3), nothing else is escaped (`prelude/mod.rs:write_attribute_value`).

### 0.6 Buffer literals (`prelude/render/buffer.rs:103-108`)
- `start_conditional_tag` = `<!--[if mso | IE]>`
- `start_mso_conditional_tag` = `<!--[if mso]>`
- `end_conditional_tag` = `<![endif]-->`
- `start_negation_conditional_tag` = `<!--[if !mso | IE]><!-->`
- `start_mso_negation_conditional_tag` = `<!--[if !mso]><!-->`
- `end_negation_conditional_tag` = `<!--<![endif]-->`

### 0.7 Numbers (D13)
- All sizes are `f32`. Display uses Rust shortest-round-trip float formatting: `33.333332%`, `200.33331px`, `550px`, `66.666664`. Do NOT use float64.
- Go: `strconv.FormatFloat(float64(f), 'f', -1, 32)` on a `float32`. Do all arithmetic in `float32` in the same order as the source.
- `Pixel` Display is `{v}px`. `Percent` is `{v}%`. `Size::Raw` prints a bare number.
- `Pixel::lower()` is `v<=1 ? 0 : v-1` (used for breakpoint-1).
- `f32::round` is half away from zero (hero).

### 0.8 Id generator
`RenderContext.generator.next_id()` returns an `AtomicU16` counter formatted `{:0>8}` (`00000000`, `00000001`...).
- It is shared by mj-navbar and mj-carousel.
- The id is taken at `Renderable::renderer()` time (mj_navbar:226, mj_carousel:523). That is pre-order document order as each parent builds the child renderer. It is NOT taken at `render()` time.
- Do not create a renderer twice for the same element, or ids shift.
- mj-section/wrapper/column/group/hero create each child renderer exactly once.

### 0.9 Output order
`Mjml::render` (`mjml/render.rs:12-47`) renders the body FIRST into a scratch buffer. That fills the `VariableHeader`: used fonts, media queries, styles. Only then does it write `<!doctype html><html lang dir xmlns xmlns:v xmlns:o>`, the head, the body, `</html>`.

`VariableHeader` (`prelude/render/header.rs:46`):
- `used_font_families`: insertion-ordered set.
- `media_queries`: `Map<classname, Size>`.
- `styles`: insertion-ordered set of strings, deduped by exact text.

### 0.10 How parents wrap children (the real "td" logic lives in the PARENT)
- mj-column (render.rs:221-252): each non-raw child gets `<tr><td style=...>`.
- mj-hero (render_children): same shape with some differences.
- mj-group (render_children): `<!--[if mso | IE]><td ...><![endif]-->`.
- mj-section: Outlook `<td>` per child inside conditionals.
- mj-wrapper: `<tr><td>` per child.
- Content components (text, image, button...) emit only their own markup. No container td.

---------------------------------------------------------------------

## 1. Shared code map (what to factor in Go)

1. **Section-like**: `mj_section/render.rs` defines two traits.
   - `WithMjSectionBackground` (16-213): the background helpers.
   - `SectionLikeRender` (215-540): `current_width`, `render_wrap`, `render_with_background`, `render_section`, `render_full_width`, `render_simple`, `render_wrapped_children`.
   - Implemented by MjSection (542-551) and MjWrapper (`mj_wrapper/render.rs:16-57`, which overrides only `render_wrapped_children`).
   - `WithMjSectionBackground` is also implemented for MjTable (`mj_table/render.rs:6`). It is unused there, an empty impl.
   - mj-hero does NOT use it. It has its own background logic.
2. **Column vs Group**: near-copies of `current_width`, `get_parsed_width`, `get_column_class`, `non_raw_siblings`. Port them once as shared helpers. The differences are in `set_style_root_div` and the td wrapping.
3. **Accordion family**: the `CHILDREN_ATTRIBUTES` const (10 keys) is duplicated in mj_accordion and mj_accordion_element. The accordion CSS `STYLE` is in `mj_accordion/render.rs:18-33`.
4. **Navbar** hamburger CSS: `mj_navbar/render.rs:125-140`.
5. **Carousel** CSS generator: `mj_carousel/render.rs:277-455`. `Style` helper (`helper/style.rs`):
   - Format is `"{selectors.join(\",\\n\")} {{ {content.join(\"\\n\")} }}"`.
   - It joins as `sel1,\nsel2 { c1\nc2 }`.
6. **Social network table**: `mj_social_element/network.rs`, reproduced in §4.
7. **Raw children** (`mj_raw/children.rs`): `MjRawChild = {ConditionalComment, Comment, Node<MjRawChild>, Text}`. It is the children type of mj-raw, mj-text, mj-navbar-link, mj-social-element and mj-accordion-text. Rendering goes through the Node/Comment/Text/ConditionalComment renderers.
8. **Font-family tokenizer** `parse_font_families` is in `prelude/render/header.rs:9-30` (render-core agent). Components only call `maybe_add_font_families(attribute("font-family"))`.
9. **Generic containers**:
   - Body-children parse is shared by body/section/column/group/wrapper/hero/button/table.
   - The enum is `MjBodyChild` (`mj_body/children.rs:28`). Its variants are Comment, MjAccordion, MjButton, MjCarousel, MjColumn, MjDivider, MjGroup, MjHero, MjInclude(MjIncludeBody), MjImage, MjNavbar, MjRaw, MjSection, MjSocial, MjSpacer, MjTable, MjText, MjWrapper, Node, Text.
   - There is NO mj-head element and no mj-social-element in it.

---------------------------------------------------------------------

## 2. Header contributions at a glance

| Component | Media query (class to size) | `header.add_style` | Fonts registered |
|---|---|---|---|
| mj-column | `mj-column-per-N` or `mj-column-px-N` | | none |
| mj-group | same class scheme | | none |
| mj-image | | `@media only screen and (max-width:{bp-1}) { table.mj-full-width-mobile {width:100% !important;} td.mj-full-width-mobile {width:auto !important;} }`, ALWAYS added, deduped (image:118-127) | none |
| mj-navbar | | hamburger CSS (always, even without hamburger; deduped) | none (ico-font-family is NOT imported) |
| mj-accordion | | accordion CSS `STYLE` | `font-family` |
| mj-accordion-title | | | its `font-family` |
| mj-accordion-text | | | its `font-family` |
| mj-carousel | | per-id generated CSS, only if image count > 0 | none |
| mj-text | | | `font-family` |
| mj-button | | | `font-family` |
| mj-table | | | `font-family` |
| mj-navbar-link | | | `font-family` |
| mj-social | | | `font-family` (always Some; default Ubuntu list) |
| mj-social-element | | | NONE (D19) |

- mj-accordion-element, mj-section, mj-wrapper, mj-hero, mj-divider, mj-spacer, mj-raw and the carousel image register no fonts.
- Media queries are rendered in the head sorted by classname (byte order, `a.0.cmp(b.0)`). They are emitted as two `<style>` blocks (`mj_head/render.rs:199-256`).
- The breakpoint is `Pixel` (default `480px`, or the last parseable px `mj-breakpoint`). Component CSS uses `lower()`. The head's media query uses it unmodified: `min-width:{bp}`.
- Fonts are rendered from `used_font_families` in first-use order. `mj-font` href is looked up first, then `RenderOptions.fonts`, else the family is silently dropped (`mj_head/render.rs:132-165`).

---------------------------------------------------------------------

## 3. Components

### 3.1 mj-text
- Files: `mj_text/mod.rs`, `render.rs` (123 lines, 104 non-test).
- Struct: `Component<MjTextTag, AttributeMap, Vec<MjRawChild>>`. NAME `mj-text`.
- Parse: generic, with `parse_raw_children` (`mj_raw/parse.rs:44`).
  - Allowed: comments, text, any HTML element (Node), conditional comments.
  - Stray void-close handling (B4): `</br>` becomes a `<br>` node. Any other stray void end tag is dropped.
  - Whitespace-only text starting with `\n` or `\r` is dropped by the tokenizer (`token.rs:318`). Other whitespace text is kept.
  - `mj-*` tags inside are plain Nodes. An unknown element is parsed recursively as a Node.
- Defaults:

| key | default |
|---|---|
| align | left |
| color | #000000 |
| font-family | Ubuntu, Helvetica, Arial, sans-serif |
| font-size | 13px |
| line-height | 1 |
| padding | 10px 25px |

- Attributes read: font-family, font-size, font-style, font-weight, letter-spacing, line-height, align, text-decoration, text-transform, color, height. Also container-background-color, padding*, vertical-align, css-class, via the column td.
- Render (render.rs:57-67):
  1. Register font-family.
  2. If `height` (own, class, tag, all, or default): `render_with_height`, else `render_content`.
  3. `render_content` is `<div style="font-family;font-size;font-style;font-weight;letter-spacing;line-height;text-align:{align};text-decoration;text-transform;color;height">` + children + `</div>`. Order is exactly as listed, each emitted only if present.
  4. `render_with_height`: `<!--[if mso | IE]><table role=presentation border=0 cellpadding=0 cellspacing=0><tr><td height="{h}" style="vertical-align:top;height:{h};"><![endif]-->` + content + `<!--[if mso | IE]></td></tr></table><![endif]-->`.
  5. In `render_with_height` the td has attribute `height` first, then the style. The tags (table, tr, td) are written with no tbody.
- Children rendering: each child renderer gets only context, no container width.
- No header contribution except fonts. There is no extras propagation.

### 3.2 mj-button
- Files: `mj_button/render.rs` (205, 177 non-test).
- Struct: `Component<MjButtonTag, AttributeMap, Vec<MjBodyChild>>` (NOTE: body children, not raw children). So `<mj-button><b>x</b></mj-button>` parses `b` as Node, and a nested `mj-text` would parse as a component and render without a container width. A conditional comment child is a parse error.
- Defaults (render.rs:93-112):

| key | default |
|---|---|
| align | center |
| background-color | #414141 |
| border | none |
| border-radius | 3px |
| color | #ffffff |
| font-family | Ubuntu, Helvetica, Arial, sans-serif |
| font-size | 13px |
| font-weight | normal |
| inner-padding | 10px 25px |
| line-height | 120% |
| padding | 10px 25px |
| target | _blank |
| text-decoration | none |
| text-transform | none |
| vertical-align | middle |

- Render (129-166):
  1. Register font-family.
  2. `table` (presentation) styles: `border-collapse:separate; width:{width}; line-height:100%`. Width is the `width` attribute, if present.
  3. `tbody`, `tr`, then `td` with attributes, in order: align="center", bgcolor (if background-color), role="presentation", valign (if vertical-align). Styles: border, border-bottom, border-left, border-radius, border-right, border-top, cursor:auto, font-style, height, mso-padding-alt:{inner-padding}, text-align, background.
  4. Link tag: `a` if `href` exists, else `p`. Attributes: href, rel, name, target (target only if href). Note: no `title` (D23).
  5. Link styles: display:inline-block, width (content_width), background, color, font-family, font-size, font-style, font-weight, letter-spacing, line-height, line-spacing, margin:0, text-decoration, text-transform, padding (= inner-padding), mso-padding-alt:0px, border-radius.
  6. `content_width` (6-28): `width` as px minus inner-padding-left/right (px), else inner-padding spacing left/right. So no unit in `width`, or a `%` width, gives None, and `inner-padding-left/right` only affect this width (D23).
  7. Children rendered via `child.renderer(ctx).render()`.
- D25: without `href` the tag is `p` and keeps rel and name, and drops target.
- Column td also reads: container-background-color, padding*, align, vertical-align (so `vertical-align="middle"` appears on the column td), css-class.

### 3.3 mj-image
- Files: `mj_image/render.rs` (220, 205 non-test). Struct: `Component<MjImageTag, AttributeMap, ()>`.
- Defaults (131-141):

| key | default |
|---|---|
| align | center |
| border | 0 |
| height | auto |
| padding | 10px 25px |
| target | _blank |
| font-size | 13px |

- Helpers:
  - `get_box_width` = container - border horizontal - padding horizontal.
  - `get_content_width`: `width` as px, clamped to the box width (min); else the box width. None if there is neither.
  - `is_full_width` = `attribute_exists("full-width")` (any value, even "false": D22).
  - `is_fluid_on_mobile` = `value.parse::<bool>()` ("true"/"false" only).
- Render (162-194):
  1. `header.add_style(render_style())` (always).
  2. Table (`table_presentation`): if full-width, styles `min-width:100%; max-width:100%; width:{content_width}`. Then `border-collapse:collapse; border-spacing:0px`. Class `mj-full-width-mobile` if fluid.
  3. `tbody`, `tr`.
  4. `td`: if not full-width, `width:{content_width}`. Class `mj-full-width-mobile` if fluid.
  5. If `href` exists: `<a href name rel target>img</a>` (attributes in that order, each only if present). Otherwise just the img.
- img attributes in order: alt, height (`size.value()` bare number, else "auto"; so `50%` becomes `50`, D23), src, srcset, title, width (content width value, bare), usemap. Then styles: border, border-left, border-right, border-top, border-bottom (B5: `border-*` attributes, not `left`/`right`), border-radius, display:block, outline:none, text-decoration:none, height, max-height, width:100%, then if full-width `min-width:100%; max-width:100%`, then font-size. `sizes` is ignored (D23).

### 3.4 mj-divider
- Files: `mj_divider/render.rs` (146, 134 non-test). Struct: `Component<MjDividerTag, AttributeMap, ()>`.
- Defaults:

| key | default |
|---|---|
| align | center |
| border-color | #000000 |
| border-style | solid |
| border-width | 4px |
| padding | 10px 25px |
| width | 100% |

- Render: `<p style="border-top:{style} {width} {color};font-size:1px;margin:{m};width:{width}"></p>` followed by the Outlook table.
  - Margin by `align`: `left` gives `0px`, `right` gives `0px 0px 0px auto`, anything else gives `0px auto`.
  - B6: align is read with `attribute()` everywhere, including the column td.
  - `p` is written via `render_text("")`.
- Outlook block, in conditionals:
  - `<!--[if mso | IE]><table align="{align or center}" border=0 cellpadding=0 cellspacing=0 role=presentation style="{same p style but width = outlook width}" width="{outlook width}"><tr><td style="height:0;line-height:0;">&nbsp;</td></tr></table><![endif]-->`.
  - The table's attribute order is: border, cellpadding, cellspacing, role, align, width. Its style is the same as the p minus the p's width, plus the outlook width.
  - `get_outlook_width`: None without a container width. `%` width gives `(container - padding horizontal) * pct/100`. `px` width gives that px. Other (Raw) gives `container - padding horizontal`.

### 3.5 mj-spacer
- Files: `mj_spacer/render.rs` (53). Struct: `Component<..., AttributeMap, ()>`. Default `height` = `20px`.
- Render: `<div style="height:{h};line-height:{h};">&#8202;</div>`. The text is the literal `&#8202;`.
- The column td reads container-background-color, padding*, align, vertical-align, css-class.

### 3.6 mj-table
- Files: `mj_table/render.rs` (105, 97 non-test). Struct: `Component<MjTableTag, AttributeMap, Vec<MjBodyChild>>`. `parse.rs` is a 1-line stub, so parsing is generic body-children.
- Defaults (31-46):

| key | default |
|---|---|
| align | left |
| border | none |
| cellpadding | 0 |
| cellspacing | 0 |
| color | #000000 |
| font-family | Ubuntu, Helvetica, Arial, sans-serif |
| font-size | 13px |
| line-height | 22px |
| padding | 10px 25px |
| table-layout | auto |
| width | 100% |

- Render (67-86):
  1. Register font-family.
  2. `<table border="0" cellpadding cellspacing role width style="...">`. Attribute order: border="0" (fixed first), cellpadding, cellspacing, role, width. Plain `table`, not table_presentation.
  3. Styles: color, font-family, font-size, line-height, table-layout, width, border, border-collapse:separate (only when `border` exists and is not `none`).
  4. Children rendered with `set_index(index)` only. No tbody is added; the author writes `<tr>` as raw nodes.
- `align` is only read through the column td.

### 3.7 mj-raw
- Files: `mj_raw/render.rs` (65, 58 non-test), `parse.rs` (161), `children.rs`. Struct: `Component<MjRawTag, (), Vec<MjRawChild>>`. Attributes are `()`, so ANY attribute gives an `unexpected-attribute` warning (B12).
- Parse: `parse_raw_children` (`parse.rs:44-98`). Node attributes are parsed with `parse_attributes_map`. A void element or `/>` has no children; otherwise recurse (depth is bounded by `enter_nested`).
  - Tokens accepted: Comment, ElementStart (becomes Node), Text, ElementClose, ConditionalCommentStart/End.
  - A void ElementClose is consumed (see B4 above). Any other close rewinds and returns the children.
  - Anything else gives `UnexpectedToken`.
- `is_raw` = true. Render (32-43): children rendered in order with index, siblings and raw_siblings set to the child count, and the container width passed through. No wrapper at all.
- `tag()` is `mj-raw`, but there is no `raw_attribute`, so nothing is ever looked up.
- Head variant: `MjHead::render_raw` renders mj-raw (and mj-raw inside head includes) at the end of `<head>` (`mj_head/render.rs:299-324`). Its index is a running counter across includes.

### 3.8 comment
- `comment/*` (render 31 non-test lines). Struct: `Component<CommentTag, (), String>`, tag name `"comment"`.
- Render: `<!--` + text + `-->`, and nothing at all if `RenderOptions.disable_comments`.
- `is_raw` = true. A comment in the head is never rendered (D21, only mj-raw is rendered in the head).

### 3.9 conditional_comment
- Struct: `ConditionalComment(String)` holding the whole span text, including `<!--[if mso]>` or `<![endif]-->` as written. `render` pushes `inner_str()` verbatim. `disable_comments` has no effect. It only occurs inside MjRawChild contexts. In the body, outside raw children, it is `UnexpectedToken`.

### 3.10 node
- `node/render.rs` (55 non-test lines). Struct: `Node<T> = Component<String, AttributeMap, Vec<T>>`. The tag string is the full (namespaced, B11) name, e.g. `o:p`.
- Render (23-52):
  1. `<tag`, then each attribute through `push_attribute(key, Option<value>)`. A `None` value prints as a bare attribute (` foo`). A `Some` value prints as ` key="value"` with `"` escaped as `&quot;`.
  2. Empty children: if the tag is a void element OR contains `:`, close as ` />`. Otherwise `></tag>`.
  3. Otherwise `>`, the children (each with `set_index`), then `</tag>`.
- `Node<MjRawChild>` and `Node<MjBodyChild>` use the same renderer; the child type differs only in the grammar.
- `is_raw` = false in the body. So a Node directly in a column gets the full `<tr><td ...>` wrapper.
- `is_void_element` list: area, base, br, col, embed, hr, img, input, link, meta, param, source, track, wbr (`prelude/mod.rs`).

### 3.11 text
- Struct `Text(String)`; render pushes `inner_str()` verbatim. `is_raw` = true. No escaping, no entity decoding.

### 3.12 mj-body
- Files: `mj_body/render.rs` (109), `parse.rs` (340, the body-children parser), `children.rs`.
- Struct: `Component<MjBodyTag, AttributeMap, Vec<MjBodyChild>>`. NAME `mj-body`.
- Parse: `parse_children` (parse.rs:`impl ParseChildren<Vec<MjBodyChild>>`). Tokens: Comment, Text, ElementStart, ElementClose. A void end tag becomes `<br>` or is dropped (B4). Anything else is `UnexpectedToken`.
  - A tag name selects the component by exact lowercase match (`MJ_ACCORDION`...). Anything else, including a prefixed name (B11, `o:p`), becomes `MjBodyChild::Node` with the prefix kept.
  - A namespaced `mj-*` is a raw Node, never the component.
  - There is no `mj-head`, `mj-column` restriction: any child kind is accepted anywhere here. Restrictions are by the rendering structure, not the parser.
- Default: only `width` = `600px`. No `tag()`, so mj-attributes `<mj-body>` is ignored. mj-all and mj-class apply.
- Render (`render`, 91-97):
  1. `<body style="word-spacing:normal;background-color:{bg}"` plus class from `css-class` (the class is added only if present).
  2. `render_preview`: if the header preview is `Some`, push the literal `<div style="display:none;font-size:1px;color:#ffffff;line-height:1px;max-height:0px;max-width:0px;opacity:0;overflow:hidden;">` + preview text + `</div>` (an empty preview still emits the div).
  3. The content div: `<div style="word-spacing:normal;background-color:..." aria-label="{title}" aria-roledescription="email" role="article" lang="{lang}" dir="{dir}">`. `aria-label` only if a title exists. The attribute order is: aria-label, aria-roledescription, role, lang, dir.
  4. Children: container width = `width` parsed as px (a unitless width gives None, so everything below loses its widths: D22). Each child gets set_container_width, set_index, set_raw_siblings, set_siblings(total children).
  5. `</div></body>`.
- body `width` lookup order: own attribute, extras, mj-class, mj-all (no per-tag), default `600px`.

### 3.13 mj-wrapper
- Files: `mj_wrapper/render.rs` (121, 109 non-test), `parse.rs` is tests only. Struct: `Component<MjWrapperTag, AttributeMap, Vec<MjBodyChild>>`.
- Defaults: background-position `top center`, background-repeat `repeat`, background-size `auto`, direction `ltr`, padding `20px 0`, text-align `center`, text-padding `4px 4px 4px 0` (unused: D23).
- Same shared code as section (see 3.14). Differences:
  - `current_width` is container minus border horizontal minus padding horizontal. The same formula as `SectionLikeRender::current_width`; it is just redeclared.
  - `render_wrapped_children` is overridden (27-56). For each non-raw child it builds `td-outlook` from the child, adds `align`, then `width="{wrapper's own container width}"` (the string of the Pixel, e.g. `600px`), and the class `{css-class}-outlook`. Order: outlook td attributes from the child's `set_style("td-outlook")`, then align, width, class.
  - Per child it writes `<tr><td ...>` then `end_conditional_tag`, the child, then `start_conditional_tag` `</td></tr>`. There is NO enclosing `<tr>` open/close for the whole row (unlike the section).
  - Raw children are rendered directly with no wrapping.

### 3.14 mj-section
- Files: `mj_section/render.rs` (629, 607 non-test, the biggest). Struct: `Component<MjSectionTag, AttributeMap, Vec<MjBodyChild>>`.
- Defaults (557-569):

| key | default |
|---|---|
| background-position | top center |
| background-repeat | repeat |
| background-size | auto |
| direction | ltr |
| padding | 20px 0 |
| text-align | center |
| text-padding | 4px 4px 4px 0 |

- Dispatch: `is_full_width` = `attribute_exists("full-width")` (even "false": D22). Full width gives `render_full_width`, else `render_simple`.
- `render_simple`: `render_wrap(...)`, where the content is either `render_with_background` (if `background-url` exists) or `end_conditional; render_section; start_conditional`.
- `render_wrap` (291-326), Outlook table:
  - `<!--[if mso | IE]><table align="center" border=0 cellpadding=0 cellspacing=0 role=presentation ...>`.
  - Real attribute order: border, cellpadding, cellspacing, role, then bgcolor (if background-color), then align="center", then width (container value, no unit), then class `{css-class}-outlook`, then style `width:{container}px`.
  - Then `<tr><td style="line-height:0px;font-size:0px;mso-line-height-rule:exactly;">`, the content, `</td></tr></table><![endif]-->`.
- `render_with_background` (231-267):
  - `<v:rect style="mso-width-percent:1000;"` when full width, else `style="width:{container};"`, with `xmlns:v="urn:schemas-microsoft-com:vml" fill="true" stroke="false"`.
  - Then `<v:fill .../>` (see below), `<v:textbox style="mso-fit-shape-to-text:true" inset="0,0,0,0">`.
  - Then `end_conditional_tag`, the content, `start_conditional_tag`, `</v:textbox></v:rect>`.
- `get_vfill_tag` (168-212):
  - `type`: `frame` if `background-repeat == "no-repeat"` and size != auto, else `tile`.
  - `size`: cover/contain gives `1,1`; auto gives none; other gives the value with ' ' replaced by ','.
  - `aspect`: cover gives `atleast`, contain gives `atmost`, auto gives none, other single token gives `atmost`, else none.
  - `position`/`origin` come from `get_vfill_position` (110-166): size==auto gives `0.5, 0` for both. Otherwise it maps left/center/right to 0%/50%/100% (x) and top/center/bottom to 0%/50%/100% (y); anything else not ending in `%` falls back to 50% (x) or 0% (y). Then, if repeat == "repeat": `pct*0.01`; else `(pct-50)*0.01`. Output `"{x}, {y}"` (f32 formatting).
  - Attribute order: position, origin, src (background-url), color (background-color), size, type, aspect.
- `render_section` (412-463):
  - Outer div: styles from `set_style_section_div`: background styles (omitted if full-width), `margin:0px auto`, `max-width:{container}`, `border-radius`, `overflow:hidden` (if border-radius). Class `css-class` unless full-width.
  - If background: an inner div `line-height:0;font-size:0`.
  - Table: `table_presentation` + `align="center"` + `background={background-url}` (not if full-width), styles: background styles (omitted if full-width), `width:100%`, `border-collapse:separate` (if border-radius).
  - `tbody tr td`: td styles: border, border-bottom, border-left, border-right, border-top, border-radius, direction, `font-size:0px`, padding, padding-bottom, padding-left, padding-right, padding-top, text-align.
  - Then `<!--[if mso | IE]><table role=presentation border=0 cellpadding=0 cellspacing=0>` + `render_wrapped_children` + `</table><![endif]-->`.
- `set_background_style` (94-108):
  - With `background-url`: `background:{color }url('{url}') {x} {y} / {size} {repeat}` (the color is included if the attribute exists), `background-position:{x} {y}`, `background-repeat`, `background-size`.
  - Without: `background:{color}; background-color:{color}`.
  - `parse_background_position` (21-44): split on whitespace; a (vertical, horizontal) pair is swapped; a single vertical keyword gives `center <v>`; otherwise `<h> center`. The result is overridden by `background-position-x/-y`.
- `render_wrapped_children` (336-368), default impl for the section:
  - `<tr>` then `end_conditional_tag`.
  - Each non-raw child: `start_conditional_tag`, td built from `renderer.set_style("td-outlook", td)` (column: `vertical-align`, `width`; group: `vertical-align`, `width`; other components: unchanged), plus `align` attribute from `renderer.attribute("align")`, class `{child css-class}-outlook`; `end_conditional_tag`, the child, `start_conditional_tag` `</td>` `end_conditional_tag`.
  - Raw children rendered as-is.
  - The final `start_conditional_tag` `</tr>`. No `end_conditional_tag` after it; the caller (`render_section`) closes the inner table and `end_conditional_tag` after.
  - Siblings: `children.len()`; raw: count of `is_raw`. Container width given to children: `current_width` = container - border horizontal - padding horizontal.
- `render_full_width` (489-526): outer table (`set_style_table_full_width`: background styles if full-width, `border-radius`, `width:100%`) with attributes `align="center"`, class `css-class`, `background` attr. Then `tbody tr td`, then (`render_wrap` | `render_with_background`) around `render_section`, closing everything.
- D23: `text-padding` is ignored (default exists, never read).
- No fonts, no media queries.

### 3.15 mj-column
- Files: `mj_column/render.rs` (371, 356 non-test). Struct: `Component<MjColumnTag, AttributeMap, Vec<MjBodyChild>>`. Extra: `Map<&str,&str>`.
- Defaults: `direction` = `ltr`, `vertical-align` = `top`. That is all.
- Width math (render.rs:11-97):
  - `non_raw_siblings` = siblings - raw_siblings.
  - `current_width` (the width the children see): requires a container width. `all_paddings = padding horizontal + border horizontal + inner-border-left + inner-border-right` (B9; styled shorthand is read via `from_border`). `container_width` = `attribute_as_size("width")` else `Pixel(parent / non_raw_siblings)`. If the width is a percent: `parent * pct/100 - all_paddings`. Otherwise (px or raw): `value - all_paddings`.
  - `get_parsed_width` = `width` as size, else `Percent(100 / non_raw_siblings)`.
  - `get_column_class`: percent gives `mj-column-per-{value}`, otherwise `mj-column-px-{value}` (a unitless width is Raw and takes the px branch with no unit: D22). Then `.` is replaced by `-`. Example: 33.333332 gives `mj-column-per-33-333332`.
  - `get_mobile_width`: if `mobile-width` attribute does not exist (via the lookup chain; the group injects it as an extra) gives `100%`. Else if `width` exists: percent gives it as is; px gives `width/container*100 %`; Raw gives None. Else `100/non_raw_siblings %`.
  - `get_width_as_pixel` (outlook td): container exists: percent width gives `container * pct/100` px; otherwise the parsed width as is. No container gives `100%`.
  - `get_width()` (trait) = `current_width` as Pixel, used by group.
  - `has_gutter` = any of padding, padding-bottom, padding-left, padding-right, padding-top exists (default padding is None for the column).
- Render (321-338):
  1. `header.add_media_query(classname, parsed_width)`.
  2. Root div: classes in order `mj-outlook-group-fix`, `{classname}`, `css-class`; styles: `font-size:0px; text-align:left; direction; display:inline-block; vertical-align; width:{mobile width}`.
  3. Content: `render_gutter` (if has_gutter) or `render_column(false)`.
- `render_column` (209-259): table (`table_presentation` + `width="100%"`, styles from simple or gutter variant):
  - Simple: background-color, border, border-bottom/left/radius/right/top, vertical-align, border-collapse:separate if border-radius.
  - Gutter variant: inner-background-color, inner-border..., inner-border-radius, `border-collapse:separate` if inner-border-radius.
  - Then tbody; for each child: `set_index`, `set_raw_siblings`, `set_siblings` (children count), `set_container_width(current_width)`.
  - Raw children are rendered directly. Otherwise `<tr><td style="background:{container-background-color};font-size:0px;padding;padding-top;padding-right;padding-bottom;padding-left;word-break:break-word" align="{align}" vertical-align="{vertical-align}" class="{css-class}">` + child + `</td></tr>`.
  - Quirk: `background` (not background-color) is the style name. The attribute names `align` and `vertical-align` are HTML attributes. The `class` is added through the class list, so it is written after the attributes and before the style.
- `render_gutter` (171-195): `table(presentation, width="100%", border-collapse separate if border-radius or inner-border-radius)` > tbody > tr > td (gutter td: the simple table styles plus padding, padding-top/right/bottom/left) > `render_column(true)`.
- Extra attributes: it has `add_extra_attribute` support, used by the group (`mobile-width`), but it propagates nothing to its children.
- `set_style("td-outlook")`: `vertical-align`, `width:{get_width_as_pixel}`.

### 3.16 mj-group
- Files: `mj_group/render.rs` (220, 211 non-test). Struct: `Component<MjGroupTag, AttributeMap, Vec<MjBodyChild>>`. The only default is `direction` = `ltr`.
- `current_width`: the same as the column, but it returns `Some(...)` unconditionally once there is a container width. The `percent` branch is `parent*pct/100 - all_paddings`; the px branch is `value - all_paddings`.
- Render (171-198):
  - `header.add_media_query(class, parsed_width)` (same class scheme as the column).
  - Root div: classes `{classname}`, `mj-outlook-group-fix`, `css-class`. Note the order is different from the column. Styles: `font-size:0; line-height:0; text-align:left; display:inline-block; width:100%; direction; background-color; vertical-align`.
  - Then `<!--[if mso | IE]><table role=presentation border=0 cellpadding=0 cellspacing=0 [bgcolor if background-color != none]><tr><![endif]-->`, the children, `<!--[if mso | IE]></tr></table><![endif]-->`, `</div>`.
- `render_children` (77-118): for each child: set_index, set_siblings, set_raw_siblings, set_container_width(group's current width), and `add_extra_attribute("mobile-width", "mobile-width")`.
  - Raw children: rendered directly.
  - Otherwise: a conditional td `<td style="align:{..};vertical-align:{..};width:{..}">`. NOTE these three are STYLES here (including `align` as a style name). The width is `renderer.get_width()` (column current_width, i.e. AFTER padding and borders) or falls back to the `width` attribute.
- `td-outlook` for the group as a child of the section: `vertical-align`, `width:{current_width}`.

### 3.17 mj-hero
- Files: `mj_hero/render.rs` (399, 384 non-test). Struct: `Component<MjHeroTag, AttributeMap, Vec<MjBodyChild>>`.
- Defaults (286-296) (D26):

| key | default |
|---|---|
| background-color | #ffffff |
| background-position | center center |
| height | 0px |
| mode | fixed-height |
| padding | 0px |
| vertical-align | top |

- Render (325-373):
  - Outlook head: `<!--[if mso | IE]><table align="center" border=0 cellpadding=0 cellspacing=0 role=presentation width="{container}" style="width:{container}px"><tr><td style="line-height:0;font-size:0;mso-line-height-rule:exactly;"><v:image src="{background-url}" xmlns:v="urn:schemas-microsoft-com:vml" style="border:0;height:{background-height};mso-position-horizontal:center;position:absolute;top:0;width:{background-width or container};z-index:-3;" /><![endif]-->`. The attribute order on the table: border, cellpadding, cellspacing, role, align, width.
  - Div: `style="margin:0 auto;max-width:{container}"`, `align`, class `css-class`.
  - Table `table_presentation` style `width:100%`; `tbody`; `tr style="vertical-align:top"`; `render_mode`; the closes.
  - Tail: `<!--[if mso | IE]></td></tr></table><![endif]-->`.
- `render_mode`: `mode == "fluid-height"` gives fluid. Anything else (including `fluid` and the default `fixed-height`) gives fixed (B8).
- `render_mode_fluid`:
  - Writes `td_fluid` (styles: `mso-padding-bottom-alt:0; padding-bottom:{round(bg-height*100/bg-width)}%; width:0.01%`) as a self-closed ` />` TD (writes `<td style=... />`), then `td` (hero style), content, then `td_fluid` again.
  - The ratio exists only if `background-height` and `background-width` both parse as sizes.
- `render_mode_fixed`: `height` as px (default `0px`), minus vertical padding. `td` has the hero style plus `height:{h}px` plus attributes `background={url}`, `height="{h}"` (numeric, no unit), written after the other attributes.
- `set_style_hero`: `background` (see below), background-position, `background-repeat:no-repeat`, padding, padding-top/right/bottom/left, vertical-align.
  - `get_background`: needs url, color and position (color and position always exist through defaults): `{color} url('{url}') no-repeat {position} / cover`. Otherwise just `background-color` (so always `#ffffff` unless overridden).
- `render_content` (192-239):
  - `<!--[if mso | IE]><table border=0 cellpadding=0 cellspacing=0 [align] [width=inner width] style="width:{inner}"><tr><td style="background-color;padding;padding-top...">` (inner td uses `inner-background-color`, `inner-padding*`).
  - Then `<![endif]-->`, `<div align class="mj-hero-content" style="background-color:{inner-background-color};float:{align};margin:0px auto;width:{width attr}">`.
  - Note (B8): the div gets `align` as an attribute (not `width`), and `float`/`width` styles come from the `align`/`width` attributes if present.
  - Inside: `table_presentation style="width:100%;margin:0px"` > tbody > tr > td > `table_presentation(...)` > tbody > children > closes. Then the conditional close.
- Children (148-190): `set_index`, `set_siblings`, `set_raw_siblings`; container width = the hero width minus its horizontal padding (B8; `inner_container_width`).
  - Raw children rendered directly.
  - Otherwise `<tr><td style="background:{container-background-color};font-size:0px;padding...;word-break:break-word" align="{align}" background="{container-background-color}" class="{css-class}">`. The class here is written with `maybe_add_attribute("class", ...)`, not the class list. Because attributes are written before the class list and style, `align`, `background`, `class` come before `style`.
- No header contributions. No fonts.

### 3.18 mj-social
- Files: `mj_social/render.rs` (223, 203 non-test), `parse.rs`, `children.rs`.
- Struct: `Component<MjSocialTag, AttributeMap, Vec<MjSocialChild>>`. `MjSocialChild = {Comment, MjSocialElement}`.
- Parse (`parse.rs`): Comment, or an ElementStart exactly `mj-social-element`. Any other element is `UnexpectedElement`. Any other token (including text) is `UnexpectedToken`. ElementClose rewinds and returns.
- Defaults (136-150):

| key | default |
|---|---|
| align | center |
| border-radius | 3px |
| color | #333333 |
| font-family | Ubuntu, Helvetica, Arial, sans-serif |
| font-size | 13px |
| icon-size | 20px |
| line-height | 22px |
| mode | horizontal |
| padding | 10px 25px |
| text-decoration | none |

- `is_horizontal`: `mode == "horizontal"`, anything else is vertical (D22: exact keyword only).
- Extras propagated to each element (D20), `build_child_attributes` (61-69): for each container key, the child key is set only if `self.attribute(container_key)` is Some (resolved with defaults, mj-all, etc.):

| container key (mj-social) | child key (mj-social-element) |
|---|---|
| inner-padding | padding |
| border | border |
| border-radius | border-radius |
| color | color |
| font-family | font-family |
| font-size | font-size |
| font-weight | font-weight |
| font-style | font-style |
| icon-size | icon-size |
| icon-height | icon-height |
| icon-padding | icon-padding |
| text-padding | text-padding |
| line-height | line-height |
| text-decoration | text-decoration |

  - Defaults that exist on mj-social therefore always override the element's own defaults (and the element's mj-class/mj-attributes): border-radius, color, font-family, font-size, icon-size, line-height, text-decoration.
  - `border` and `padding` only propagate if set: `inner-padding` has no mj-social default; `border` has none either.
- Render (183-192): `header.add_font_families(font-family)` (always). Then `render_horizontal` or `render_vertical`.
- `render_horizontal` (71-111):
  - `<!--[if mso | IE]><table align="{align}" border=0 cellpadding=0 cellspacing=0 role=presentation><tr><![endif]-->`.
  - For each child (comments too): `<!--[if mso | IE]><td><![endif]-->`, `<table align="{align}" ... role=presentation style="float:none;display:inline-table;"><tbody>`, the child, `</tbody></table>`, `<!--[if mso | IE]></td><![endif]-->`.
  - Then `<!--[if mso | IE]></tr></table><![endif]-->`.
  - A comment child is therefore wrapped in all that markup (quirk). `set_index` and the extras are applied to every child but are no-ops for comments.
- `render_vertical` (113-132): `table_presentation style="margin:0px"` > tbody > children > closes. No conditional comments.

### 3.19 mj-social-element
- Files: `mj_social_element/render.rs` (302), `network.rs`, `parse.rs` is tests only. Struct: `Component<MjSocialElementTag, AttributeMap, Vec<MjRawChild>>`.
- Extra: `{attributes, network: Option<SocialNetwork>}`. `renderer()` looks up `name` (own attribute only) with `SocialNetwork::find(name)` (see §4). A unknown name gives None.
- Defaults (222-238):

| key | default |
|---|---|
| align | left |
| color | #000 |
| border | 0 |
| border-radius | 3px |
| font-family | Ubuntu, Helvetica, Arial, sans-serif |
| font-size | 13px |
| line-height | 1 |
| padding | 4px |
| target | _blank |
| text-decoration | none |
| text-padding | 4px 4px 4px 0 |
| vertical-align | middle |

  - The parent's extras (D20) beat the element's mj-class/tag/all and defaults.
- Render (267-281): `<tr class="{css-class}"><td style="padding; padding-top...; vertical-align">` + `render_icon` + `</td>` + (if the element has children) `render_text` + `</tr>`.
- `get_href`: `href`; if a network is found and it has a share_url template, replaces `[[URL]]` with href (NOT URL-encoded, D22); else href as is.
- `get_icon_src`: own/resolved `src`, else `{social_icon_origin or "https://www.mailjet.com/images/theme/v1/icons/ico-social/"}{network.icon}`. `get_background_color`: own `background-color` else the network color.
- `render_icon` (152-191): `table_presentation style="background:{bg};border-radius;width:{icon-size}"` > tbody > tr > `td style="padding:{icon-padding};font-size:0;height:{icon-height or icon-size};vertical-align:middle;width:{icon-size}"` > (`<a href rel target>` if href) `<img border=... style="border;border-radius;display:block" alt title src width>`.
  - The img attribute order: alt, title, src, width (the bare value), then style.
- `render_text` (193-218): `<td style="vertical-align:middle;padding:{text-padding};text-align:{align}">` + (`a` with href/rel/target if href, else `span`) with styles color, font-size, font-weight, font-style, font-family, line-height, text-decoration, + children (raw) + closes.
- No font registration (D19).

### 3.20 mj-navbar
- Files: `mj_navbar/render.rs` (241, 235 non-test). Struct: `Component<MjNavbarTag, AttributeMap, Vec<MjNavbarChild>>`, `MjNavbarChild = {Comment, MjNavbarLink}`. Parse: same shape as social with `mj-navbar-link`. Extra: `{id}` from the generator.
- Defaults (144-159):

| key | default |
|---|---|
| align | center |
| ico-align | center |
| ico-open | &#9776; |
| ico-close | &#8855; |
| ico-color | #000000 |
| ico-font-family | Ubuntu, Helvetica, Arial, sans-serif |
| ico-font-size | 30px |
| ico-text-transform | uppercase |
| ico-padding | 10px |
| ico-text-decoration | none |
| ico-line-height | 30px |

- `has_hamburger` = `hamburger == "hamburger"` exactly (D22).
- Render (192-223):
  1. `header.add_style(render_style())` ALWAYS. `render_style` (125-140) is a `format!` with `lower(breakpoint)`. The literal begins with a newline plus 8 spaces `noinput.mj-menu-checkbox { display:block!important; max-height:none!important; visibility:visible!important; }` then `@media only screen and (max-width:{bp-1}) { ... }` with 5 rules. Copy the exact bytes from lines 126-137.
  2. If hamburger: `render_hamburger`.
  3. `<div class="mj-inline-links">`, `<!--[if mso | IE]><table role=presentation border=0 cellpadding=0 cellspacing=0 align="{align}"><tr><![endif]-->`. The table's attribute order is border, cellpadding, cellspacing, role, align.
  4. Each child gets `maybe_add_extra_attribute("navbar-base-url", base-url)` (the navbar's resolved `base-url`; there is no default), then `render`. Comments are rendered in place.
  5. `<!--[if mso | IE]></tr></table><![endif]-->`, `</div>`.
- `render_hamburger` (80-123):
  - `<!--[if !mso]><!-->`, `<input class="mj-menu-checkbox" id="{id}" type="checkbox" style="display:none !important;max-height:0;visibility:hidden;" />` (attribute order: id, type, then class, style), `<!--<![endif]-->`.
  - `<div class="mj-menu-trigger" style="display:none;max-height:0px;max-width:0px;font-size:0px;overflow:hidden;">`.
  - `<label align="{ico-align}" class="mj-menu-label" for="{id}" style="display:block;cursor:pointer;mso-hide:all;-moz-user-select:none;user-select:none;color;font-size;font-family;text-transform;text-decoration;line-height;padding-top;padding-right;padding-bottom;padding-left;padding">`.
  - `<span class="mj-menu-icon-open" style="mso-hide:all;">{ico-open}</span><span class="mj-menu-icon-close" style="display:none;mso-hide:all;">{ico-close}</span></label></div>`.
  - `ico-open` / `ico-close` text is pushed raw.
- No font registration (`ico-font-family` is not imported: D19). No propagation other than base-url.

### 3.21 mj-navbar-link
- Files: `mj_navbar_link/render.rs` (145), `parse.rs` is tests only. Struct: `Component<MjNavbarLinkTag, AttributeMap, Vec<MjRawChild>>`. Extra: attributes.
- Defaults (76-89):

| key | default |
|---|---|
| color | #000000 |
| font-family | Ubuntu, Helvetica, Arial, sans-serif |
| font-size | 13px |
| font-weight | normal |
| line-height | 22px |
| padding | 15px 10px |
| target | _blank |
| text-decoration | none |
| text-transform | uppercase |

- Render (118-135): registers font-family. Then `<!--[if mso | IE]><td style="padding..." class="{css-class}-outlook"><![endif]-->`, `render_content`, `<!--[if mso | IE]></td><![endif]-->`.
  - The td styles: padding, padding-top, padding-right, padding-bottom, padding-left (td only gets these).
  - `render_content`: `<a class="mj-link {css-class}" href rel target name style="display:inline-block;color;font-family;font-size;font-style;font-weight;letter-spacing;line-height;text-decoration;text-transform;padding;padding-top...">` + children (raw) + `</a>`.
  - Link attribute order: href, rel, target, name; then class, then style.
  - `get_link` = `{navbar-base-url}{href}` if the extra exists, else `href`. This is plain concatenation, even for absolute hrefs (D22). There is no link if there is no `href`.

### 3.22 mj-accordion
- Files: `mj_accordion/render.rs` (155, 148 non-test), `parse.rs` (128), `children.rs`. Struct: `Component<MjAccordionTag, AttributeMap, Vec<MjAccordionChild>>`, `MjAccordionChild = {Comment, MjAccordionElement}`.
- Parse: Comment, or an ElementStart exactly `mj-accordion-element`. Another element gives `UnexpectedElement`. Other tokens give `UnexpectedToken`.
- Defaults (44-59):

| key | default |
|---|---|
| border | 2px solid black |
| font-family | Ubuntu, Helvetica, Arial, sans-serif |
| icon-align | middle |
| icon-position | right |
| icon-height | 32px |
| icon-width | 32px |
| icon-wrapped-url | https://i.imgur.com/bIXv1bk.png |
| icon-wrapped-alt | + |
| icon-unwrapped-url | https://i.imgur.com/w4uTygT.png |
| icon-unwrapped-alt | - |
| padding | 10px 25px |

- Header: `update_header` (36-40) registers font-family and adds the `STYLE` constant (18-33). Copy that literal verbatim; it ends with `@goodbye { @gmail }\n`.
- Render (92-125):
  - `<table cellspacing="0" cellpadding="0" class="mj-accordion" style="width:100%;border-collapse:collapse;border:{border};border-bottom:none;font-family:{ff}">`.
  - `tbody`.
  - `CHILDREN_ATTRIBUTES` (the same 10 keys as in the element const) are resolved with `self.attribute(key)` and pushed as extras to every child; since all 10 have defaults, all are always set.
  - Each child is rendered, comments included (no wrapper).
- Container: `get_width` returns the container width. No width math beyond that.

### 3.23 mj-accordion-element
- Files: `mj_accordion_element/render.rs` (170, 137 non-test), `parse.rs` (114), `json.rs` (116). Struct: `Component<..., AttributeMap, MjAccordionElementChildren{title: Option<MjAccordionTitle>, text: Option<MjAccordionText>}>`.
- Parse (`parse.rs`): ElementStart `mj-accordion-text` sets `text` (last wins). `mj-accordion-title` sets `title` (last wins). Other elements give `UnexpectedElement`. Any other token, including comments (D18), gives `UnexpectedToken`. Order in the source does not matter for rendering: title is always rendered first. JSON reorders and drops comments (D24).
- No defaults (`default_attribute` not implemented).
- Tag `mj-accordion-element`. Extras come from the accordion.
- Render (91-120):
  - `<tr class="{css-class}">`. Order: `tr`, then `td style="padding:0px;background-color:{background-color}"`.
  - `<label class="mj-accordion-element" style="font-size:13px;font-family:{raw own font-family}">`. NOTE: `font-family` uses `raw_attribute` only (D20 "label uses only the element's own font-family"). So mj-class, mj-attributes and extras are ignored.
  - `<!--[if !mso | IE]><!--><input type="checkbox" class="mj-accordion-checkbox" style="display:none;" /><!--<![endif]-->`. The input is written with `Tag::new("input")` and attributes: type first, then class, then style.
  - `<div>`, title, text, `</div></label></td></tr>`.
  - `render_title` / `render_text`: use the child, or a default empty `MjAccordionTitle` / `MjAccordionText` if absent (so an element without title still renders an empty title block). Each child gets the extras: for each of the 10 keys, `maybe_add_extra_attribute(name, self.attribute(name))` (the element's resolved value, including the element's own attribute, then accordion extras, etc.).

### 3.24 mj-accordion-title / mj-accordion-text
- Title: `mj_accordion_title/render.rs` (152), `parse.rs` (59). Struct: `Component<..., AttributeMap, Vec<Text>>`. Parse: only Text tokens; whitespace-only text is dropped (the `item.text.trim().is_empty()` filter); an element or comment inside gives a parse error at the close (assert_element_close).
- Title defaults (81-87): `font-size` = `13px`, `padding` = `16px`. Registers font-family.
- Title render (104-130): `<div class="mj-accordion-title"><table cellspacing="0" cellpadding="0" style="width:100%;border-bottom:{border}"><tbody><tr>`, then `icon-position == "right"`: title td then icons, else icons then title. `</tr></tbody></table></div>`.
- Title td (`render_title`, 20-42): `<td class="{css-class}" style="width:100%;background-color;color;font-size;font-family;padding-top;padding-right;padding-bottom;padding-left;padding">` + text children + `</td>`.
- Icons (`render_icons`, 44-69): `<!--[if !mso | IE]><!--><td class="mj-accordion-ico" style="padding:16px;background:{background-color};vertical-align:{icon-align}"><img class="mj-accordion-more" src="{icon-wrapped-url}" alt="{icon-wrapped-alt}" style="display:none;width:{icon-width};height:{icon-height}" /><img class="mj-accordion-less" src="{icon-unwrapped-url}" alt="{icon-unwrapped-alt}" style="display:none;width;height" /></td><!--<![endif]-->`.
  - Order within each img: src, alt, class, style.
  - The td's `padding:16px` is fixed, then `background` (if background-color), then `vertical-align`.
- Text: `mj_accordion_text/render.rs` (110). Struct: `Component<..., AttributeMap, Vec<MjRawChild>>`. Parse (`parse.rs` is only tests): raw children.
  - Defaults: `line-height` = `1`, `font-size` = `13px`, `padding` = `16px`. Registers font-family.
  - Render: `<div class="mj-accordion-content"><table cellspacing="0" cellpadding="0" style="width:100%;border-bottom:{border}"><tbody><tr><td class="{css-class}" style="background:{background-color};font-size;font-family;line-height;font-weight;letter-spacing;color;padding-top;padding-right;padding-bottom;padding-left;padding">` + children + `</td></tr></tbody></table></div>`.
  - Note `background` (not background-color) for the text td, versus `background-color` on the title td.

### 3.25 mj-carousel
- Files: `mj_carousel/render.rs` (540, 529 non-test), `parse.rs` (110), `children.rs`. Struct: `Component<MjCarouselTag, AttributeMap, Vec<MjCarouselChild>>`, `MjCarouselChild = {Comment, MjCarouselImage}`. Extra: `{id}` from the generator (see 0.8).
- Parse: Comment, or `mj-carousel-image`. Anything else is `UnexpectedElement` / `UnexpectedToken`.
- Defaults (475-494):

| key | default |
|---|---|
| align | center |
| border-radius | 6px |
| icon-width | 44px |
| left-icon | https://i.imgur.com/xTh3hln.png |
| right-icon | https://i.imgur.com/os7o9kz.png |
| thumbnails | visible |
| tb-border | 2px solid transparent |
| tb-border-radius | 6px |
| tb-hover-border-color | #fead0d |
| tb-selected-border-color | #cccccc |

- B1: comments are not images. `images()` filters them. `image_count` counts images only.
- Extras to images (D20): `carousel-id`, `border-radius`, `tb-border`, `tb-border-radius`. The last three are only pushed if the carousel's resolved value is Some (always, because of defaults).
- Render (496-516):
  1. `header.maybe_add_style(render_style())` (None if the image count is 0).
  2. `<!--[if !mso]><!-->` `<div class="mj-carousel">`.
  3. `render_radios`: for each image (index among images only): `renderer.render_fragment("radio")` writes `<input class="mj-carousel-radio mj-carousel-{id}-radio mj-carousel-{id}-radio-{n}" [checked="checked" if index 0] type="radio" name="mj-carousel-radio-{id}" id="mj-carousel-{id}-radio-{n}" style="display:none;mso-hide:all;" />`. The attribute order is checked, type, name, id, then class, then style. The `n` is index+1.
  4. `inner_div`: `<div class="mj-carousel-content mj-carousel-{id}-content" style="display:table;width:100%;table-layout:fixed;text-align:center;font-size:0px;">`.
  5. `render_thumbnails`: only if `thumbnails == "visible"` (exact: D22). The width is `get_thumbnails_width`. For each image: `render_fragment("thumbnail")`, `set_container_width(Some(thumb width))`, extras as above.
  6. `render_carousel` (see below).
  7. `</div></div>` `<!--<![endif]-->`, then `render_fallback`.
- `get_thumbnails_width` (49-67): 0 if there are no images. Else the carousel's `tb-width` as px, else `min(container/count, 110)`, else 0.
- `render_carousel` (224-253): `<table role=presentation border=0 cellpadding=0 cellspacing=0 width="100%" class="mj-carousel-main" style="caption-side:top;display:table-caption;table-layout:fixed;width:100%;">` > tbody > tr; `render_controls("previous", left-icon)`, `render_images`, `render_controls("next", right-icon)`.
  - Attribute order: border, cellpadding, cellspacing, role, width, then class, then style.
- `render_controls` (151-190): `<td class="mj-carousel-{id}-icons-cell" style="font-size:0px;display:none;mso-hide:all;padding:0px;"><div class="mj-carousel-{dir}-icons" style="display:none;mso-hide:all;">` then, for each image index `0..image_count`: `<label for="mj-carousel-{id}-radio-{n}" class="mj-carousel-{dir} mj-carousel-{dir}-{n}"><img src="{icon}" alt="{dir}" width="{icon-width value}" style="display:block;width:{icon-width};height:auto;" /></label>`, then `</div></td>`.
  - The img width attribute is the numeric `icon-width` (px suffix dropped) and is omitted if it is not a size.
- `render_images` (192-222): `<td style="padding:0px;"><div class="mj-carousel-images">`; the children in order, comments rendered in place (dropped with `disable_comments`), images rendered with extras, `set_index` (image index) and `set_container_width(carousel container width)`; `</div></td>`.
- `render_fallback` (255-275): `<!--[if mso]>` + the FIRST image rendered like in `render_images` (without `set_index`, so index 0) + `<![endif]-->`. Nothing if there are no images.
- `render_style` (277-455) is the big generator. Let `L` = image count, `id` = carousel id, `rep(k, s)` = `s` repeated k times. Pieces pushed in this order and then `join("\n")`:
  1. `.mj-carousel { -webkit-user-select: none;\n-moz-user-select: none;\nuser-select: none; }`
  2. `.mj-carousel-{id}-icons-cell { display: table-cell !important;\nwidth: {icon-width} !important; }`
  3. Selectors `.mj-carousel-radio`, `.mj-carousel-next`, `.mj-carousel-previous` with `display: none !important;`
  4. Selectors `.mj-carousel-thumbnail`, `.mj-carousel-next`, `.mj-carousel-previous` with `touch-action: manipulation;`
  5. For i in 0..L: `.mj-carousel-{id}-radio:checked {rep(i,"+ * ")}+ .mj-carousel-content .mj-carousel-image`, then `display: none !important;`
  6. For i in 0..L: `.mj-carousel-{id}-radio-{i+1}:checked {rep(L-i-1,"+ * ")}+ .mj-carousel-content .mj-carousel-image-{i+1}`, then `display: block !important;`
  7. Selectors `.mj-carousel-previous-icons`, `.mj-carousel-next-icons`, then for i: `...radio-{i+1}:checked {rep(L-i-1)}+ .mj-carousel-content .mj-carousel-next-{(i+1)%L+1}`, then for i: `...previous-{(i+L-1)%L+1}`; then `display: block !important;`
  8. For i: `.mj-carousel-{id}-radio-{i+1}:checked {rep(L-i-1)}+ .mj-carousel-content .mj-carousel-{id}-thumbnail-{i+1}`, then `border-color: {tb-selected-border-color} !important;`
  9. For i: `...radio-{i+1}:checked {rep(L-i-1)}+ .mj-carousel-content .mj-carousel-{id}-thumbnail`, then `display: inline-block !important;`
  10. Selectors `.mj-carousel-image img + div`, `.mj-carousel-thumbnail img + div`, then `display: none !important;`
  11. For i: `.mj-carousel-{id}-thumbnail:hover {rep(L-i-1)}+ .mj-carousel-main .mj-carousel-image`, then `display: none !important;`
  12. `.mj-carousel-thumbnail:hover { border-color: {tb-hover-border-color} !important; }`
  13. For i: `.mj-carousel-{id}-thumbnail-{i+1}:hover {rep(L-i-1)}+ .mj-carousel-main .mj-carousel-image-{i+1}`, then `display: block !important;`
  14. Literal `.mj-carousel noinput { display:block !important; }`
  15. Literal `.mj-carousel noinput .mj-carousel-image-1 { display: block !important;  }` (two spaces before `}`)
  16. Literal `.mj-carousel noinput .mj-carousel-arrows, .mj-carousel noinput .mj-carousel-thumbnails { display: none !important; }`
  17. Literal `[owa] .mj-carousel-thumbnail { display: none !important; }`
  18. The final `@media screen, yahoo {...}` block: a `format!` with leading newline plus 8-space indentation, using `rep(L-1,"+ *")` (note: no trailing space in this one), at lines 355-374. Copy the exact bytes.
- Note the selector separator in the `Style` Display is `,\n`.

### 3.26 mj-carousel-image
- Files: `mj_carousel_image/render.rs` (254), no parse.rs (leaf, generic). Struct: `Component<..., AttributeMap, ()>`. Extra: attributes.
- Default: `target` = `_blank`.
- `render_fragment` (186-196): `main` -> `render`; `radio` -> `render_radio`; `thumbnail` -> `render_thumbnail`; any other name gives `UnknownFragment` (this was the B1 failure for comments).
- `render` (198-236):
  - `<div class="mj-carousel-image mj-carousel-image-{n} {css-class}" [style="display:none;mso-hide:all;" if index != 0]>`.
  - Then (if `href`): `<a href rel target="_blank">` (target is hard-coded `_blank`) wrapping the img; else the img alone.
  - The img: `<img border="0" alt title src width="{container width value}" style="border-radius;display:block;width:{container};max-width:100%;height:auto;" />`. The attribute order is border, alt, src, title, width.
- `thumbnail_width` (44-47, B10): the image's own `tb-width` (px) else `container_width` (the carousel's computed thumbnail width). It is used for the link `width` style and the img `width` attribute.
- `render_thumbnail` (97-144): `<a href="#{n}" target class="mj-carousel-thumbnail mj-carousel-{id}-thumbnail mj-carousel-{id}-thumbnail-{n} {css-class}-thumbnail" style="border;border-radius;display:inline-block;overflow:hidden;width:{tw}"><label for="mj-carousel-{id}-radio-{n}"><img src="{thumbnails-src or src}" alt width="{tw value}" style="display:block;width:100%;height:auto;" /></label></a>`.
  - Attribute order on `a`: href, target, then class, then style. The class is built from `add_class` calls, and `css-class` only appears as a suffixed class.
- `render_radio`: see the carousel.

### 3.27 mj-head
- Files: `mj_head/render.rs` (576, 350 non-test), `parse.rs` (163), `children.rs`, `mod.rs` (accessors). Struct: `Component<MjHeadTag, (), Vec<MjHeadChild>>`. NAME `mj-head`. Attributes `()`: warnings (B12).
- `MjHeadChild = {Comment, MjAttributes, MjBreakpoint, MjFont, MjInclude(MjIncludeHead), MjPreview, MjRaw, MjStyle, MjTitle}`.
- Parse: Comment; ElementStart dispatch by exact name (mj-attributes, mj-breakpoint, mj-font, mj-include, mj-preview, mj-raw, mj-style, mj-title). Anything else is a hard `UnexpectedElement` (D6). Other tokens (including text) give `UnexpectedToken`.
- Accessors (`mod.rs`): `breakpoint()`, `preview()`, `title()` return the LAST match across direct children and mjml-kind includes (D21). Note: they iterate all children in order, with each child's include children chained after it, then `.last()`.
- Builders (`render.rs:43-100`): `build_attributes_all/class/element` flatten head `mj-attributes` and mjml-kind includes (head-level includes only if `kind.is_mjml()`), in order, folded into IndexMaps (later overrides earlier for the same key, but keeps the original insertion position). `build_font_families` collects `(name, href)` from mj-font children AND ALL include children (any kind) into a Map (last duplicate wins: D19).
- Head render (`Render for Renderer<MjHead>`, 303-340):
  1. `<head>`
  2. `<title>` + title content (raw) + `</title>` (empty element when there is no title).
  3. `<!--[if !mso]><!--><meta http-equiv="X-UA-Compatible" content="IE=edge"><!--<![endif]-->`
  4. `<meta http-equiv="Content-Type" content="text/html; charset=UTF-8">`
  5. `<meta name="viewport" content="width=device-width, initial-scale=1">`
  6. `STYLE_BASE` literal (7-32, starts with a newline; contains the base `<style>`, the mso OfficeDocumentSettings block and the `lte mso 11` block). Copy verbatim.
  7. `render_font_families`: only if any family is used and found. `<!--[if !mso]><!-->` + all `<link href="{href}" rel="stylesheet" type="text/css">` + `<style type="text/css">@import url({href});...</style>` + `<!--<![endif]-->`.
  8. `render_media_queries`: sorted by classname. `<style type="text/css">@media only screen and (min-width:{bp}) { .{class} { width:{size} !important; max-width:{size}; } ... }</style>` (note the literal ` ... }` then ` }`), then `<style media="screen and (min-width:{bp})">.moz-text-html .{class} { width:{size} !important; max-width:{size}; } ...</style>`.
  9. `render_styles` (no css-inline): if `header.styles` is non-empty, ONE `<style type="text/css">` with all the component styles concatenated; then, each `mj-style` (and CSS includes) as its own `<style type="text/css">{trimmed}</style>`.
  10. `render_raw`: mj-raw children and mj-raw inside head includes, in order.
  11. `</head>`
- `mj_style_iter` (`render.rs:`mj_style_iter): for each head child, include children that are mj-style (trimmed, with their own inline mode), then CSS-kind includes (`Css{inline:false}`) text children, then direct mj-style. Per child: included styles come first, then the direct one. Each content is `.trim()`ed.
- Includes in the head: `mj_include/head/` (see 3.36).

### 3.28 mj-title
- Struct: `Component<MjTitleTag, (), String>`. Parse: attributes via `parse_attributes_empty` (warn each), children via `ParseChildren<String>`: at most one Text token (`next_text`), else empty string. Anything else left before the close gives `UnexpectedToken`. Content is raw and not trimmed or decoded (D21). Rendered only through `MjHead` (title getter).

### 3.29 mj-preview
- Struct: `Component<MjPreviewTag, (), OneOrMany<MjPreviewChild>>`; `MjPreviewChild = {Comment, Text}` (JSON accepts a single value or a list).
- Parse (`parse.rs`): Comment and Text children; ElementClose rewinds; other tokens give `UnexpectedToken`. Always produces `OneOrMany::Many`.
- `content()` concatenates only the Text children (comments dropped). The preview div is rendered by mj-body (3.12).

### 3.30 mj-style
- Struct: `Component<MjStyleTag, MjStyleAttributes{inline: Option<String>}, String>`. Only the attribute `inline` is known; others give `unexpected-attribute`. A duplicate `inline` gives `duplicate-attribute` (B16). Without the css-inline feature, `inline="inline"` also gives `inline-style-unsupported`, and the style is still output as a normal tag.
- Children: String via `next_text` (one text token). `inline_mode()`: `Inline` iff the attribute value is exactly `inline`; `children()` gives the raw text. Rendered by `MjHead::render_styles`, one `<style type="text/css">` per mj-style, trimmed (D21).

### 3.31 mj-font
- Struct: `Component<MjFontTag, MjFontAttributes{name: String, href: String}, ()>`. Parse: `name` and `href` with values only (valueless gives an `unexpected-attribute` warning and is ignored: D27); duplicates keep the first with a warning (B16); unknown attributes warn. `name` and `href` default to `""`.
- No rendering of its own; `build_font_families` supplies hrefs (last same-name wins).

### 3.32 mj-breakpoint
- Struct: `Component<MjBreakpointTag, MjBreakpointAttributes{width: String}, ()>`. Parse: only `width` (with a value; duplicates warn). `value()` is the raw string.
- `Header::new` (`header.rs:Header::new`): `Pixel::from_str(width)` (px only, or "0"); failure falls back to `480px` (D21: unit-less gives 480px). Last breakpoint wins.

### 3.33 mj-attributes, mj-all, mj-class, element entries
- `mj-attributes`: `Component<MjAttributesTag, (), Vec<MjAttributesChild>>`; `MjAttributesChild = {MjAttributesAll, MjAttributesClass, MjAttributesElement}`. Attributes `()` (warn).
- Parse (`mj_attributes/parse.rs`): ElementStart: `mj-include` gives its children spliced in place (see 3.36); `mj-all` gives All; `mj-class` gives Class; ANY other name gives an Element entry (name = tag; even `mj-text`, `div`, `foo`). Comments are NOT accepted here (they give `UnexpectedToken`: D18); text is an error too. mj-all and mj-element entries accept only attributes; an open/close form with content errors at the close (`assert_element_close`).
- mj-all: `Component<.., AttributeMap, ()>`. mj-class: `{name, others: AttributeMap}`; `name` is required (`MissingAttribute`), removed from the map with `shift_remove`. Children of mj-class give an error (D1).
- Element entries: `MjAttributesElement{name, attributes}`.
- Header build: only `Some(value)` attributes count (valueless are skipped: `v.as_deref()` filter). All three maps are insertion-ordered; for the same (name,key) the later value overrides.
- Per D20 the lookup order is: inline, extras, class, tag, all, default.

### 3.34 mj-include (body and head)
- `mj_include/mod.rs` (NAME only, 92 lines of tests). Body: `mj_include/body/` (mod 130, parse 591, render 224, print, json). Head: `mj_include/head/` (mod 111, parse 559, render 210).
- Body: `MjIncludeBody(MjIncludeBodyInner)`. Attributes `{path, kind: Mjml|Html}`. `MjIncludeBodyChild` lists every body component except mj-include, plus Comment, Node, Text.
  - Parse: an include with content never loads; its children are used (D9).
  - Otherwise the loader resolves `path` and the content is wrapped in `<mrml-fragment>..</mrml-fragment>`.
  - Mjml kind: parsed with the include-body parser, where only `mj-*` components, comments and text are allowed at the top level (anything else is `UnexpectedElement`).
  - Html kind: parsed as MjBodyChild children and wrapped in a default `MjWrapper` (D10).
  - Invalid `type` gives `InvalidAttribute`. Missing `path` gives `MissingAttribute`.
- Render (body/render.rs:56-92): there is no tag/attributes. It renders its children in order with set_index, siblings = child count, raw count, container width.
  - NOTE: MjIncludeBody is NOT raw, so a section/column/wrapper wraps the whole include as ONE non-raw child. Its sibling counting does not see the included columns.
  - Rendering inside mj-body forwards the container width and sibling counts to the children.
- Head: `MjIncludeHead` with `kind: Mjml|Html|Css{inline}`. `MjIncludeHeadChild` = Comment, MjAttributes, MjBreakpoint, MjFont, MjPreview, MjRaw, MjStyle, MjTitle, Text.
  - Mjml: parse as head children. Css(inline=false): becomes one `MjStyle` with the raw file text. Html and css-inline: errors (D4).
  - Render side is only the accessor helpers (`mj_attributes_*_iter`, `is_mjml`, `is_css`).
- Includes in mj-attributes are flattened at parse time (`mj_attributes/parse.rs:parse_mj_include_attributes_children`; open/close with no content loads: B17).

---------------------------------------------------------------------

## 4. Social network table (`mj_social_element/network.rs`)

`find(name)`: if the name ends with `-noshare`, strip 8 chars and set noshare. Then match the base name exactly (case-sensitive). `-noshare` only matters for networks that take `noshare` (marked). An unknown name gives no network, so no bg color and no icon src.

| name | background_color | share_url template (`[[URL]]` replaced by `href`, not encoded) | icon file |
|---|---|---|---|
| dribbble | #D95988 | none | dribbble.png |
| facebook (noshare) | #3b5998 | https://www.facebook.com/sharer/sharer.php?u=[[URL]] | facebook.png |
| github | #000000 | none | github.png |
| google (noshare) | #dc4e41 | https://plus.google.com/share?url=[[URL]] | google-plus.png |
| instagram | #3f729b | none | instagram.png |
| linkedin (noshare) | #0077b5 | https://www.linkedin.com/shareArticle?mini=true&url=[[URL]]&title=&summary=&source= | linkedin.png |
| medium | #000000 | none | medium.png |
| pinterest (noshare) | #bd081c | https://pinterest.com/pin/create/button/?url=[[URL]]&media=&description= | pinterest.png |
| snapchat | #FFFA54 | none | snapchat.png |
| soundcloud | #EF7F31 | none | soundcloud.png |
| tumblr (noshare) | #344356 | https://www.tumblr.com/widgets/share/tool?canonicalUrl=[[URL]] | tumblr.png |
| twitter (noshare) | #55acee | https://twitter.com/intent/tweet?url=[[URL]] | twitter.png |
| x (noshare) | #000000 | https://twitter.com/intent/tweet?url=[[URL]] | twitter-x.png |
| vimeo | #53B4E7 | none | vimeo.png |
| web | #4BADE9 | none | web.png |
| xing (noshare) | #296366 | https://www.xing.com/app/user?op=share&url=[[URL]] | xing.png |
| youtube | #EB3323 | none | youtube.png |

- Icon origin: `RenderOptions.social_icon_origin` or `https://www.mailjet.com/images/theme/v1/icons/ico-social/`. The src is `{origin}{icon}`; plain concatenation (a missing trailing slash is not added).
- A `-noshare` on a network with no share URL (e.g. `github-noshare`) works the same as `github`. The icon file name is unaffected by `-noshare`.
- Note the order of `find`'s match arms is irrelevant.

---------------------------------------------------------------------

## 5. Effort table (render.rs sizes; "nt" = excluding the `#[cfg(test)]` module)

Source line counts are `wc -l`; parse sizes are listed where non-trivial.

| Component | render.rs lines (nt) | Complexity | Notes |
|---|---|---|---|
| mj-section | 629 (607) | High | Shared with wrapper, background/VML logic, full-width variant |
| mj-wrapper | 121 (109) | Low (on top of section) | One override of `render_wrapped_children` |
| mj-carousel | 540 (529) | High | CSS generator with literals, ids, fragments, comments (B1) |
| mj-carousel-image | 254 | Medium | radio/thumbnail/main, B10 |
| mj-head | 576 (350) | Medium | Builders, literals, fonts, media queries, styles, raw |
| mj-hero | 399 (384) | High | Fluid/fixed modes, VML image, B8 |
| mj-column | 371 (356) | High | Width math, gutter, td wrapper, mobile-width, B9 |
| mj-group | 220 (211) | Medium | Column-like math, conditional td |
| mj-social-element | 302 (298) | Medium | Network table, share urls |
| mj-social | 223 (203) | Medium | 14-key propagation, horizontal/vertical |
| mj-navbar | 241 (235) | Medium | Hamburger, CSS literal, id |
| mj-navbar-link | 145 | Low | |
| mj-image | 220 (205) | Medium | Width clamps, full-width, fluid CSS |
| mj-accordion | 155 (148) | Low-Medium | CSS literal, 10-key propagation |
| mj-accordion-element | 170 (137) | Medium | Title/text defaulting, label font quirk |
| mj-accordion-title | 152 | Medium | Icons, position |
| mj-accordion-text | 110 | Low | |
| mj-button | 205 (177) | Low-Medium | |
| mj-divider | 146 (134) | Medium | Outlook width math, B6 |
| mj-text | 123 (104) | Low | Height variant |
| mj-table | 105 (97) | Low | |
| mj-body | 109 (105) | Low | Preview div, content div |
| mj-raw | 65 (58) | Low | Parse is 161 lines (`parse_raw_children`) |
| mj-spacer | 53 (49) | Trivial | |
| node | 102 (55) | Low | |
| comment | 63 (31) | Trivial | |
| conditional_comment | 82 (23) | Trivial | |
| text | 26 | Trivial | |
| mj-include body | 224 (92) render, parse 591 | Medium (parse) | See D9-D11 |
| mj-include head | 210 (70) render, parse 559 | Medium (parse) | |
| mj-attributes (+all/class/element) | parse 336 + 88 + 55 + 6 | Low-Medium | mj-include splicing, B17 |
| mj-title / preview / style / font / breakpoint | parse 7 / 82 / 92 / 71 / 66 | Low | Attribute warnings |

Parse-side sizes (non-test cores): accordion 128, accordion_element 114, accordion_title 59, carousel 110, navbar 122, social 122, head 163, body 340. Sync and async copies are duplicated in the source, so about half of each file is the async twin.

---------------------------------------------------------------------

## 6. Quirks and traps (checked against the source)

1. **Column td reads child attributes through the child's `attribute()`** (`mj_column/render.rs:230-245`). That includes mj-all and per-tag lookups, even for raw Nodes: a `<div>` inside a column gets mj-all `padding`, `container-background-color` etc. on its wrapper td. Port the wrapper to call the generic `attribute()` on every child kind (Node included).
2. **Hero, column and group use different td wrappers.** Column: `background` as a style, `align`, `vertical-align` as attributes, class as a class. Hero: also `background` as an ATTRIBUTE and `class` as an attribute. Group: `align`, `vertical-align`, `width` as STYLES.
3. **`mobile-width` is an extra injected by the group** (`add_extra_attribute("mobile-width", "mobile-width")`); the column only tests its existence.
4. **Navbar and image CSS are added on every render of the component** (not only when hamburger / fluid is used). They are deduped by exact string.
5. **mj-social and mj-accordion propagate their resolved values, defaults included.** The children's own mj-class and per-tag defaults lose (D20).
6. **Carousel id and navbar id come from one shared counter**, taken when the renderer is constructed. Ids are 8-digit zero-padded decimal.
7. **A comment child of mj-social is wrapped in the conditional td plus inline-table markup** (horizontal mode). Comment children of navbar, accordion and carousel render bare.
8. **MjIncludeBody counts as one non-raw sibling** in sections (not expanded), so column widths computed inside an included fragment under mj-section differ from inline writing. Under mj-body they match.
9. **`full-width` exists-check** applies to section, wrapper and image (D22). `fluid-on-mobile` uses `parse::<bool>`.
10. **f32 math**: all width and percent arithmetic and printing must be done in float32 (D13). The class name replaces `.` with `-` after formatting.
11. **mj-button, mj-table children are body children**, and mj-text/navbar-link/social-element/accordion-text/mj-raw children are raw children. This changes which tokens parse (conditional comments are only accepted in raw children).
12. **mj-attributes**: an include nested there splices its children. An empty open/close include loads the file (B17).
13. **Fonts**: the font set is order-of-first-use over the rendered body. mj-social registers fonts even when it has no children; the accordion registers in the order accordion, then title, then text (each own `font-family`).
14. **mj-hero**: `mode="fluid"` is fixed (B8); fluid padding-bottom is `round(h*100/w)%`; the fixed td has `height="{n}"` and `height:{n}px` after subtracting vertical padding.
15. **mj-image**: `border-left/right/top/bottom` are rendered as styles on the img (B5). `height` percent gives a bare number in the img attribute.
16. **mj-divider** `align` from mj-class and mj-attributes reaches p margin, Outlook table align and the column td (B6).
17. **Head**: `mj-style` content is trimmed per style. Component styles share ONE `<style>` placed before the mj-styles. Media queries are sorted by class name.
18. **mj-column** `inner-border` with a style (`4px solid red`) reduces the child width by the first token (B9). `border`/`border-left/right` shorthands do the same for borders.
19. **Void/`:` Node closing**: a childless Node with `:` in its name is written ` />`, even if it is not a void element.
20. **Unknown/`mj-*` namespaced elements** in the body are Nodes and keep their prefix (B11).

Summary for planners:
- The big three are section/wrapper (shared, 629 lines), carousel (540 + 254, mostly CSS generation) and hero (399).
- Medium work: column/group, social/social-element, accordion family, navbar, image, divider.
- Trivial: text, button, table, spacer, raw, comment, text, node.
- Port the cross-cutting pieces first (attribute lookup order, Tag builder ordering, f32 formatting, id counter, header sets).
