package mjml

// ---- Node ----

type nodeRenderer struct {
	base
	e *Node
}

func (n *Node) isRaw() bool { return false }
func (n *Node) newRenderer(ctx *renderContext) renderer {
	r := &nodeRenderer{e: n}
	r.init(r, ctx)
	return r
}
func (r *nodeRenderer) tag() string { return r.e.Tag }

func (r *nodeRenderer) render(c *renderCursor) {
	e := r.e
	c.buf.openTag(e.Tag)
	for _, a := range e.Attributes.Items() {
		c.buf.pushOptAttr(a.Name, a.Value)
	}
	if len(e.Children) == 0 {
		if IsVoidElement(e.Tag) || containsByte(e.Tag, ':') {
			c.buf.closedTag()
		} else {
			c.buf.closeTag()
			c.buf.endTag(e.Tag)
		}
		return
	}
	c.buf.closeTag()
	for i, ch := range e.Children {
		cr := ch.newRenderer(r.ctx)
		cr.setIndex(i)
		cr.render(c)
	}
	c.buf.endTag(e.Tag)
}

func containsByte(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return true
		}
	}
	return false
}

// ---- Comment ----

type commentRenderer struct {
	base
	e *Comment
}

func (e *Comment) isRaw() bool { return true }
func (e *Comment) newRenderer(ctx *renderContext) renderer {
	r := &commentRenderer{e: e}
	r.init(r, ctx)
	return r
}
func (r *commentRenderer) render(c *renderCursor) {
	if !r.ctx.opts.DisableComments {
		c.buf.pushStr("<!--")
		c.buf.pushStr(r.e.Content)
		c.buf.pushStr("-->")
	}
}

// ---- Text ----

type textRenderer struct {
	base
	s string
}

func (e *Text) isRaw() bool { return true }
func (e *Text) newRenderer(ctx *renderContext) renderer {
	r := &textRenderer{s: e.Content}
	r.init(r, ctx)
	return r
}
func (r *textRenderer) render(c *renderCursor) { c.buf.pushStr(r.s) }

// ---- ConditionalComment ----

func (e *ConditionalComment) isRaw() bool { return false }
func (e *ConditionalComment) newRenderer(ctx *renderContext) renderer {
	r := &textRenderer{s: e.Content}
	r.init(r, ctx)
	return r
}
