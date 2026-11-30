package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjAccordionText parses MjAccordionText (generic component, raw children).
func parseMjAccordionText(c *cursor, tag token) (*MjAccordionText, error) {
	e := &MjAccordionText{}
	if err := parseElement(c, &e.Element, parseRawChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordionText) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjAccordionText, &e.Attributes, e.Children)
}
func (e *MjAccordionText) print(p *printer) {
	printComponent(p, TagMjAccordionText, &e.Attributes, e.Children)
}

func decodeMjAccordionText(v jsonx.Value) (*MjAccordionText, error) {
	e := &MjAccordionText{}
	if err := decodeElement(v, TagMjAccordionText, &e.Element, decodeRawChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordionText) isRaw() bool { return false }

type mjAccordionTextRenderer struct {
	base
	extras
	e *MjAccordionText
}

func (e *MjAccordionText) newRenderer(ctx *renderContext) renderer {
	r := &mjAccordionTextRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjAccordionTextRenderer) tag() string                       { return TagMjAccordionText }
func (r *mjAccordionTextRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }
func (r *mjAccordionTextRenderer) addExtraAttribute(k, v string)     { r.extras.addExtraAttribute(k, v) }
func (r *mjAccordionTextRenderer) rawExtraAttribute(k string) Opt[string] {
	return r.extras.rawExtraAttribute(k)
}

var mjAccordionTextDefaults = map[string]string{
	"line-height": "1",
	"font-size":   "13px",
	"padding":     "16px",
}

func (r *mjAccordionTextRenderer) defaultAttribute(k string) Opt[string] {
	return lookupDefault(mjAccordionTextDefaults, k)
}

// mjAccordionTextStyles maps td style names to attribute names, in order.
var mjAccordionTextStyles = []kv{
	{"background", "background-color"},
	{"font-size", "font-size"},
	{"font-family", "font-family"},
	{"line-height", "line-height"},
	{"font-weight", "font-weight"},
	{"letter-spacing", "letter-spacing"},
	{"color", "color"},
	{"padding-top", "padding-top"},
	{"padding-right", "padding-right"},
	{"padding-bottom", "padding-bottom"},
	{"padding-left", "padding-left"},
	{"padding", "padding"},
}

func (r *mjAccordionTextRenderer) render(c *renderCursor) {
	c.header.maybeAddFontFamilies(r.attr("font-family"))
	tr, tbody := tagTr(), tagTbody()
	table := tagTable().
		addAttr("cellspacing", "0").
		addAttr("cellpadding", "0").
		addStyle("width", "100%").
		maybeStyle("border-bottom", r.attr("border"))
	div := tagDiv().addClass("mj-accordion-content")
	div.open(c.buf)
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td := tagTd().maybeClass(r.attr("css-class"))
	for _, s := range mjAccordionTextStyles {
		td.maybeStyle(s.k, r.attr(s.v))
	}
	td.open(c.buf)
	for _, ch := range r.e.Children {
		ch.newRenderer(r.ctx).render(c)
	}
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
	div.close(c.buf)
}
