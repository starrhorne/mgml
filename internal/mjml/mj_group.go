package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjGroup parses MjGroup (generic component, body children).
func parseMjGroup(c *cursor, tag token) (*MjGroup, error) {
	e := &MjGroup{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjGroup) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjGroup, &e.Attributes, e.Children)
}
func (e *MjGroup) print(p *printer) { printComponent(p, TagMjGroup, &e.Attributes, e.Children) }

func decodeMjGroup(v jsonx.Value) (*MjGroup, error) {
	e := &MjGroup{}
	if err := decodeElement(v, TagMjGroup, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjGroup) isRaw() bool { return false }

type mjGroupRenderer struct {
	base
	e *MjGroup
}

func (e *MjGroup) newRenderer(ctx *renderContext) renderer {
	r := &mjGroupRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjGroupRenderer) tag() string                       { return TagMjGroup }
func (r *mjGroupRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjGroupRenderer) defaultAttribute(k string) Opt[string] {
	if k == "direction" {
		return Some("ltr")
	}
	return Opt[string]{}
}

func (r *mjGroupRenderer) currentWidth() Opt[units.Pixel] {
	return columnLikeCurrentWidth(r, r.containerWidth, r.siblings-r.rawSiblings)
}

func (r *mjGroupRenderer) getWidth() Opt[units.Size] {
	if w := r.currentWidth(); w.OK {
		return Some(units.PixelSize(float32(w.V)))
	}
	return Opt[units.Size]{}
}

func (r *mjGroupRenderer) setStyle(name string, t *Tag) {
	if name == "td-outlook" {
		t.maybeStyle("vertical-align", r.attr("vertical-align"))
		if w := r.currentWidth(); w.OK {
			t.addStyle("width", w.V.String())
		}
	}
}

func (r *mjGroupRenderer) renderChildren(c *renderCursor) {
	width := r.currentWidth()
	siblings := len(r.e.Children)
	raw := countRaw(r.e.Children)
	for i, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		cr.setIndex(i)
		cr.setSiblings(siblings)
		cr.setRawSiblings(raw)
		cr.setContainerWidth(width)
		cr.addExtraAttribute("mobile-width", "mobile-width")
		if ch.isRaw() {
			cr.render(c)
			continue
		}
		td := tagTd().
			maybeStyle("align", attr(cr, "align")).
			maybeStyle("vertical-align", attr(cr, "vertical-align"))
		if w := cr.getWidth(); w.OK {
			td.addStyle("width", w.V.String())
		} else {
			td.maybeStyle("width", attr(cr, "width"))
		}
		c.buf.startConditional()
		td.open(c.buf)
		c.buf.endConditional()
		cr.render(c)
		c.buf.startConditional()
		td.close(c.buf)
		c.buf.endConditional()
	}
}

func (r *mjGroupRenderer) render(c *renderCursor) {
	class, size := columnLikeClass(r.attrSize("width"), r.siblings-r.rawSiblings)
	c.header.addMediaQuery(class, size)
	div := tagDiv().
		addStyle("font-size", "0").
		addStyle("line-height", "0").
		addStyle("text-align", "left").
		addStyle("display", "inline-block").
		addStyle("width", "100%").
		maybeStyle("direction", r.attr("direction")).
		maybeStyle("background-color", r.attr("background-color")).
		maybeStyle("vertical-align", r.attr("vertical-align")).
		addClass(class).
		addClass("mj-outlook-group-fix").
		maybeClass(r.attr("css-class"))
	table := tagTablePresentation()
	if bg := r.attr("background-color"); bg.OK && bg.V != "none" {
		table.addAttr("bgcolor", bg.V)
	}
	tr := tagTr()
	div.open(c.buf)
	c.buf.startConditional()
	table.open(c.buf)
	tr.open(c.buf)
	c.buf.endConditional()
	r.renderChildren(c)
	c.buf.startConditional()
	tr.close(c.buf)
	table.close(c.buf)
	c.buf.endConditional()
	div.close(c.buf)
}
