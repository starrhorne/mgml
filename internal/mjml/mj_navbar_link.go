package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjNavbarLink parses MjNavbarLink (generic component, raw children).
func parseMjNavbarLink(c *cursor, tag token) (*MjNavbarLink, error) {
	e := &MjNavbarLink{}
	if err := parseElement(c, &e.Element, parseRawChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbarLink) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjNavbarLink, &e.Attributes, e.Children)
}
func (e *MjNavbarLink) print(p *printer) {
	printComponent(p, TagMjNavbarLink, &e.Attributes, e.Children)
}

func decodeMjNavbarLink(v jsonx.Value) (*MjNavbarLink, error) {
	e := &MjNavbarLink{}
	if err := decodeElement(v, TagMjNavbarLink, &e.Element, decodeRawChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbarLink) isRaw() bool { return false }

type mjNavbarLinkRenderer struct {
	base
	extras
	e *MjNavbarLink
}

func (e *MjNavbarLink) newRenderer(ctx *renderContext) renderer {
	r := &mjNavbarLinkRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjNavbarLinkRenderer) tag() string                       { return TagMjNavbarLink }
func (r *mjNavbarLinkRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }
func (r *mjNavbarLinkRenderer) addExtraAttribute(k, v string)     { r.extras.addExtraAttribute(k, v) }
func (r *mjNavbarLinkRenderer) rawExtraAttribute(k string) Opt[string] {
	return r.extras.rawExtraAttribute(k)
}

var mjNavbarLinkDefaults = map[string]string{
	"color":           "#000000",
	"font-family":     "Ubuntu, Helvetica, Arial, sans-serif",
	"font-size":       "13px",
	"font-weight":     "normal",
	"line-height":     "22px",
	"padding":         "15px 10px",
	"target":          "_blank",
	"text-decoration": "none",
	"text-transform":  "uppercase",
}

func (r *mjNavbarLinkRenderer) defaultAttribute(k string) Opt[string] {
	return lookupDefault(mjNavbarLinkDefaults, k)
}

var navbarPaddingKeys = []string{"padding", "padding-top", "padding-right", "padding-bottom", "padding-left"}

func (r *mjNavbarLinkRenderer) link() Opt[string] {
	href := r.attr("href")
	if !href.OK {
		return href
	}
	if b := r.attr("navbar-base-url"); b.OK {
		return Some(b.V + href.V)
	}
	return href
}

func (r *mjNavbarLinkRenderer) renderContent(c *renderCursor) {
	a := newTag("a").addStyle("display", "inline-block")
	for _, k := range []string{"color", "font-family", "font-size", "font-style", "font-weight",
		"letter-spacing", "line-height", "text-decoration", "text-transform"} {
		a.maybeStyle(k, r.attr(k))
	}
	for _, k := range navbarPaddingKeys {
		a.maybeStyle(k, r.attr(k))
	}
	a.addClass("mj-link").
		maybeClass(r.attr("css-class")).
		maybeAttr("href", r.link()).
		maybeAttr("rel", r.attr("rel")).
		maybeAttr("target", r.attr("target")).
		maybeAttr("name", r.attr("name"))
	a.open(c.buf)
	for _, ch := range r.e.Children {
		ch.newRenderer(r.ctx).render(c)
	}
	a.close(c.buf)
}

func (r *mjNavbarLinkRenderer) render(c *renderCursor) {
	c.header.maybeAddFontFamilies(r.attr("font-family"))
	td := tagTd()
	for _, k := range navbarPaddingKeys {
		td.maybeStyle(k, r.attr(k))
	}
	td.maybeSuffixedClass(r.attr("css-class"), "outlook")
	c.buf.startConditional()
	td.open(c.buf)
	c.buf.endConditional()
	r.renderContent(c)
	c.buf.startConditional()
	td.close(c.buf)
	c.buf.endConditional()
}
