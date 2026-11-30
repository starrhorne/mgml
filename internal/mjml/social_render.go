package mjml

import "github.com/starrhorne/mgml/internal/units"

// mj-social and mj-social-element renderers (mj_social/render.rs,
// mj_social_element/render.rs).

type mjSocialRenderer struct {
	base
	e *MjSocial
}

func (e *MjSocial) newRenderer(ctx *renderContext) renderer {
	r := &mjSocialRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjSocialRenderer) tag() string                       { return TagMjSocial }
func (r *mjSocialRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

var mjSocialDefaults = map[string]string{
	"align":           "center",
	"border-radius":   "3px",
	"color":           "#333333",
	"font-family":     "Ubuntu, Helvetica, Arial, sans-serif",
	"font-size":       "13px",
	"icon-size":       "20px",
	"line-height":     "22px",
	"mode":            "horizontal",
	"padding":         "10px 25px",
	"text-decoration": "none",
}

func (r *mjSocialRenderer) defaultAttribute(k string) Opt[string] {
	if v, ok := mjSocialDefaults[k]; ok {
		return Some(v)
	}
	return Opt[string]{}
}

func (r *mjSocialRenderer) getWidth() Opt[units.Size] {
	if r.containerWidth.OK {
		return Some(units.PixelSize(float32(r.containerWidth.V)))
	}
	return Opt[units.Size]{}
}

// mjSocialExtraKeys maps the container keys to the child keys.
var mjSocialExtraKeys = [14][2]string{
	{"inner-padding", "padding"},
	{"border", "border"},
	{"border-radius", "border-radius"},
	{"color", "color"},
	{"font-family", "font-family"},
	{"font-size", "font-size"},
	{"font-weight", "font-weight"},
	{"font-style", "font-style"},
	{"icon-size", "icon-size"},
	{"icon-height", "icon-height"},
	{"icon-padding", "icon-padding"},
	{"text-padding", "text-padding"},
	{"line-height", "line-height"},
	{"text-decoration", "text-decoration"},
}

func (r *mjSocialRenderer) childAttributes() []kv {
	var out []kv
	for _, k := range mjSocialExtraKeys {
		if v := r.attr(k[0]); v.OK {
			out = append(out, kv{k[1], v.V})
		}
	}
	return out
}

func (r *mjSocialRenderer) renderChild(c *renderCursor, i int, ch Child, extras []kv) {
	cr := ch.newRenderer(r.ctx)
	cr.setIndex(i)
	for _, a := range extras {
		cr.addExtraAttribute(a.k, a.v)
	}
	cr.render(c)
}

func (r *mjSocialRenderer) renderHorizontal(c *renderCursor) {
	table := tagTablePresentation().maybeAttr("align", r.attr("align"))
	tr, td := tagTr(), tagTd()
	inner := tagTablePresentation().
		maybeAttr("align", r.attr("align")).
		addStyle("float", "none").
		addStyle("display", "inline-table")
	tbody := tagTbody()
	extras := r.childAttributes()
	c.buf.startConditional()
	table.open(c.buf)
	tr.open(c.buf)
	c.buf.endConditional()
	for i, ch := range r.e.Children {
		c.buf.startConditional()
		td.open(c.buf)
		c.buf.endConditional()
		inner.open(c.buf)
		tbody.open(c.buf)
		r.renderChild(c, i, ch, extras)
		tbody.close(c.buf)
		inner.close(c.buf)
		c.buf.startConditional()
		td.close(c.buf)
		c.buf.endConditional()
	}
	c.buf.startConditional()
	tr.close(c.buf)
	table.close(c.buf)
	c.buf.endConditional()
}

func (r *mjSocialRenderer) renderVertical(c *renderCursor) {
	table := tagTablePresentation().addStyle("margin", "0px")
	tbody := tagTbody()
	extras := r.childAttributes()
	table.open(c.buf)
	tbody.open(c.buf)
	for i, ch := range r.e.Children {
		r.renderChild(c, i, ch, extras)
	}
	tbody.close(c.buf)
	table.close(c.buf)
}

func (r *mjSocialRenderer) render(c *renderCursor) {
	c.header.addFontFamilies(r.attr("font-family").Or(""))
	if m := r.attr("mode"); !m.OK || m.V == "horizontal" {
		r.renderHorizontal(c)
	} else {
		r.renderVertical(c)
	}
}

type mjSocialElementRenderer struct {
	base
	extras
	e       *MjSocialElement
	network *socialNetwork
}

func (e *MjSocialElement) newRenderer(ctx *renderContext) renderer {
	r := &mjSocialElementRenderer{e: e}
	if name := e.Attributes.Get("name"); name.OK {
		r.network = findSocialNetwork(name.V)
	}
	r.init(r, ctx)
	return r
}

func (r *mjSocialElementRenderer) tag() string                       { return TagMjSocialElement }
func (r *mjSocialElementRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }
func (r *mjSocialElementRenderer) addExtraAttribute(k, v string)     { r.extras.addExtraAttribute(k, v) }
func (r *mjSocialElementRenderer) rawExtraAttribute(k string) Opt[string] {
	return r.extras.rawExtraAttribute(k)
}

var mjSocialElementDefaults = map[string]string{
	"align":           "left",
	"color":           "#000",
	"border":          "0",
	"border-radius":   "3px",
	"font-family":     "Ubuntu, Helvetica, Arial, sans-serif",
	"font-size":       "13px",
	"line-height":     "1",
	"padding":         "4px",
	"target":          "_blank",
	"text-decoration": "none",
	"text-padding":    "4px 4px 4px 0",
	"vertical-align":  "middle",
}

func (r *mjSocialElementRenderer) defaultAttribute(k string) Opt[string] {
	if v, ok := mjSocialElementDefaults[k]; ok {
		return Some(v)
	}
	return Opt[string]{}
}

func (r *mjSocialElementRenderer) backgroundColor() Opt[string] {
	if v := r.attr("background-color"); v.OK {
		return v
	}
	if r.network != nil {
		return Some(r.network.backgroundColor)
	}
	return Opt[string]{}
}

func sizeString(s Opt[units.Size]) Opt[string] {
	if s.OK {
		return Some(s.V.String())
	}
	return Opt[string]{}
}

func (r *mjSocialElementRenderer) iconSrc() Opt[string] {
	if v := r.attr("src"); v.OK {
		return v
	}
	if r.network != nil {
		return Some(r.network.iconSrc(r.ctx.opts.SocialIconOrigin))
	}
	return Opt[string]{}
}

func (r *mjSocialElementRenderer) href() Opt[string] {
	h := r.attr("href")
	if !h.OK {
		return h
	}
	if r.network != nil {
		if u := r.network.shareURLFor(h.V); u.OK {
			return u
		}
	}
	return h
}

func (r *mjSocialElementRenderer) link(href Opt[string]) *Tag {
	return newTag("a").
		maybeAttr("href", href).
		maybeAttr("rel", r.attr("rel")).
		maybeAttr("target", r.attr("target"))
}

func (r *mjSocialElementRenderer) renderIcon(c *renderCursor, href Opt[string]) {
	iconSize := r.attrSize("icon-size")
	iconHeight := r.attrSize("icon-height")
	if !iconHeight.OK {
		iconHeight = iconSize
	}
	table := tagTablePresentation().
		maybeStyle("background", r.backgroundColor()).
		maybeStyle("border-radius", r.attr("border-radius")).
		maybeStyle("width", sizeString(iconSize))
	tbody, tr := tagTbody(), tagTr()
	td := tagTd().
		maybeStyle("padding", r.attr("icon-padding")).
		addStyle("font-size", "0").
		maybeStyle("height", sizeString(iconHeight)).
		addStyle("vertical-align", "middle").
		maybeStyle("width", sizeString(iconSize))
	a := r.link(href)
	img := newTag("img").
		maybeStyle("border", r.attr("border")).
		maybeStyle("border-radius", r.attr("border-radius")).
		addStyle("display", "block").
		maybeAttr("alt", r.attr("alt")).
		maybeAttr("title", r.attr("title")).
		maybeAttr("src", r.iconSrc())
	if iconSize.OK {
		img.addAttr("width", units.FormatF32(iconSize.V.Value()))
	}
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	if href.OK {
		a.open(c.buf)
		img.closed(c.buf)
		a.close(c.buf)
	} else {
		img.closed(c.buf)
	}
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
}

func (r *mjSocialElementRenderer) renderText(c *renderCursor, href Opt[string]) {
	td := tagTd().
		addStyle("vertical-align", "middle").
		maybeStyle("padding", r.attr("text-padding")).
		maybeStyle("text-align", r.attr("align"))
	var w *Tag
	if href.OK {
		w = r.link(href)
	} else {
		w = newTag("span")
	}
	w.maybeStyle("color", r.attr("color")).
		maybeStyle("font-size", r.attr("font-size")).
		maybeStyle("font-weight", r.attr("font-weight")).
		maybeStyle("font-style", r.attr("font-style")).
		maybeStyle("font-family", r.attr("font-family")).
		maybeStyle("line-height", r.attr("line-height")).
		maybeStyle("text-decoration", r.attr("text-decoration"))
	td.open(c.buf)
	w.open(c.buf)
	for _, ch := range r.e.Children {
		ch.newRenderer(r.ctx).render(c)
	}
	w.close(c.buf)
	td.close(c.buf)
}

func (r *mjSocialElementRenderer) render(c *renderCursor) {
	href := r.href()
	tr := tagTr().maybeClass(r.attr("css-class"))
	td := tagTd().
		maybeStyle("padding", r.attr("padding")).
		maybeStyle("padding-top", r.attr("padding-top")).
		maybeStyle("padding-right", r.attr("padding-right")).
		maybeStyle("padding-bottom", r.attr("padding-bottom")).
		maybeStyle("padding-left", r.attr("padding-left")).
		maybeStyle("vertical-align", r.attr("vertical-align"))
	tr.open(c.buf)
	td.open(c.buf)
	r.renderIcon(c, href)
	td.close(c.buf)
	if len(r.e.Children) > 0 {
		r.renderText(c, href)
	}
	tr.close(c.buf)
}
