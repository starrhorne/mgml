package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjHero parses MjHero (generic component, body children).
func parseMjHero(c *cursor, tag token) (*MjHero, error) {
	e := &MjHero{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjHero) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjHero, &e.Attributes, e.Children)
}
func (e *MjHero) print(p *printer) { printComponent(p, TagMjHero, &e.Attributes, e.Children) }

func decodeMjHero(v jsonx.Value) (*MjHero, error) {
	e := &MjHero{}
	if err := decodeElement(v, TagMjHero, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjHero) isRaw() bool { return false }

type mjHeroRenderer struct {
	base
	e *MjHero
}

func (e *MjHero) newRenderer(ctx *renderContext) renderer {
	r := &mjHeroRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjHeroRenderer) tag() string                       { return TagMjHero }
func (r *mjHeroRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjHeroRenderer) defaultAttribute(k string) Opt[string] {
	switch k {
	case "background-color":
		return Some("#ffffff")
	case "background-position":
		return Some("center center")
	case "height":
		return Some("0px")
	case "mode":
		return Some("fixed-height")
	case "padding":
		return Some("0px")
	case "vertical-align":
		return Some("top")
	}
	return Opt[string]{}
}

func (r *mjHeroRenderer) containerWidthString() Opt[string] {
	if r.containerWidth.OK {
		return Some(r.containerWidth.V.String())
	}
	return Opt[string]{}
}

func (r *mjHeroRenderer) innerContainerWidth() Opt[units.Pixel] {
	if !r.containerWidth.OK {
		return Opt[units.Pixel]{}
	}
	return Some(units.Pixel(float32(r.containerWidth.V) - float32(paddingHorizontal(r))))
}

func (r *mjHeroRenderer) background() Opt[string] {
	url, color, pos := r.attr("background-url"), r.attr("background-color"), r.attr("background-position")
	if url.OK && color.OK && pos.OK {
		return Some(color.V + " url('" + url.V + "') no-repeat " + pos.V + " / cover")
	}
	return color
}

func (r *mjHeroRenderer) styleHero(t *Tag) *Tag {
	return t.maybeStyle("background", r.background()).
		maybeStyle("background-position", r.attr("background-position")).
		addStyle("background-repeat", "no-repeat").
		maybeStyle("padding", r.attr("padding")).
		maybeStyle("padding-top", r.attr("padding-top")).
		maybeStyle("padding-right", r.attr("padding-right")).
		maybeStyle("padding-bottom", r.attr("padding-bottom")).
		maybeStyle("padding-left", r.attr("padding-left")).
		maybeStyle("vertical-align", r.attr("vertical-align"))
}

func (r *mjHeroRenderer) renderChildren(c *renderCursor) {
	siblings := len(r.e.Children)
	raw := countRaw(r.e.Children)
	inner := r.innerContainerWidth()
	for i, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		cr.setIndex(i)
		cr.setSiblings(siblings)
		cr.setRawSiblings(raw)
		cr.setContainerWidth(inner)
		if ch.isRaw() {
			cr.render(c)
			continue
		}
		tr := tagTr()
		td := tagTd().
			maybeStyle("background", attr(cr, "container-background-color")).
			addStyle("font-size", "0px").
			maybeStyle("padding", attr(cr, "padding")).
			maybeStyle("padding-top", attr(cr, "padding-top")).
			maybeStyle("padding-right", attr(cr, "padding-right")).
			maybeStyle("padding-bottom", attr(cr, "padding-bottom")).
			maybeStyle("padding-left", attr(cr, "padding-left")).
			addStyle("word-break", "break-word").
			maybeAttr("align", attr(cr, "align")).
			maybeAttr("background", attr(cr, "container-background-color")).
			maybeAttr("class", attr(cr, "css-class"))
		tr.open(c.buf)
		td.open(c.buf)
		cr.render(c)
		td.close(c.buf)
		tr.close(c.buf)
	}
}

func (r *mjHeroRenderer) renderContent(c *renderCursor) {
	inner := r.innerContainerWidth()
	table := tagTableBorderless()
	if inner.OK {
		table.addStyle("width", inner.V.String())
	}
	table.maybeAttr("align", r.attr("align"))
	if inner.OK {
		table.addAttr("width", units.FormatF32(float32(inner.V)))
	}
	tbody, tr, td := tagTbody(), tagTr(), tagTd()
	outlookInnerTd := tagTd().
		maybeStyle("background-color", r.attr("inner-background-color")).
		maybeStyle("padding", r.attr("inner-padding")).
		maybeStyle("padding-top", r.attr("inner-padding-top")).
		maybeStyle("padding-right", r.attr("inner-padding-right")).
		maybeStyle("padding-bottom", r.attr("inner-padding-bottom")).
		maybeStyle("padding-left", r.attr("inner-padding-left"))
	innerDiv := tagDiv().
		maybeStyle("background-color", r.attr("inner-background-color")).
		maybeStyle("float", r.attr("align")).
		addStyle("margin", "0px auto").
		maybeStyle("width", r.attr("width")).
		maybeAttr("align", r.attr("align")).
		addClass("mj-hero-content")
	innerTable := tagTablePresentation().addStyle("width", "100%").addStyle("margin", "0px")
	c.buf.startConditional()
	table.open(c.buf)
	tr.open(c.buf)
	outlookInnerTd.open(c.buf)
	c.buf.endConditional()
	innerDiv.open(c.buf)
	innerTable.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	innerTable.open(c.buf)
	tbody.open(c.buf)
	r.renderChildren(c)
	tbody.close(c.buf)
	innerTable.close(c.buf)
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	innerTable.close(c.buf)
	innerDiv.close(c.buf)
	c.buf.startConditional()
	outlookInnerTd.close(c.buf)
	tr.close(c.buf)
	table.close(c.buf)
	c.buf.endConditional()
}

func (r *mjHeroRenderer) renderModeFluid(c *renderCursor) {
	tdFluid := tagTd().addStyle("mso-padding-bottom-alt", "0")
	if h := r.attrSize("background-height"); h.OK {
		if w := r.attrSize("background-width"); w.OK {
			ratio := float32(h.V.V*100.0) / w.V.V
			tdFluid.addStyle("padding-bottom", units.FormatF32(units.Round(ratio))+"%")
		}
	}
	tdFluid.addStyle("width", "0.01%")
	td := r.styleHero(tagTd()).maybeAttr("background", r.attr("background-url"))
	tdFluid.closed(c.buf)
	td.open(c.buf)
	r.renderContent(c)
	td.close(c.buf)
	tdFluid.closed(c.buf)
}

func (r *mjHeroRenderer) renderModeFixed(c *renderCursor) {
	var height float32
	if h := r.attrPixel("height"); h.OK {
		height = float32(h.V)
	}
	height = height - float32(paddingVertical(r))
	hs := units.FormatF32(height)
	td := r.styleHero(tagTd()).
		addStyle("height", hs+"px").
		maybeAttr("background", r.attr("background-url")).
		addAttr("height", hs)
	td.open(c.buf)
	r.renderContent(c)
	td.close(c.buf)
}

func (r *mjHeroRenderer) render(c *renderCursor) {
	cw := r.containerWidthString()
	outlookTable := tagTablePresentation().maybeStyle("width", cw).addAttr("align", "center")
	if r.containerWidth.OK {
		outlookTable.addAttr("width", units.FormatF32(float32(r.containerWidth.V)))
	}
	outlookTr := tagTr()
	outlookTd := tagTd().
		addStyle("line-height", "0").
		addStyle("font-size", "0").
		addStyle("mso-line-height-rule", "exactly")
	bgWidth := r.attr("background-width")
	if !bgWidth.OK {
		bgWidth = cw
	}
	vImage := newTag("v:image").
		addStyle("border", "0").
		maybeStyle("height", r.attr("background-height")).
		addStyle("mso-position-horizontal", "center").
		addStyle("position", "absolute").
		addStyle("top", "0").
		maybeStyle("width", bgWidth).
		addStyle("z-index", "-3").
		maybeAttr("src", r.attr("background-url")).
		addAttr("xmlns:v", "urn:schemas-microsoft-com:vml")
	div := tagDiv().
		addStyle("margin", "0 auto").
		maybeStyle("max-width", cw).
		maybeAttr("align", r.attr("align")).
		maybeClass(r.attr("css-class"))
	table := tagTablePresentation().addStyle("width", "100%")
	tbody := tagTbody()
	tr := tagTr().addStyle("vertical-align", "top")
	c.buf.startConditional()
	outlookTable.open(c.buf)
	outlookTr.open(c.buf)
	outlookTd.open(c.buf)
	vImage.closed(c.buf)
	c.buf.endConditional()
	div.open(c.buf)
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	if m := r.attr("mode"); m.OK && m.V == "fluid-height" {
		r.renderModeFluid(c)
	} else {
		r.renderModeFixed(c)
	}
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
	div.close(c.buf)
	c.buf.startConditional()
	outlookTd.close(c.buf)
	outlookTr.close(c.buf)
	outlookTable.close(c.buf)
	c.buf.endConditional()
}
