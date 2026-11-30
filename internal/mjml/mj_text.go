package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjText parses MjText (generic component, raw children).
func parseMjText(c *cursor, tag token) (*MjText, error) {
	e := &MjText{}
	if err := parseElement(c, &e.Element, parseRawChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjText) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjText, &e.Attributes, e.Children)
}
func (e *MjText) print(p *printer) { printComponent(p, TagMjText, &e.Attributes, e.Children) }

func decodeMjText(v jsonx.Value) (*MjText, error) {
	e := &MjText{}
	if err := decodeElement(v, TagMjText, &e.Element, decodeRawChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjText) isRaw() bool { return false }

type mjTextRenderer struct {
	base
	e *MjText
}

func (e *MjText) newRenderer(ctx *renderContext) renderer {
	r := &mjTextRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjTextRenderer) tag() string                       { return TagMjText }
func (r *mjTextRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjTextRenderer) defaultAttribute(k string) Opt[string] {
	switch k {
	case "align":
		return Some("left")
	case "color":
		return Some("#000000")
	case "font-family":
		return Some("Ubuntu, Helvetica, Arial, sans-serif")
	case "font-size":
		return Some("13px")
	case "line-height":
		return Some("1")
	case "padding":
		return Some("10px 25px")
	}
	return Opt[string]{}
}

func (r *mjTextRenderer) renderContent(c *renderCursor) {
	root := tagDiv().
		maybeStyle("font-family", r.attr("font-family")).
		maybeStyle("font-size", r.attr("font-size")).
		maybeStyle("font-style", r.attr("font-style")).
		maybeStyle("font-weight", r.attr("font-weight")).
		maybeStyle("letter-spacing", r.attr("letter-spacing")).
		maybeStyle("line-height", r.attr("line-height")).
		maybeStyle("text-align", r.attr("align")).
		maybeStyle("text-decoration", r.attr("text-decoration")).
		maybeStyle("text-transform", r.attr("text-transform")).
		maybeStyle("color", r.attr("color")).
		maybeStyle("height", r.attr("height"))
	root.open(c.buf)
	for _, ch := range r.e.Children {
		ch.newRenderer(r.ctx).render(c)
	}
	root.close(c.buf)
}

func (r *mjTextRenderer) render(c *renderCursor) {
	c.header.maybeAddFontFamilies(r.attr("font-family"))
	height := r.attr("height")
	if !height.OK {
		r.renderContent(c)
		return
	}
	table := tagTablePresentation()
	tr := tagTr()
	td := tagTd().addAttr("height", height.V).addStyle("vertical-align", "top").addStyle("height", height.V)
	c.buf.startConditional()
	table.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	c.buf.endConditional()
	r.renderContent(c)
	c.buf.startConditional()
	td.close(c.buf)
	tr.close(c.buf)
	table.close(c.buf)
	c.buf.endConditional()
}
