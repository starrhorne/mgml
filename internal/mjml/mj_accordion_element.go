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

// newRenderer: not implemented yet (stub).
func (e *MjAccordionElement) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
