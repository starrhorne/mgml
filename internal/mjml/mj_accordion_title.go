package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

func parseMjAccordionTitle(c *cursor, tag token) (*MjAccordionTitle, error) {
	e := &MjAccordionTitle{}
	err := parseElement(c, &e.Element, func(c *cursor) ([]Child, error) {
		var out []Child
		for {
			t, ok, err := c.nextText()
			if err != nil {
				return nil, err
			}
			if !ok {
				return out, nil
			}
			if trimRust(t.text) != "" {
				out = append(out, &Text{Content: t.text})
			}
		}
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordionTitle) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjAccordionTitle, &e.Attributes, e.Children)
}
func (e *MjAccordionTitle) print(p *printer) {
	printComponent(p, TagMjAccordionTitle, &e.Attributes, e.Children)
}

// decodeMjAccordionTitle: children are strings only.
func decodeMjAccordionTitle(v jsonx.Value) (*MjAccordionTitle, error) {
	e := &MjAccordionTitle{}
	err := decodeElement(v, TagMjAccordionTitle, &e.Element, func(v jsonx.Value) (Child, error) {
		if v.Kind != jsonx.String {
			return nil, errJSON("mj-accordion-title: children must be strings")
		}
		return &Text{Content: v.Str}, nil
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordionTitle) isRaw() bool { return false }

type mjAccordionTitleRenderer struct {
	base
	extras
	e *MjAccordionTitle
}

func (e *MjAccordionTitle) newRenderer(ctx *renderContext) renderer {
	r := &mjAccordionTitleRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjAccordionTitleRenderer) tag() string                       { return TagMjAccordionTitle }
func (r *mjAccordionTitleRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }
func (r *mjAccordionTitleRenderer) addExtraAttribute(k, v string)     { r.extras.addExtraAttribute(k, v) }
func (r *mjAccordionTitleRenderer) rawExtraAttribute(k string) Opt[string] {
	return r.extras.rawExtraAttribute(k)
}

var mjAccordionTitleDefaults = map[string]string{
	"font-size": "13px",
	"padding":   "16px",
}

func (r *mjAccordionTitleRenderer) defaultAttribute(k string) Opt[string] {
	return lookupDefault(mjAccordionTitleDefaults, k)
}

func (r *mjAccordionTitleRenderer) renderTitle(c *renderCursor) {
	td := tagTd().addStyle("width", "100%")
	for _, k := range []string{"background-color", "color", "font-size", "font-family",
		"padding-top", "padding-right", "padding-bottom", "padding-left", "padding"} {
		td.maybeStyle(k, r.attr(k))
	}
	td.maybeClass(r.attr("css-class"))
	td.open(c.buf)
	for _, ch := range r.e.Children {
		ch.newRenderer(r.ctx).render(c)
	}
	td.close(c.buf)
}

func (r *mjAccordionTitleRenderer) imgTag() *Tag {
	return newTag("img").
		addStyle("display", "none").
		maybeStyle("width", r.attr("icon-width")).
		maybeStyle("height", r.attr("icon-height"))
}

func (r *mjAccordionTitleRenderer) renderIcons(b *buffer) {
	more := r.imgTag().
		maybeAttr("src", r.attr("icon-wrapped-url")).
		maybeAttr("alt", r.attr("icon-wrapped-alt")).
		addClass("mj-accordion-more")
	less := r.imgTag().
		maybeAttr("src", r.attr("icon-unwrapped-url")).
		maybeAttr("alt", r.attr("icon-unwrapped-alt")).
		addClass("mj-accordion-less")
	td := tagTd().
		addStyle("padding", "16px").
		maybeStyle("background", r.attr("background-color")).
		maybeStyle("vertical-align", r.attr("icon-align")).
		addClass("mj-accordion-ico")
	b.startNegationConditional()
	td.open(b)
	more.closed(b)
	less.closed(b)
	td.close(b)
	b.endNegationConditional()
}

func (r *mjAccordionTitleRenderer) render(c *renderCursor) {
	c.header.maybeAddFontFamilies(r.attr("font-family"))
	tr, tbody := tagTr(), tagTbody()
	table := tagTable().
		addAttr("cellspacing", "0").
		addAttr("cellpadding", "0").
		addStyle("width", "100%").
		maybeStyle("border-bottom", r.attr("border"))
	div := tagDiv().addClass("mj-accordion-title")
	div.open(c.buf)
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	if r.attrEquals("icon-position", "right") {
		r.renderTitle(c)
		r.renderIcons(c.buf)
	} else {
		r.renderIcons(c.buf)
		r.renderTitle(c)
	}
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
	div.close(c.buf)
}
