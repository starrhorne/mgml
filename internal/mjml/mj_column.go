package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjColumn parses MjColumn (generic component, body children).
func parseMjColumn(c *cursor, tag token) (*MjColumn, error) {
	e := &MjColumn{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjColumn) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjColumn, &e.Attributes, e.Children)
}
func (e *MjColumn) print(p *printer) { printComponent(p, TagMjColumn, &e.Attributes, e.Children) }

func decodeMjColumn(v jsonx.Value) (*MjColumn, error) {
	e := &MjColumn{}
	if err := decodeElement(v, TagMjColumn, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjColumn) isRaw() bool { return false }

type mjColumnRenderer struct {
	base
	extras
	e *MjColumn
}

func (e *MjColumn) newRenderer(ctx *renderContext) renderer {
	r := &mjColumnRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjColumnRenderer) tag() string                       { return TagMjColumn }
func (r *mjColumnRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }
func (r *mjColumnRenderer) addExtraAttribute(k, v string)     { r.extras.addExtraAttribute(k, v) }
func (r *mjColumnRenderer) rawExtraAttribute(k string) Opt[string] {
	return r.extras.rawExtraAttribute(k)
}

func (r *mjColumnRenderer) defaultAttribute(k string) Opt[string] {
	switch k {
	case "direction":
		return Some("ltr")
	case "vertical-align":
		return Some("top")
	}
	return Opt[string]{}
}

func (r *mjColumnRenderer) nonRawSiblings() float32 { return float32(r.siblings - r.rawSiblings) }

func (r *mjColumnRenderer) currentWidth() Opt[units.Pixel] {
	if !r.containerWidth.OK {
		return Opt[units.Pixel]{}
	}
	parent := float32(r.containerWidth.V)
	borders := float32(borderHorizontal(r))
	paddings := float32(paddingHorizontal(r))
	innerBorders := float32(innerBorderLeft(r).Or(0)) + float32(innerBorderRight(r).Or(0))
	all := paddings + borders + innerBorders
	cw := r.attrSize("width").Or(units.PixelSize(parent / r.nonRawSiblings()))
	if cw.IsPercent() {
		return Some(units.Pixel(float32(float32(parent*cw.V)/100.0) - all))
	}
	return Some(units.Pixel(cw.V - all))
}

func (r *mjColumnRenderer) getWidth() Opt[units.Size] {
	if w := r.currentWidth(); w.OK {
		return Some(units.PixelSize(float32(w.V)))
	}
	return Opt[units.Size]{}
}

func (r *mjColumnRenderer) parsedWidth() units.Size {
	return r.attrSize("width").Or(units.PercentSize(100.0 / r.nonRawSiblings()))
}

func (r *mjColumnRenderer) columnClass() (string, units.Size) {
	pw := r.parsedWidth()
	var name string
	if pw.IsPercent() {
		name = "mj-column-per-" + units.FormatF32(pw.V)
	} else {
		name = "mj-column-px-" + units.FormatF32(pw.V)
	}
	return strings.ReplaceAll(name, ".", "-"), pw
}

func (r *mjColumnRenderer) mobileWidth() Opt[units.Size] {
	if !r.attrExists("mobile-width") {
		return Some(units.PercentSize(100))
	}
	w := r.attrSize("width")
	if !w.OK {
		return Some(units.PercentSize(100.0 / r.nonRawSiblings()))
	}
	switch {
	case w.V.IsPercent():
		return w
	case w.V.IsPixel():
		if r.containerWidth.OK {
			return Some(units.PercentSize(float32(w.V.V/float32(r.containerWidth.V)) * 100.0))
		}
	}
	return Opt[units.Size]{}
}

func (r *mjColumnRenderer) hasGutter() bool {
	for _, k := range []string{"padding", "padding-bottom", "padding-left", "padding-right", "padding-top"} {
		if r.attrExists(k) {
			return true
		}
	}
	return false
}

func (r *mjColumnRenderer) widthAsPixel() string {
	if !r.containerWidth.OK {
		return "100%"
	}
	pw := r.parsedWidth()
	if pw.IsPercent() {
		return units.Pixel(float32(float32(r.containerWidth.V)*pw.V) / 100.0).String()
	}
	return pw.String()
}

func (r *mjColumnRenderer) setStyle(name string, t *Tag) {
	if name == "td-outlook" {
		t.maybeStyle("vertical-align", r.attr("vertical-align")).addStyle("width", r.widthAsPixel())
	}
}

func (r *mjColumnRenderer) styleTableGutter(t *Tag) *Tag {
	for _, kv := range [][2]string{{"background-color", "inner-background-color"}, {"border", "inner-border"}, {"border-bottom", "inner-border-bottom"}, {"border-left", "inner-border-left"}, {"border-radius", "inner-border-radius"}, {"border-right", "inner-border-right"}, {"border-top", "inner-border-top"}} {
		t.maybeStyle(kv[0], r.attr(kv[1]))
	}
	if r.attr("inner-border-radius").OK {
		t.addStyle("border-collapse", "separate")
	}
	return t
}

func (r *mjColumnRenderer) styleTableSimple(t *Tag) *Tag {
	for _, k := range []string{"background-color", "border", "border-bottom", "border-left", "border-radius", "border-right", "border-top", "vertical-align"} {
		t.maybeStyle(k, r.attr(k))
	}
	if r.attr("border-radius").OK {
		t.addStyle("border-collapse", "separate")
	}
	return t
}

func (r *mjColumnRenderer) renderGutter(c *renderCursor) {
	table := tagTablePresentation().addAttr("width", "100%")
	if r.attr("border-radius").OK || r.attr("inner-border-radius").OK {
		table.addStyle("border-collapse", "separate")
	}
	tbody, tr := tagTbody(), tagTr()
	td := r.styleTableSimple(tagTd())
	for _, k := range []string{"padding", "padding-top", "padding-right", "padding-bottom", "padding-left"} {
		td.maybeStyle(k, r.attr(k))
	}
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	r.renderColumn(c, true)
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
}

func (r *mjColumnRenderer) renderColumn(c *renderCursor, gutter bool) {
	var table *Tag
	if gutter {
		table = r.styleTableGutter(tagTablePresentation())
	} else {
		table = r.styleTableSimple(tagTablePresentation())
	}
	table.addAttr("width", "100%")
	tbody := tagTbody()
	siblings := len(r.e.Children)
	raw := countRaw(r.e.Children)
	width := r.currentWidth()
	table.open(c.buf)
	tbody.open(c.buf)
	for i, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		cr.setIndex(i)
		cr.setRawSiblings(raw)
		cr.setSiblings(siblings)
		cr.setContainerWidth(width)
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
			maybeAttr("vertical-align", attr(cr, "vertical-align")).
			maybeClass(attr(cr, "css-class"))
		tr.open(c.buf)
		td.open(c.buf)
		cr.render(c)
		td.close(c.buf)
		tr.close(c.buf)
	}
	tbody.close(c.buf)
	table.close(c.buf)
}

func (r *mjColumnRenderer) render(c *renderCursor) {
	class, size := r.columnClass()
	c.header.addMediaQuery(class, size)
	div := tagDiv().
		addStyle("font-size", "0px").
		addStyle("text-align", "left").
		maybeStyle("direction", r.attr("direction")).
		addStyle("display", "inline-block").
		maybeStyle("vertical-align", r.attr("vertical-align"))
	if mw := r.mobileWidth(); mw.OK {
		div.addStyle("width", mw.V.String())
	}
	div.addClass("mj-outlook-group-fix").addClass(class).maybeClass(r.attr("css-class"))
	div.open(c.buf)
	if r.hasGutter() {
		r.renderGutter(c)
	} else {
		r.renderColumn(c, false)
	}
	div.close(c.buf)
}
