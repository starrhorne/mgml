package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjTable parses MjTable (generic component, body children).
func parseMjTable(c *cursor, tag token) (*MjTable, error) {
	e := &MjTable{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjTable) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjTable, &e.Attributes, e.Children)
}
func (e *MjTable) print(p *printer) { printComponent(p, TagMjTable, &e.Attributes, e.Children) }

func decodeMjTable(v jsonx.Value) (*MjTable, error) {
	e := &MjTable{}
	if err := decodeElement(v, TagMjTable, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjTable) isRaw() bool { return false }

type mjTableRenderer struct {
	base
	e *MjTable
}

func (e *MjTable) newRenderer(ctx *renderContext) renderer {
	r := &mjTableRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjTableRenderer) tag() string                       { return TagMjTable }
func (r *mjTableRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

var mjTableDefaults = map[string]string{
	"align":        "left",
	"border":       "none",
	"cellpadding":  "0",
	"cellspacing":  "0",
	"color":        "#000000",
	"font-family":  "Ubuntu, Helvetica, Arial, sans-serif",
	"font-size":    "13px",
	"line-height":  "22px",
	"padding":      "10px 25px",
	"table-layout": "auto",
	"width":        "100%",
}

func (r *mjTableRenderer) defaultAttribute(k string) Opt[string] {
	if v, ok := mjTableDefaults[k]; ok {
		return Some(v)
	}
	return Opt[string]{}
}

func (r *mjTableRenderer) render(c *renderCursor) {
	c.header.maybeAddFontFamilies(r.attr("font-family"))
	table := tagTable()
	for _, k := range []string{"color", "font-family", "font-size", "line-height", "table-layout", "width", "border"} {
		table.maybeStyle(k, r.attr(k))
	}
	if b := r.attr("border"); b.OK && b.V != "none" {
		table.addStyle("border-collapse", "separate")
	}
	table.addAttr("border", "0").
		maybeAttr("cellpadding", r.attr("cellpadding")).
		maybeAttr("cellspacing", r.attr("cellspacing")).
		maybeAttr("role", r.attr("role")).
		maybeAttr("width", r.attr("width"))
	table.open(c.buf)
	renderChildrenIndexed(r.ctx, c, r.e.Children)
	table.close(c.buf)
}
