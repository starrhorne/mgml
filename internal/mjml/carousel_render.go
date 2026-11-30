package mjml

import (
	"fmt"
	"strings"

	"github.com/starrhorne/mgml/internal/units"
)

// mj-carousel and mj-carousel-image renderers (mj_carousel/render.rs,
// mj_carousel_image/render.rs).

const (
	carouselDefaultIconWidth             = "44px"
	carouselDefaultLeftIcon              = "https://i.imgur.com/xTh3hln.png"
	carouselDefaultRightIcon             = "https://i.imgur.com/os7o9kz.png"
	carouselDefaultTbHoverBorderColor    = "#fead0d"
	carouselDefaultTbSelectedBorderColor = "#cccccc"
)

var mjCarouselDefaults = map[string]string{
	"align":                    "center",
	"border-radius":            "6px",
	"icon-width":               carouselDefaultIconWidth,
	"left-icon":                carouselDefaultLeftIcon,
	"right-icon":               carouselDefaultRightIcon,
	"thumbnails":               "visible",
	"tb-border":                "2px solid transparent",
	"tb-border-radius":         "6px",
	"tb-hover-border-color":    carouselDefaultTbHoverBorderColor,
	"tb-selected-border-color": carouselDefaultTbSelectedBorderColor,
}

type mjCarouselRenderer struct {
	base
	e  *MjCarousel
	id string
}

func (e *MjCarousel) newRenderer(ctx *renderContext) renderer {
	r := &mjCarouselRenderer{e: e, id: ctx.newID()}
	r.init(r, ctx)
	return r
}

func (r *mjCarouselRenderer) tag() string                       { return TagMjCarousel }
func (r *mjCarouselRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjCarouselRenderer) defaultAttribute(k string) Opt[string] {
	if v, ok := mjCarouselDefaults[k]; ok {
		return Some(v)
	}
	return Opt[string]{}
}

func (r *mjCarouselRenderer) getWidth() Opt[units.Size] {
	if r.containerWidth.OK {
		return Some(units.PixelSize(float32(r.containerWidth.V)))
	}
	return Opt[units.Size]{}
}

func (r *mjCarouselRenderer) images() []*MjCarouselImage {
	var out []*MjCarouselImage
	for _, ch := range r.e.Children {
		if img, ok := ch.(*MjCarouselImage); ok {
			out = append(out, img)
		}
	}
	return out
}

func (r *mjCarouselRenderer) thumbnailsWidth(count int) units.Pixel {
	if count == 0 {
		return 0
	}
	if w := r.attrPixel("tb-width"); w.OK {
		return w.V
	}
	if r.containerWidth.OK {
		v := float32(r.containerWidth.V) / float32(count)
		if v < 110 {
			return units.Pixel(v)
		}
		return 110
	}
	return 0
}

// imageRenderer builds a child image renderer with the carousel extras.
func (r *mjCarouselRenderer) imageRenderer(img *MjCarouselImage) *mjCarouselImageRenderer {
	ir := img.newRenderer(r.ctx).(*mjCarouselImageRenderer)
	ir.addExtraAttribute("carousel-id", r.id)
	for _, k := range []string{"border-radius", "tb-border", "tb-border-radius"} {
		if v := r.attr(k); v.OK {
			ir.addExtraAttribute(k, v.V)
		}
	}
	return ir
}

func (r *mjCarouselRenderer) renderRadios(c *renderCursor) {
	for i, img := range r.images() {
		ir := r.imageRenderer(img)
		ir.setIndex(i)
		ir.renderRadio(c.buf)
	}
}

func (r *mjCarouselRenderer) renderThumbnails(c *renderCursor) {
	if !r.attrEquals("thumbnails", "visible") {
		return
	}
	imgs := r.images()
	width := r.thumbnailsWidth(len(imgs))
	for i, img := range imgs {
		ir := r.imageRenderer(img)
		ir.setIndex(i)
		ir.setContainerWidth(Some(width))
		ir.renderThumbnail(c.buf)
	}
}

func (r *mjCarouselRenderer) renderControls(b *buffer, direction, icon string, count int) {
	var iconWidth Opt[string]
	if s := r.attrSize("icon-width"); s.OK {
		iconWidth = Some(units.FormatF32(s.V.Value()))
	}
	div := tagDiv().
		addStyle("display", "none").
		addStyle("mso-hide", "all").
		addClass("mj-carousel-" + direction + "-icons")
	td := tagTd().
		addStyle("font-size", "0px").
		addStyle("display", "none").
		addStyle("mso-hide", "all").
		addStyle("padding", "0px").
		addClass("mj-carousel-" + r.id + "-icons-cell")
	td.open(b)
	div.open(b)
	for i := 0; i < count; i++ {
		img := newTag("img").
			addStyle("display", "block").
			maybeStyle("width", r.attr("icon-width")).
			addStyle("height", "auto").
			addAttr("src", icon).
			addAttr("alt", direction).
			maybeAttr("width", iconWidth)
		label := newTag("label").
			addAttr("for", fmt.Sprintf("mj-carousel-%s-radio-%d", r.id, i+1)).
			addClass("mj-carousel-" + direction).
			addClass(fmt.Sprintf("mj-carousel-%s-%d", direction, i+1))
		label.open(b)
		img.closed(b)
		label.close(b)
	}
	div.close(b)
	td.close(b)
}

func (r *mjCarouselRenderer) renderImages(c *renderCursor) {
	div := tagDiv().addClass("mj-carousel-images")
	td := tagTd().addStyle("padding", "0px")
	td.open(c.buf)
	div.open(c.buf)
	index := 0
	for _, ch := range r.e.Children {
		img, ok := ch.(*MjCarouselImage)
		if !ok {
			ch.newRenderer(r.ctx).render(c)
			continue
		}
		ir := r.imageRenderer(img)
		ir.setIndex(index)
		ir.setContainerWidth(r.containerWidth)
		ir.render(c)
		index++
	}
	div.close(c.buf)
	td.close(c.buf)
}

func (r *mjCarouselRenderer) renderCarousel(c *renderCursor, count int) {
	tr, tbody := tagTr(), tagTbody()
	table := tagTablePresentation().
		addStyle("caption-side", "top").
		addStyle("display", "table-caption").
		addStyle("table-layout", "fixed").
		addStyle("width", "100%").
		addAttr("width", "100%").
		addClass("mj-carousel-main")
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	r.renderControls(c.buf, "previous", r.attr("left-icon").Or(carouselDefaultLeftIcon), count)
	r.renderImages(c)
	r.renderControls(c.buf, "next", r.attr("right-icon").Or(carouselDefaultRightIcon), count)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
}

func (r *mjCarouselRenderer) renderFallback(c *renderCursor) {
	imgs := r.images()
	if len(imgs) == 0 {
		return
	}
	ir := r.imageRenderer(imgs[0])
	ir.setContainerWidth(r.containerWidth)
	c.buf.startMsoConditional()
	ir.render(c)
	c.buf.endConditional()
}

// carouselStyle is helper/style.rs Style.
type carouselStyle struct{ selectors, content []string }

func (s *carouselStyle) sel(v string) *carouselStyle { s.selectors = append(s.selectors, v); return s }
func (s *carouselStyle) add(v string) *carouselStyle { s.content = append(s.content, v); return s }
func (s *carouselStyle) String() string {
	return strings.Join(s.selectors, ",\n") + " { " + strings.Join(s.content, "\n") + " }"
}

func (r *mjCarouselRenderer) renderStyle(length int) Opt[string] {
	if length == 0 {
		return Opt[string]{}
	}
	id := r.id
	rep := strings.Repeat
	var out []string
	push := func(s *carouselStyle) { out = append(out, s.String()) }
	push((&carouselStyle{}).sel(".mj-carousel").
		add("-webkit-user-select: none;").
		add("-moz-user-select: none;").
		add("user-select: none;"))
	push((&carouselStyle{}).sel(fmt.Sprintf(".mj-carousel-%s-icons-cell", id)).
		add("display: table-cell !important;").
		add(fmt.Sprintf("width: %s !important;", r.attr("icon-width").Or(carouselDefaultIconWidth))))
	push((&carouselStyle{}).sel(".mj-carousel-radio").sel(".mj-carousel-next").sel(".mj-carousel-previous").
		add("display: none !important;"))
	push((&carouselStyle{}).sel(".mj-carousel-thumbnail").sel(".mj-carousel-next").sel(".mj-carousel-previous").
		add("touch-action: manipulation;"))

	s := &carouselStyle{}
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-radio:checked %s+ .mj-carousel-content .mj-carousel-image", id, rep("+ * ", i)))
	}
	push(s.add("display: none !important;"))

	s = &carouselStyle{}
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-radio-%d:checked %s+ .mj-carousel-content .mj-carousel-image-%d", id, i+1, rep("+ * ", length-i-1), i+1))
	}
	push(s.add("display: block !important;"))

	s = (&carouselStyle{}).sel(".mj-carousel-previous-icons").sel(".mj-carousel-next-icons")
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-radio-%d:checked %s+ .mj-carousel-content .mj-carousel-next-%d", id, i+1, rep("+ * ", length-i-1), (i+1)%length+1))
	}
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-radio-%d:checked %s+ .mj-carousel-content .mj-carousel-previous-%d", id, i+1, rep("+ * ", length-i-1), (i+length-1)%length+1))
	}
	push(s.add("display: block !important;"))

	s = &carouselStyle{}
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-radio-%d:checked %s+ .mj-carousel-content .mj-carousel-%s-thumbnail-%d", id, i+1, rep("+ * ", length-i-1), id, i+1))
	}
	push(s.add(fmt.Sprintf("border-color: %s !important;", r.attr("tb-selected-border-color").Or(carouselDefaultTbSelectedBorderColor))))

	s = &carouselStyle{}
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-radio-%d:checked %s+ .mj-carousel-content .mj-carousel-%s-thumbnail", id, i+1, rep("+ * ", length-i-1), id))
	}
	push(s.add("display: inline-block !important;"))

	push((&carouselStyle{}).sel(".mj-carousel-image img + div").sel(".mj-carousel-thumbnail img + div").
		add("display: none !important;"))

	s = &carouselStyle{}
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-thumbnail:hover %s+ .mj-carousel-main .mj-carousel-image", id, rep("+ * ", length-i-1)))
	}
	push(s.add("display: none !important;"))

	push((&carouselStyle{}).sel(".mj-carousel-thumbnail:hover").
		add(fmt.Sprintf("border-color: %s !important;", r.attr("tb-hover-border-color").Or(carouselDefaultTbHoverBorderColor))))

	s = &carouselStyle{}
	for i := 0; i < length; i++ {
		s.sel(fmt.Sprintf(".mj-carousel-%s-thumbnail-%d:hover %s+ .mj-carousel-main .mj-carousel-image-%d", id, i+1, rep("+ * ", length-i-1), i+1))
	}
	push(s.add("display: block !important;"))

	out = append(out,
		".mj-carousel noinput { display:block !important; }",
		".mj-carousel noinput .mj-carousel-image-1 { display: block !important;  }",
		".mj-carousel noinput .mj-carousel-arrows, .mj-carousel noinput .mj-carousel-thumbnails { display: none !important; }",
		"[owa] .mj-carousel-thumbnail { display: none !important; }",
		fmt.Sprintf(`
        @media screen, yahoo {
            .mj-carousel-%s-icons-cell,
            .mj-carousel-previous-icons,
            .mj-carousel-next-icons {
                display: none !important;
            }

            .mj-carousel-%s-radio-1:checked %s+ .mj-carousel-content .mj-carousel-%s-thumbnail-1 {
                border-color: transparent;
            }
        }
        `, id, id, rep("+ *", length-1), id))
	return Some(strings.Join(out, "\n"))
}

func (r *mjCarouselRenderer) render(c *renderCursor) {
	count := len(r.images())
	c.header.maybeAddStyle(r.renderStyle(count))
	inner := tagDiv().
		addStyle("display", "table").
		addStyle("width", "100%").
		addStyle("table-layout", "fixed").
		addStyle("text-align", "center").
		addStyle("font-size", "0px").
		addClass("mj-carousel-content").
		addClass("mj-carousel-" + r.id + "-content")
	div := tagDiv().addClass("mj-carousel")
	c.buf.startMsoNegationConditional()
	div.open(c.buf)
	r.renderRadios(c)
	inner.open(c.buf)
	r.renderThumbnails(c)
	r.renderCarousel(c, count)
	inner.close(c.buf)
	div.close(c.buf)
	c.buf.endNegationConditional()
	r.renderFallback(c)
}

type mjCarouselImageRenderer struct {
	base
	extras
	e *MjCarouselImage
}

func (e *MjCarouselImage) newRenderer(ctx *renderContext) renderer {
	r := &mjCarouselImageRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjCarouselImageRenderer) tag() string                       { return TagMjCarouselImage }
func (r *mjCarouselImageRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }
func (r *mjCarouselImageRenderer) addExtraAttribute(k, v string)     { r.extras.addExtraAttribute(k, v) }
func (r *mjCarouselImageRenderer) rawExtraAttribute(k string) Opt[string] {
	return r.extras.rawExtraAttribute(k)
}

func (r *mjCarouselImageRenderer) defaultAttribute(k string) Opt[string] {
	if k == "target" {
		return Some("_blank")
	}
	return Opt[string]{}
}

// carouselID formats s with the carousel-id extra, or None.
func (r *mjCarouselImageRenderer) carouselID(f func(id string) string) Opt[string] {
	if id, ok := r.extras.m["carousel-id"]; ok {
		return Some(f(id))
	}
	return Opt[string]{}
}

func (r *mjCarouselImageRenderer) radioID() Opt[string] {
	return r.carouselID(func(id string) string { return fmt.Sprintf("mj-carousel-%s-radio-%d", id, r.index+1) })
}

func (r *mjCarouselImageRenderer) renderRadio(b *buffer) {
	t := newTag("input").
		addStyle("display", "none").
		addStyle("mso-hide", "all").
		addClass("mj-carousel-radio").
		maybeClass(r.carouselID(func(id string) string { return "mj-carousel-" + id + "-radio" })).
		maybeClass(r.radioID())
	if r.index == 0 {
		t.addAttr("checked", "checked")
	}
	t.addAttr("type", "radio").
		maybeAttr("name", r.carouselID(func(id string) string { return "mj-carousel-radio-" + id })).
		maybeAttr("id", r.radioID())
	t.closed(b)
}

func (r *mjCarouselImageRenderer) thumbnailWidth() Opt[units.Pixel] {
	if w := r.attrPixel("tb-width"); w.OK {
		return w
	}
	return r.containerWidth
}

func (r *mjCarouselImageRenderer) renderThumbnail(b *buffer) {
	tw := r.thumbnailWidth()
	src := r.attr("thumbnails-src")
	if !src.OK {
		src = r.attr("src")
	}
	img := newTag("img").
		addStyle("display", "block").
		addStyle("width", "100%").
		addStyle("height", "auto").
		maybeAttr("src", src).
		maybeAttr("alt", r.attr("alt"))
	if tw.OK {
		img.addAttr("width", units.FormatF32(float32(tw.V)))
	}
	label := newTag("label").maybeAttr("for", r.radioID())
	link := newTag("a").
		maybeStyle("border", r.attr("tb-border")).
		maybeStyle("border-radius", r.attr("tb-border-radius")).
		addStyle("display", "inline-block").
		addStyle("overflow", "hidden").
		addAttr("href", fmt.Sprintf("#%d", r.index+1)).
		maybeAttr("target", r.attr("target")).
		addClass("mj-carousel-thumbnail").
		maybeClass(r.carouselID(func(id string) string { return "mj-carousel-" + id + "-thumbnail" })).
		maybeClass(r.carouselID(func(id string) string { return fmt.Sprintf("mj-carousel-%s-thumbnail-%d", id, r.index+1) })).
		maybeSuffixedClass(r.attr("css-class"), "thumbnail")
	if tw.OK {
		link.addStyle("width", tw.V.String())
	}
	link.open(b)
	label.open(b)
	img.closed(b)
	label.close(b)
	link.close(b)
}

func (r *mjCarouselImageRenderer) render(c *renderCursor) {
	img := newTag("img").
		maybeStyle("border-radius", r.attr("border-radius")).
		addStyle("display", "block")
	if r.containerWidth.OK {
		img.addStyle("width", r.containerWidth.V.String())
	}
	img.addStyle("max-width", "100%").
		addStyle("height", "auto").
		addAttr("border", "0").
		maybeAttr("alt", r.attr("alt")).
		maybeAttr("src", r.attr("src")).
		maybeAttr("title", r.attr("title"))
	if r.containerWidth.OK {
		img.addAttr("width", units.FormatF32(float32(r.containerWidth.V)))
	}
	div := tagDiv()
	if r.index != 0 {
		div.addStyle("display", "none").addStyle("mso-hide", "all")
	}
	div.addClass("mj-carousel-image").
		addClass(fmt.Sprintf("mj-carousel-image-%d", r.index+1)).
		maybeClass(r.attr("css-class"))
	div.open(c.buf)
	if href := r.attr("href"); href.OK {
		link := newTag("a").
			addAttr("href", href.V).
			maybeAttr("rel", r.attr("rel")).
			addAttr("target", "_blank")
		link.open(c.buf)
		img.closed(c.buf)
		link.close(c.buf)
	} else {
		img.closed(c.buf)
	}
	div.close(c.buf)
}
