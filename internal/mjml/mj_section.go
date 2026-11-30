package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjSection parses MjSection (generic component, body children).
func parseMjSection(c *cursor, tag token) (*MjSection, error) {
	e := &MjSection{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSection) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjSection, &e.Attributes, e.Children)
}
func (e *MjSection) print(p *printer) { printComponent(p, TagMjSection, &e.Attributes, e.Children) }

func decodeMjSection(v jsonx.Value) (*MjSection, error) {
	e := &MjSection{}
	if err := decodeElement(v, TagMjSection, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSection) isRaw() bool { return false }

type mjSectionRenderer struct {
	sectionLike
	e *MjSection
}

func (e *MjSection) newRenderer(ctx *renderContext) renderer {
	r := &mjSectionRenderer{e: e}
	r.init(r, ctx)
	r.children = e.Children
	return r
}

func (r *mjSectionRenderer) tag() string                       { return TagMjSection }
func (r *mjSectionRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjSectionRenderer) defaultAttribute(k string) Opt[string] {
	switch k {
	case "background-position":
		return Some(defaultBackgroundPosition)
	case "background-repeat":
		return Some(defaultBackgroundRepeat)
	case "background-size":
		return Some(defaultBackgroundSize)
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

func (r *mjSectionRenderer) render(c *renderCursor) {
	if r.isFullWidth() {
		r.renderFullWidth(c)
	} else {
		r.renderSimple(c)
	}
}
