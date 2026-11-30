package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

func parseMjBody(c *cursor, tag token) (*MjBody, error) {
	e := &MjBody{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjBody) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjBody, &e.Attributes, e.Children)
}
func (e *MjBody) print(p *printer) { printComponent(p, TagMjBody, &e.Attributes, e.Children) }

func decodeMjBody(v jsonx.Value) (*MjBody, error) {
	e := &MjBody{}
	if err := decodeElement(v, TagMjBody, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjBody) isRaw() bool { return false }

type mjBodyRenderer struct {
	base
	e *MjBody
}

func (e *MjBody) newRenderer(ctx *renderContext) renderer {
	r := &mjBodyRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjBodyRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjBodyRenderer) defaultAttribute(k string) Opt[string] {
	if k == "width" {
		return Some("600px")
	}
	return Opt[string]{}
}

func (r *mjBodyRenderer) setBodyStyle(t *Tag) *Tag {
	return t.addStyle("word-spacing", "normal").maybeStyle("background-color", r.attr("background-color"))
}

func (r *mjBodyRenderer) render(c *renderCursor) {
	h := r.ctx.header
	body := r.setBodyStyle(newTag("body")).maybeAttr("class", r.attr("css-class"))
	body.open(c.buf)
	if h.preview.OK {
		c.buf.pushStr(`<div style="display:none;font-size:1px;color:#ffffff;line-height:1px;max-height:0px;max-width:0px;opacity:0;overflow:hidden;">`)
		c.buf.pushStr(h.preview.V)
		c.buf.pushStr("</div>")
	}
	div := r.setBodyStyle(newTag("div")).
		maybeAttr("aria-label", h.title).
		addAttr("aria-roledescription", "email").
		addAttr("role", "article").
		addAttr("lang", h.lang).
		addAttr("dir", h.dir)
	width := attrPixel(r, "width")
	div.open(c.buf)
	raw := countRaw(r.e.Children)
	for i, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		cr.setContainerWidth(width)
		cr.setIndex(i)
		cr.setRawSiblings(raw)
		cr.setSiblings(len(r.e.Children))
		cr.render(c)
	}
	div.close(c.buf)
	body.close(c.buf)
}

var _ = units.Pixel(0)
