package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjWrapper parses MjWrapper (generic component, body children).
func parseMjWrapper(c *cursor, tag token) (*MjWrapper, error) {
	e := &MjWrapper{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjWrapper) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjWrapper, &e.Attributes, e.Children)
}
func (e *MjWrapper) print(p *printer) { printComponent(p, TagMjWrapper, &e.Attributes, e.Children) }

func decodeMjWrapper(v jsonx.Value) (*MjWrapper, error) {
	e := &MjWrapper{}
	if err := decodeElement(v, TagMjWrapper, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjWrapper) isRaw() bool { return false }

type mjWrapperRenderer struct {
	sectionLike
	e *MjWrapper
}

func (e *MjWrapper) newRenderer(ctx *renderContext) renderer {
	r := &mjWrapperRenderer{e: e}
	r.init(r, ctx)
	r.children = e.Children
	r.wrappedChildren = r.renderWrappedChildren
	return r
}

func (r *mjWrapperRenderer) tag() string                       { return TagMjWrapper }
func (r *mjWrapperRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjWrapperRenderer) defaultAttribute(k string) Opt[string] {
	switch k {
	case "background-position":
		return Some("top center")
	case "background-repeat":
		return Some("repeat")
	case "background-size":
		return Some("auto")
	case "direction":
		return Some("ltr")
	case "padding":
		return Some("20px 0")
	case "text-align":
		return Some("center")
	case "text-padding":
		return Some("4px 4px 4px 0")
	}
	return Opt[string]{}
}

// renderWrappedChildren is mj-wrapper's override: one row per child.
func (r *mjWrapperRenderer) renderWrappedChildren(c *renderCursor) {
	tr := tagTr()
	siblings := len(r.children)
	raw := countRaw(r.children)
	width := r.currentWidth()
	cw := r.containerWidthStr()
	// The Outlook-only comment is closed around each run of raw children,
	// so that every client shows them (M2). open reports that it is open.
	open := true
	for _, ch := range r.children {
		if _, ok := ch.(*Comment); ok && r.ctx.opts.DisableComments {
			continue // renders nothing
		}
		cr := ch.newRenderer(r.ctx)
		cr.setSiblings(siblings)
		cr.setRawSiblings(raw)
		cr.setContainerWidth(width)
		if ch.isRaw() {
			if open {
				c.buf.endConditional()
				open = false
			}
			cr.render(c)
			continue
		}
		if !open {
			c.buf.startConditional()
			open = true
		}
		td := tagTd()
		cr.setStyle("td-outlook", td)
		td.maybeAttr("align", attr(cr, "align")).
			maybeAttr("width", cw).
			maybeSuffixedClass(attr(cr, "css-class"), "outlook")
		tr.open(c.buf)
		td.open(c.buf)
		c.buf.endConditional()
		cr.render(c)
		c.buf.startConditional()
		td.close(c.buf)
		tr.close(c.buf)
	}
	if !open {
		c.buf.startConditional()
	}
}

func (r *mjWrapperRenderer) render(c *renderCursor) {
	if r.isFullWidth() {
		r.renderFullWidth(c)
	} else {
		r.renderSimple(c)
	}
}
