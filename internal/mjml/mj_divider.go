package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjDivider parses MjDivider (leaf, no depth).
func parseMjDivider(c *cursor, tag token) (*MjDivider, error) {
	e := &MjDivider{}
	if err := parseLeafElement(c, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjDivider) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjDivider, &e.Attributes, nil)
}
func (e *MjDivider) print(p *printer) { printComponent(p, TagMjDivider, &e.Attributes, nil) }

func decodeMjDivider(v jsonx.Value) (*MjDivider, error) {
	e := &MjDivider{}
	if err := decodeLeaf(v, TagMjDivider, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjDivider) isRaw() bool { return false }

type mjDividerRenderer struct {
	base
	e *MjDivider
}

func (e *MjDivider) newRenderer(ctx *renderContext) renderer {
	r := &mjDividerRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjDividerRenderer) tag() string                       { return TagMjDivider }
func (r *mjDividerRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjDividerRenderer) defaultAttribute(k string) Opt[string] {
	switch k {
	case "align":
		return Some("center")
	case "border-color":
		return Some("#000000")
	case "border-style":
		return Some("solid")
	case "border-width":
		return Some("4px")
	case "padding":
		return Some("10px 25px")
	case "width":
		return Some("100%")
	}
	return Opt[string]{}
}

func (r *mjDividerRenderer) setStylePWithoutWidth(t *Tag) *Tag {
	margin := "0px auto"
	if a := r.attr("align"); a.OK {
		switch a.V {
		case "left":
			margin = "0px"
		case "right":
			margin = "0px 0px 0px auto"
		}
	}
	return t.addStyle("border-top", r.attr("border-style").Or("solid")+" "+
		r.attr("border-width").Or("4px")+" "+r.attr("border-color").Or("#000000")).
		addStyle("font-size", "1px").
		addStyle("margin", margin)
}

func (r *mjDividerRenderer) outlookWidth() Opt[units.Pixel] {
	if !r.containerWidth.OK {
		return Opt[units.Pixel]{}
	}
	width := units.PercentSize(100)
	if s := r.attrSize("width"); s.OK {
		width = s.V
	}
	effective := float32(r.containerWidth.V) - float32(paddingHorizontal(r))
	switch width.Kind {
	case units.SizePixel:
		return Some(units.Pixel(width.V))
	case units.SizePercent:
		return Some(units.Pixel(effective * (width.V / 100)))
	}
	return Some(units.Pixel(effective))
}

func (r *mjDividerRenderer) render(c *renderCursor) {
	r.setStylePWithoutWidth(newTag("p")).maybeStyle("width", r.attr("width")).text(c.buf, "")
	ow := pixelString(r.outlookWidth())
	table := r.setStylePWithoutWidth(tagTablePresentation()).
		maybeStyle("width", ow).
		addAttr("align", r.attr("align").Or("center")).
		maybeAttr("width", ow)
	tr := tagTr()
	td := tagTd().addStyle("height", "0").addStyle("line-height", "0")
	c.buf.startConditional()
	table.open(c.buf)
	tr.open(c.buf)
	td.text(c.buf, "&nbsp;")
	tr.close(c.buf)
	table.close(c.buf)
	c.buf.endConditional()
}
