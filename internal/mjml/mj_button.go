package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjButton parses MjButton (generic component, body children).
func parseMjButton(c *cursor, tag token) (*MjButton, error) {
	e := &MjButton{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjButton) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjButton, &e.Attributes, e.Children)
}
func (e *MjButton) print(p *printer) { printComponent(p, TagMjButton, &e.Attributes, e.Children) }

func decodeMjButton(v jsonx.Value) (*MjButton, error) {
	e := &MjButton{}
	if err := decodeElement(v, TagMjButton, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjButton) isRaw() bool { return false }

type mjButtonRenderer struct {
	base
	e *MjButton
}

func (e *MjButton) newRenderer(ctx *renderContext) renderer {
	r := &mjButtonRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjButtonRenderer) tag() string                       { return TagMjButton }
func (r *mjButtonRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

var mjButtonDefaults = map[string]string{
	"align":            "center",
	"background-color": "#414141",
	"border":           "none",
	"border-radius":    "3px",
	"color":            "#ffffff",
	"font-family":      "Ubuntu, Helvetica, Arial, sans-serif",
	"font-size":        "13px",
	"font-weight":      "normal",
	"inner-padding":    "10px 25px",
	"line-height":      "120%",
	"padding":          "10px 25px",
	"target":           "_blank",
	"text-decoration":  "none",
	"text-transform":   "none",
	"vertical-align":   "middle",
}

func (r *mjButtonRenderer) defaultAttribute(k string) Opt[string] {
	if v, ok := mjButtonDefaults[k]; ok {
		return Some(v)
	}
	return Opt[string]{}
}

func (r *mjButtonRenderer) contentWidth() Opt[string] {
	w := r.attrPixel("width")
	if !w.OK {
		return Opt[string]{}
	}
	side := func(key string, f func(units.Spacing) units.Pixel) float32 {
		if p := r.attrPixel(key); p.OK {
			return float32(p.V)
		}
		if s := attrSpacing(r, "inner-padding"); s.OK {
			return float32(f(s.V))
		}
		return 0
	}
	left := side("inner-padding-left", func(s units.Spacing) units.Pixel { return s.Left })
	right := side("inner-padding-right", func(s units.Spacing) units.Pixel { return s.Right })
	return Some(units.Pixel(float32(w.V) - left - right).String())
}

func (r *mjButtonRenderer) render(c *renderCursor) {
	c.header.maybeAddFontFamilies(r.attr("font-family"))
	table := tagTablePresentation().
		addStyle("border-collapse", "separate").
		maybeStyle("width", r.attr("width")).
		addStyle("line-height", "100%")
	tbody, tr := tagTbody(), tagTr()
	td := tagTd()
	for _, k := range []string{"border", "border-bottom", "border-left", "border-radius", "border-right", "border-top"} {
		td.maybeStyle(k, r.attr(k))
	}
	td.addStyle("cursor", "auto").
		maybeStyle("font-style", r.attr("font-style")).
		maybeStyle("height", r.attr("height")).
		maybeStyle("mso-padding-alt", r.attr("inner-padding")).
		maybeStyle("text-align", r.attr("text-align")).
		maybeStyle("background", r.attr("background-color")).
		addAttr("align", "center").
		maybeAttr("bgcolor", r.attr("background-color")).
		addAttr("role", "presentation").
		maybeAttr("valign", r.attr("vertical-align"))
	href := r.attr("href")
	name := "p"
	if href.OK {
		name = "a"
	}
	link := newTag(name).
		maybeAttr("href", href).
		maybeAttr("rel", r.attr("rel")).
		maybeAttr("name", r.attr("name"))
	if href.OK {
		link.maybeAttr("target", r.attr("target"))
	}
	link.addStyle("display", "inline-block").
		maybeStyle("width", r.contentWidth()).
		maybeStyle("background", r.attr("background-color")).
		maybeStyle("color", r.attr("color")).
		maybeStyle("font-family", r.attr("font-family")).
		maybeStyle("font-size", r.attr("font-size")).
		maybeStyle("font-style", r.attr("font-style")).
		maybeStyle("font-weight", r.attr("font-weight")).
		maybeStyle("letter-spacing", r.attr("letter-spacing")).
		maybeStyle("line-height", r.attr("line-height")).
		maybeStyle("line-spacing", r.attr("line-spacing")).
		addStyle("margin", "0").
		maybeStyle("text-decoration", r.attr("text-decoration")).
		maybeStyle("text-transform", r.attr("text-transform")).
		maybeStyle("padding", r.attr("inner-padding")).
		addStyle("mso-padding-alt", "0px").
		maybeStyle("border-radius", r.attr("border-radius"))
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	link.open(c.buf)
	for _, ch := range r.e.Children {
		ch.newRenderer(r.ctx).render(c)
	}
	link.close(c.buf)
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
}
