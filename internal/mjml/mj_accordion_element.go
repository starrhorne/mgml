package mjml

import (
	"github.com/starrhorne/mgml/internal/htmltok"
	"github.com/starrhorne/mgml/internal/jsonx"
)

func parseMjAccordionElement(c *cursor, tag token) (*MjAccordionElement, error) {
	e := &MjAccordionElement{}
	err := parseWithChildren(c,
		func() (err error) { e.Attributes, err = parseAttrsMap(c); return },
		func() error {
			for {
				t, err := c.assertNext()
				if err != nil {
					return err
				}
				switch {
				case t.kind == htmltok.ElementStart && t.local == TagMjAccordionText:
					if e.Text, err = parseMjAccordionText(c, t); err != nil {
						return err
					}
				case t.kind == htmltok.ElementStart && t.local == TagMjAccordionTitle:
					if e.Title, err = parseMjAccordionTitle(c, t); err != nil {
						return err
					}
				case t.kind == htmltok.ElementStart:
					return c.errAt(ErrUnexpectedElement, t.span)
				case t.kind == htmltok.ElementClose:
					c.rewind(t)
					return nil
				default:
					return c.unexpected(t)
				}
			}
		})
	if err != nil {
		return nil, err
	}
	return e, nil
}

// children returns title then text (JSON, print order).
func (e *MjAccordionElement) children() []Child {
	var cs []Child
	if e.Title != nil {
		cs = append(cs, e.Title)
	}
	if e.Text != nil {
		cs = append(cs, e.Text)
	}
	return cs
}

func (e *MjAccordionElement) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjAccordionElement, &e.Attributes, e.children())
}

func (e *MjAccordionElement) print(p *printer) {
	printComponent(p, TagMjAccordionElement, &e.Attributes, e.children())
}

var accordionElementDecoders map[string]decodeFn

func init() {
	accordionElementDecoders = map[string]decodeFn{
		TagComment:          df(decodeComment),
		TagMjAccordionText:  df(decodeMjAccordionText),
		TagMjAccordionTitle: df(decodeMjAccordionTitle),
	}
}

// decodeMjAccordionElement: children from an array of {Comment,
// MjAccordionText, MjAccordionTitle}; comments dropped; later ones replace.
func decodeMjAccordionElement(v jsonx.Value) (*MjAccordionElement, error) {
	var el Element
	err := decodeElement(v, TagMjAccordionElement, &el, func(v jsonx.Value) (Child, error) {
		return decodeInContext(v, accordionElementDecoders, false, nil)
	})
	if err != nil {
		return nil, err
	}
	e := &MjAccordionElement{Attributes: el.Attributes}
	for _, c := range el.Children {
		switch x := c.(type) {
		case *MjAccordionTitle:
			e.Title = x
		case *MjAccordionText:
			e.Text = x
		}
	}
	return e, nil
}

func (e *MjAccordionElement) isRaw() bool { return false }

type mjAccordionElementRenderer struct {
	base
	extras
	e *MjAccordionElement
}

func (e *MjAccordionElement) newRenderer(ctx *renderContext) renderer {
	r := &mjAccordionElementRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjAccordionElementRenderer) tag() string { return TagMjAccordionElement }
func (r *mjAccordionElementRenderer) rawAttribute(k string) Opt[string] {
	return r.e.Attributes.Get(k)
}
func (r *mjAccordionElementRenderer) addExtraAttribute(k, v string) {
	r.extras.addExtraAttribute(k, v)
}
func (r *mjAccordionElementRenderer) rawExtraAttribute(k string) Opt[string] {
	return r.extras.rawExtraAttribute(k)
}

func (r *mjAccordionElementRenderer) renderChild(c *renderCursor, ch Child) {
	cr := ch.newRenderer(r.ctx)
	for _, k := range accordionChildAttributes {
		if v := r.attr(k); v.OK {
			cr.addExtraAttribute(k, v.V)
		}
	}
	cr.render(c)
}

func (r *mjAccordionElementRenderer) render(c *renderCursor) {
	input := newTag("input").
		addAttr("type", "checkbox").
		addClass("mj-accordion-checkbox").
		addStyle("display", "none")
	div := tagDiv()
	label := newTag("label").
		addClass("mj-accordion-element").
		addStyle("font-size", "13px").
		maybeStyle("font-family", r.rawAttribute("font-family"))
	td := tagTd().
		addStyle("padding", "0px").
		maybeStyle("background-color", r.attr("background-color"))
	tr := tagTr().maybeClass(r.attr("css-class"))
	tr.open(c.buf)
	td.open(c.buf)
	label.open(c.buf)
	c.buf.startNegationConditional()
	input.closed(c.buf)
	c.buf.endNegationConditional()
	div.open(c.buf)
	title := r.e.Title
	if title == nil {
		title = &MjAccordionTitle{}
	}
	r.renderChild(c, title)
	text := r.e.Text
	if text == nil {
		text = &MjAccordionText{}
	}
	r.renderChild(c, text)
	div.close(c.buf)
	label.close(c.buf)
	td.close(c.buf)
	tr.close(c.buf)
}
