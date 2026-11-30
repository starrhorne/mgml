package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjImage parses MjImage (leaf, no depth).
func parseMjImage(c *cursor, tag token) (*MjImage, error) {
	e := &MjImage{}
	if err := parseLeafElement(c, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjImage) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjImage, &e.Attributes, nil)
}
func (e *MjImage) print(p *printer) { printComponent(p, TagMjImage, &e.Attributes, nil) }

func decodeMjImage(v jsonx.Value) (*MjImage, error) {
	e := &MjImage{}
	if err := decodeLeaf(v, TagMjImage, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjImage) isRaw() bool { return false }

type mjImageRenderer struct {
	base
	e *MjImage
}

func (e *MjImage) newRenderer(ctx *renderContext) renderer {
	r := &mjImageRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjImageRenderer) tag() string                       { return TagMjImage }
func (r *mjImageRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjImageRenderer) defaultAttribute(k string) Opt[string] {
	switch k {
	case "align":
		return Some("center")
	case "border":
		return Some("0")
	case "height":
		return Some("auto")
	case "padding":
		return Some("10px 25px")
	case "target":
		return Some("_blank")
	case "font-size":
		return Some("13px")
	}
	return Opt[string]{}
}

// isFluidOnMobile: only "true" parses as a Rust bool true (D22).
func (r *mjImageRenderer) isFluidOnMobile() bool { return r.attrEquals("fluid-on-mobile", "true") }

// isFullWidth: presence only (D22).
func (r *mjImageRenderer) isFullWidth() bool { return r.attrExists("full-width") }

func (r *mjImageRenderer) boxWidth() Opt[units.Pixel] {
	if !r.containerWidth.OK {
		return Opt[units.Pixel]{}
	}
	return Some(units.Pixel(float32(r.containerWidth.V) - float32(borderHorizontal(r)) - float32(paddingHorizontal(r))))
}

func (r *mjImageRenderer) contentWidth() Opt[units.Pixel] {
	if w := r.attrPixel("width"); w.OK {
		if b := r.boxWidth(); b.OK && !(float32(w.V) < float32(b.V)) {
			return b
		}
		return w
	}
	return r.boxWidth()
}

func pixelString(p Opt[units.Pixel]) Opt[string] {
	if !p.OK {
		return Opt[string]{}
	}
	return Some(p.V.String())
}

func pixelValueString(p Opt[units.Pixel]) Opt[string] {
	if !p.OK {
		return Opt[string]{}
	}
	return Some(units.FormatF32(float32(p.V)))
}

func (r *mjImageRenderer) renderImage(c *renderCursor) {
	height := "auto"
	if s := r.attrSize("height"); s.OK {
		height = units.FormatF32(s.V.Value())
	}
	img := newTag("img").
		maybeAttr("alt", r.attr("alt")).
		addAttr("height", height).
		maybeAttr("src", r.attr("src")).
		maybeAttr("srcset", r.attr("srcset")).
		maybeAttr("title", r.attr("title")).
		maybeAttr("width", pixelValueString(r.contentWidth())).
		maybeAttr("usemap", r.attr("usemap"))
	for _, k := range []string{"border", "border-left", "border-right", "border-top", "border-bottom", "border-radius"} {
		img.maybeStyle(k, r.attr(k))
	}
	img.addStyle("display", "block").
		addStyle("outline", "none").
		addStyle("text-decoration", "none").
		maybeStyle("height", r.attr("height")).
		maybeStyle("max-height", r.attr("max-height")).
		addStyle("width", "100%")
	if r.isFullWidth() {
		img.addStyle("min-width", "100%").addStyle("max-width", "100%")
	}
	img.maybeStyle("font-size", r.attr("font-size"))
	img.closed(c.buf)
}

func (r *mjImageRenderer) render(c *renderCursor) {
	c.header.addStyle("@media only screen and (max-width:" + r.ctx.header.breakpoint.Lower().String() + ") {\n" +
		"                table.mj-full-width-mobile { width: 100% !important; }\n" +
		"                td.mj-full-width-mobile { width: auto !important; }\n" +
		"            }\n            ")
	var class Opt[string]
	if r.isFluidOnMobile() {
		class = Some("mj-full-width-mobile")
	}
	table := tagTablePresentation()
	if r.isFullWidth() {
		table.addStyle("min-width", "100%").
			addStyle("max-width", "100%").
			maybeStyle("width", pixelString(r.contentWidth()))
	}
	table.addStyle("border-collapse", "collapse").
		addStyle("border-spacing", "0px").
		maybeClass(class)
	tbody, tr := tagTbody(), tagTr()
	td := tagTd()
	if !r.isFullWidth() {
		td.maybeStyle("width", pixelString(r.contentWidth()))
	}
	td.maybeClass(class)
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	if r.attrExists("href") {
		a := newTag("a").
			maybeAttr("href", r.attr("href")).
			maybeAttr("name", r.attr("name")).
			maybeAttr("rel", r.attr("rel")).
			maybeAttr("target", r.attr("target"))
		a.open(c.buf)
		r.renderImage(c)
		a.close(c.buf)
	} else {
		r.renderImage(c)
	}
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
}
