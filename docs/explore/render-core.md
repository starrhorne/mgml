# Render core: byte-exact map for the Go port

Paths relative to tools/goldengen/vendor/mrml/packages/mrml-core/src.

## 0. Build config
- goldengen builds mrml with features parse, render, json, print, local-loader. css-inline is OFF, so mj_head/render.rs uses the non-css-inline render_styles. mj-style inline="inline" renders as a normal <style> (D4, D21).
- goldengen calls Mjml::render directly (goldengen/src/main.rs:790-796). Root::render is unused, so comments around <mjml> are never rendered.
- All maps are IndexMap and all sets IndexSet (prelude/hash.rs). Map insert of an existing key replaces the value and keeps the first position. Set insert of an existing value is a no-op.

## 1. Render machinery (prelude/render/)

### 1.1 Types (mod.rs)
- Generator(AtomicU16): next_id() = format!("{id:0>8}") (mod.rs:28-36). Starts at 0, one per RenderContext (per Mjml::render). Output 00000000, 00000001... Only the carousel uses it.
- RenderContext{options, header: Header (immutable, from mj-head), generator} (mod.rs:38-52).
- RenderCursor{buffer: RenderBuffer, header: VariableHeader} (mod.rs:55). The VariableHeader is the mutable accumulator (used fonts, media queries, styles). It is filled while the body renders and consumed when the head renders.
- Renderer<Element,Extra>{context, element, container_width: Option<Pixel>, siblings=1, raw_siblings=0, index=0, extra} (mod.rs:60-87).
- Render trait setters are no-ops by default: set_container_width, set_index, set_siblings, set_raw_siblings, add_extra_attribute (mod.rs:237-247). maybe_add_extra_attribute calls add_extra_attribute only if Some. A component honours only the setters it overrides (mj-text ignores container_width; mj-include-body ignores parent siblings).
- Renderable::is_raw() defaults false. True only for Comment, Text, MjRaw (comment/render.rs:20, text/render.rs:16, mj_raw/render.rs:47). Node (raw HTML element) is NOT raw. MjInclude (body) is NOT raw. Raw children are not wrapped in the Outlook <td> and do not count in non_raw_siblings.
- Error enum (UnknownFragment, Format) can be ignored in Go; B1 removed UnknownFragment from the carousel.

### 1.2 Context passing
- mj-body (mj_body/render.rs:44-65): children get set_container_width(width), set_index(i), set_raw_siblings(count of is_raw children), set_siblings(len). width = Pixel::from_str(attribute("width")) via an inherent method that shadows the trait one (Pixel-only). Default "600px". Unitless "600" gives None, so all widths are dropped (D22). attribute() is used, so width from mj-all or mj-class applies.
- Section and wrapper (mj_section/render.rs:213-380, mj_wrapper/render.rs): current_width = container - hborder - hpadding (Option, None if container None). Each child gets set_siblings(children.len()), set_raw_siblings(count is_raw), set_container_width(current_width). Raw children render directly; non-raw are wrapped in the Outlook td (1.5). An mj-include child counts as one non-raw sibling.
- Column (mj_column/render.rs:11-100): non_raw_siblings = siblings - raw_siblings (usize).
  - current_width (passed to children): None if container None. all_paddings = hpadding + hborder + inner_border_left + inner_border_right. w = attribute_as_size("width") or Size::pixel(parent / non_raw as f32). If w is Percent the result is parent*pc/100 - all_paddings, else w.value() - all_paddings (Raw treated as px).
  - get_parsed_width = attribute_as_size("width") or Size::percent(100.0/non_raw as f32).
  - get_column_class = "mj-column-per-{value}" for Percent, else "mj-column-px-{value}" (Pixel or Raw). value is the f32 {} of .value(); then every '.' becomes '-'. Unparsable width falls back to the default percent. Raw width="200" gives class mj-column-px-200 and media-query size "200" with no unit (D22).
  - get_width_as_pixel: Percent gives "{container*pc/100}px". Otherwise parsed_width.to_string(). No container gives "100%".
  - Mobile-width logic: mj_column/render.rs:55-75.
- Group (mj_group/render.rs:8-35): same current_width formula as column. Class order differs: classname then mj-outlook-group-fix (column is the reverse). It sets extra attribute mobile-width on columns (:93).
- Hero (mj_hero/render.rs:47): inner width = container - hpadding.
- Image (mj_image/render.rs:17-37): box = container - hborder - hpadding. content = min(attribute_as_pixel("width"), box); no width gives box; no container gives the width as given.
- Divider outlook width (mj_divider/render.rs:43-57): Percent gives (container - hpad)*pc/100; Pixel gives the value; otherwise container - hpad.
- mj-raw (mj_raw/render.rs:30-45): per child set_index(i), set_siblings(children.len()), set_raw_siblings(children.len()), container width = its own.
- MjIncludeBody (mj_include/body/render.rs:46-82): raw_attribute and default_attribute return None, no tag(). Ignores parent index/siblings. Recomputes siblings = own children len and raw_siblings from own children; passes its container width down.

### 1.3 Buffer (buffer.rs)
- RenderBuffer is a plain String, with no indentation or newline logic. Newlines come only from literals.
- push_attribute(key,value) writes " " + key + "=" + quoted value. &str value uses write_attribute_value. Option<&str> (Node only): Some writes name="v", None writes the bare name. Classes and Styles go through {:?}, whose custom Debug also uses write_attribute_value.
- write_attribute_value (prelude/mod.rs:49-61): '"' + value with every '"' replaced by "&quot;" + '"'. Nothing else is escaped. Applied to all rendered attribute values (Tag attributes, class, style, Node attributes, html/xmlns attributes, mj-font <link href>) per B3. NOT applied to @import url(...), title, preview, mj-style content.
- open_tag(t)="<t"; close_tag()=">"; closed_tag()=" />" (leading space); end_tag(t)="</t>".
- Conditional literals (buffer.rs:103-108):
  - start_conditional_tag: <!--[if mso | IE]>
  - start_mso_conditional_tag: <!--[if mso]>
  - end_conditional_tag: <![endif]-->
  - start_negation_conditional_tag: <!--[if !mso | IE]><!-->
  - start_mso_negation_conditional_tag: <!--[if !mso]><!-->
  - end_negation_conditional_tag: <!--<![endif]-->

### 1.4 Tag builder (tag.rs)
- Tag{name, attributes: Map, classes: Set<String>, styles: Vec<(name,value)>}.
- Output order is fixed (tag.rs:304-317): <name, then all attributes in insertion order, then class="..." if the set is non-empty, then style="..." if the vec is non-empty. Call order of add_class/add_style vs add_attribute never matters. An attribute literally named class/style added via add_attribute lands in the attribute section (mj-body and hero do this). add_attribute on an existing key replaces the value in place.
- Classes: ordered set, duplicates dropped keeping the first position. Joined by one space and NOT split (css-class="a b" is one entry). css-class="" yields entry "", giving class="" if alone. add_suffixed_class(v,s) pushes "{v}-{s}" (whole value suffixed, e.g. "a b-outlook").
- Styles: Vec, no dedup. Each declaration is "name:value;" with no space. maybe_add_style(n,None) is skipped. Some("") is NOT skipped and gives "font-family:;" (golden content/fonts/empty-value). Same for attributes: only None is skipped; Some("") gives name="".
- Constructors: table(); table_borderless() = border="0" cellpadding="0" cellspacing="0"; table_presentation() = borderless + role="presentation"; tbody, tr, td, div.
- render_open "<tag attrs>"; render_close "</tag>"; render_closed "<tag attrs />"; render_text open+raw text+close.

### 1.5 Outlook td wrapper in section/wrapper children (mj_section/render.rs:339-358)
For each non-raw child: start_conditional_tag; td = child.set_style("td-outlook", Tag::td()) + maybe_add_attribute("align", child.attribute("align")) + maybe_add_suffixed_class(child.attribute("css-class"), "outlook"); td.render_open; end_conditional_tag; child; start_conditional_tag; td.render_close; end_conditional_tag. set_style(name,tag) is a no-op by default; column and group override "td-outlook" (vertical-align?, width: get_width_as_pixel).

### 1.6 Generic Node, Text, Comment
- Node (node/render.rs): "<tag", attributes in source order via Option<&str> push_attribute (valueless = bare name; value gets " escaped). No children: if is_void_element(tag) or tag contains ':' writes " />", else ">" + "</tag>". With children: ">" + children (each gets only set_index) + "</tag>". is_void_element list is at prelude/mod.rs:63+ (area, base, br, col, embed, hr, img, ...).
- Text renders raw inner_str. Comment renders "<!--"+text+"-->" unless disable_comments (then nothing). ConditionalComment renders stored text verbatim always.
- disable_comments affects only Comment nodes. Head comments are never rendered; only mj-raw children in the head.

### 1.7 Header (header.rs)
Immutable Header::new (:127-157):
- attributes_all / attributes_class / attributes_element from head.build_attributes_*().
- breakpoint: last mj-breakpoint -> Pixel::from_str(width); any failure gives 480px.
- font_families from build_font_families().
- preview: head.preview().content() (String). title: head.title().content().
- lang/dir from <mjml> attributes; default "und" and "auto" (mjml/mod.rs:31-37); an explicit empty value stays "".

Builders (mj_head/render.rs:41-107): iterate head.children in order; each child contributes its mj-attributes, then (if the child is an mj-include of kind mjml) the include's mj-attributes. Valueless attributes skipped. all: later replaces earlier. class/element: entry(name).or_default().insert(k,v), later replaces per (name,key) and merges across repeated names. mj-class "name" is excluded. build_font_families: each head child mj-font gives (name,href); mj-include of ANY kind adds its mj-font children; collected into a Map, so duplicate name means last href wins (D19).

head.title()/preview()/breakpoint() take the LAST element, looking through mjml-kind includes (mj_head/mod.rs:31-89). MjTitle.content() is raw (no trim/decode). MjPreview.content() is the concatenation of Text children (comments dropped), raw.

breakpoint().lower() = if v<=1 {0} else {v-1} (Pixel::lower), used by image/navbar styles.

VariableHeader: used_font_families Set<String> (first-use order); media_queries Map<String,Size> (repeat class replaces size); styles Set<string> (exact-string dedup, insertion order).

Font parsing (header.rs:8-38,54-79): add_font_families: if value contains "&quot;", replace all with '"' first (B3 printer round-trip). parse_font_families splits on ',' only outside quotes: first ' or " opens a quote, only the same char closes it; the other quote char and commas inside are literal. Tokens trimmed; unwrap_quotes strips one layer, first '...' else "..." only if the token starts and ends with it; empty tokens dropped. Each token inserted into the used set (case-sensitive).

### 1.8 RenderOptions (options.rs)
disable_comments; social_icon_origin Option (None means the component default); fonts HashMap (lookup only, never iterated, so map order is irrelevant). Defaults: Open Sans, Droid Sans, Lato, Roboto, Ubuntu -> https://fonts.googleapis.com/css?family=<Name with spaces as '+'>:300,400,500,700.

## 2. Attribute resolution
Render::attribute(key) (mod.rs:199-227), first hit returns:
1. raw_attribute(key): inline, Some only if the attribute has a value (valueless gives None). Empty "" is a hit.
2. raw_extra_attribute(key): parent-pushed via add_extra_attribute (Map, later add replaces).
3. mj-class: raw_attribute("mj-class") (inline only), split on a single ' ', each piece trim()med; for each piece in order header.attribute_class(piece,key); FIRST class defining the key wins. Empty pieces look up class "".
4. header.attribute_element(self.tag(), key), only if tag() is Some. mj-body has no tag(), so per-tag defaults are ignored (D20).
5. header.attribute_all(key).
6. default_attribute(key).

attribute_exists = attribute().is_some() (true for defaults/mj-all too). attribute_equals is exact string equality.
Typed accessors (mod.rs:104-117): attribute_as_pixel/size/spacing = parse(attribute(name)).ok(). A parse failure gives None with no fall-through to later layers (the failing value already won precedence).
raw_attribute is used directly by some components, which then ignore mj-class/mj-attributes (per-component).
Parent propagation via extras: mj-social to elements, mj-accordion to title/text/element, mj-carousel to images, mj-navbar to links (navbar-base-url etc.), mj-group (mobile-width). Extras beat mj-class/mj-attributes/mj-all (D20).
css-class is attribute "css-class" resolved normally (mj-class can supply it); one string, not split; used as one class entry, suffixed, or as mj-body's class attribute.

Derived getters (mod.rs:127-193):
- get_border_left = Pixel::from_border(attribute("border-left")) or else Pixel::from_border(attribute("border")); same for right. Falls back to border when border-left fails to parse (e.g. "none"). from_border takes the first whitespace token (split_whitespace().next()) and Pixel::from_str; keywords give None; a bare "0" is OK.
- get_inner_border_left/right likewise with inner-border-left/-right, falling back to inner-border.
- get_border_horizontal = left.unwrap_or(0)+right.unwrap_or(0) (f32).
- get_padding_top = attribute_as_pixel("padding-top") or else attribute_as_spacing("padding").top(); same for bottom/left/right. A side that fails to parse (e.g. "10%") falls through to the padding shorthand. horizontal = left+right (unwrap_or 0); vertical = top+bottom.
- get_width default = attribute_as_size("width"); mj-body shadows it (Pixel); column and group have their own.

## 3. Units (helper/size.rs, spacing.rs, style.rs)
Parsing:
- Pixel::from_str: suffix "px" then f32 parse of the remainder (error on failure); else exactly "0" is 0px; else error. No trimming: " 10px", "10 px", "px", "0.0", "00", "0%" all fail.
- Percent::from_str: strip '%', f32 parse.
- Size::from_str: ends_with "px" gives Pixel; ends_with '%' gives Percent; else Raw(f32) via plain parse ("auto"/"abc" fail).
- Rust f32::from_str: optional sign; digits with optional '.' ("5." and ".5" OK); optional exponent; inf/infinity/nan case-insensitive; rejects hex, underscores, empty. Go ParseFloat also accepts hex floats and underscores, so pre-validate with [+-]?(inf|infinity|nan|(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?) case-insensitive; then ParseFloat(s,32).
- Spacing::from_str (spacing.rs:211-246): split(' ') on a literal single space only (tab or double space fails). 1 token = all four; 2 = [t,r,t,r]; 3 = [t,r,b,r]; 4+ = [t,r,b,l] (5th and later ignored). Each token via Pixel::from_str, so percent fails; one bad token fails all; "" fails. Order top,right,bottom,left.
Formatting:
- Pixel Display "{f32}px"; Percent "{f32}%"; Size::Raw "{f32}" (no unit).
- Rust {} for f32: shortest round-trip, never scientific (1e21 prints 1000000000000000000000); integral values print without a point (600; negative zero prints -0). Non-finite: NaN, inf, -inf.
- Go: strconv.FormatFloat(float64(v),'f',-1,32) matches finite values; special-case NaN/inf/-inf (Go gives +Inf/-Inf).
- Do all arithmetic in float32 with explicit float32(...) around each operation; on arm64 etc. Go may fuse a*b+c into FMA. Counts convert as f32 (parent / float32(nonRaw)). Examples: 33.333332%, 200.33331px, 199.9998.
- helper/style.rs Style renders selectors.join(",\n") + " { " + content.join("\n") + " }" (used by carousel/navbar-like components).

## 4. Fonts
- Registration happens when a component's render runs, BEFORE its children render:
  - mj-text (mj_text/render.rs:85), mj-button (:130), mj-table (:68): maybe_add_font_families(attribute("font-family")).
  - mj-accordion (update_header, also adds its CSS STYLE to header.styles), accordion-title, accordion-text, mj-navbar-link.
  - mj-social (:185): add_font_families(attribute("font-family").unwrap_or_default()).
  - NOT registered: mj-social-element, navbar ico-font-family, mj-raw, inline styles, mj-image, mj-divider, etc. (D19).
  - attribute() is used, so mj-attributes/mj-class/mj-all font-family values count. The accordion label uses only the element's own font-family (D20).
- Component defaults are per-component (mj-text defaults to "Ubuntu, Helvetica, Arial, sans-serif", which registers Ubuntu).
- Output (mj_head/render.rs:112-145), after the body is rendered: if no used families, nothing. Else per used name in first-use order: look in header.font_families() (mj-font) first, then options.fonts; unknown names silently skipped. A match appends render_font_link to links and render_font_import to imports. If both empty, nothing. Otherwise: <!--[if !mso]><!--> + links + (<style type="text/css"> + imports + </style> only if imports non-empty) + <!--<![endif]-->.
- Link: <link href= + write_attribute_value(href) + ` rel="stylesheet" type="text/css">` (quote escaping per B3). Import: @import url(HREF); unescaped. Two names with the same href both emit a link (no dedup).

## 5. Document skeleton

### 5.1 Mjml::render (mjml/render.rs:13-47,60-95)
1. Build Header and RenderContext.
2. Render the body into the buffer FIRST (so fonts, media queries and styles are collected). No <mj-body> writes the literal <body></body>.
3. Output starts with the literal <!doctype html> (lowercase, no newline).
4. <html lang="{lang}" dir="{dir}" xmlns="http://www.w3.org/1999/xhtml" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office"> (each value via write_attribute_value).
5. The head (real, or MjHead::default() when absent, giving an empty <title></title>).
6. The body string, then </html>. No trailing newline, no whitespace between pieces.

### 5.2 Head (mj_head/render.rs:344-374), exact sequence (no newlines between pieces except those inside STYLE_BASE)
<head><title>{title raw or empty}</title><!--[if !mso]><!--><meta http-equiv="X-UA-Compatible" content="IE=edge"><!--<![endif]--><meta http-equiv="Content-Type" content="text/html; charset=UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1">{STYLE_BASE}{fonts}{media queries}{styles}{mj-raw}</head>

STYLE_BASE: const at mj_head/render.rs:6-28 (copy it verbatim from the source; it begins with a newline and ends with a newline after <![endif]-->).

Media queries (:196-236), only if any registered: sort by class name, byte-wise String::cmp. bp = breakpoint Pixel Display (480px, 320.5px). Block 1: <style type="text/css">@media only screen and (min-width:{bp}) { then per class `.{c} { width:{size} !important; max-width:{size}; } ` then ` }</style>` (gives "; }  }"). {size} is Size Display (100%, 200px, or raw 200). Block 2: <style media="screen and (min-width:{bp})"> then per class `.moz-text-html .{c} { width:{size} !important; max-width:{size}; } ` then </style>.

Styles (:240-269): (1) if header.styles non-empty: one <style type="text/css"> + styles concatenated in insertion order with no separators + </style> (component CSS: image, carousel, navbar, accordion). (2) then every mj-style from head children (mj_style_iter :147-190), each as <style type="text/css"> + content.trim() (Unicode whitespace) + </style>. Order: per head child in order, first included styles (an mj-include of any kind: its mj-style children, plus, for a css-kind non-inline include, its Text children), then a direct mj-style. The inline attribute changes nothing; each is its own <style>; empty content still emits an empty tag.

mj-raw in head (:276-298): each mj-raw child (and mj-raw inside includes) renders raw. Plain head comments are NOT rendered.

### 5.3 Body (mj_body/render.rs)
<body + class attribute maybe_add_attribute("class", attribute("css-class")) + style="word-spacing:normal;[background-color:{bg};]" + > (background-color via attribute(), so mj-all/mj-class apply).
Then:
1. Preview if header.preview() is Some (even ""): literal <div style="display:none;font-size:1px;color:#ffffff;line-height:1px;max-height:0px;max-width:0px;opacity:0;overflow:hidden;"> + preview raw + </div>.
2. Content div, attributes in order: aria-label="{title}" (only if a title exists, even empty; " escaped), aria-roledescription="email", role="article", lang="{lang}", dir="{dir}", then style="word-spacing:normal;[background-color:...]", then >.
3. Children (context per 1.2), then </div></body>.
- lang/dir come from the <mjml> attributes via header, not mj-body (D21). mj-body default: width=600px only.

## 6. Porting checklist
1. Use ordered maps for tag attributes, mj-attributes layers, extras, used fonts, media queries, styles; media queries sorted at output.
2. Implement Tag exactly: attributes (replace in place), class set, style slice; output order attributes, class, style.
3. Typed getters return unset on parse failure, no fall-through to later layers, except padding sides (fall to padding shorthand) and borders (fall to border).
4. f32 throughout, Rust-compatible parse and format.
5. Body renders before head; font first-use order is body render order, each component registering before its children.
6. Only " becomes &quot; in attribute values; nothing else is escaped anywhere in the core.
