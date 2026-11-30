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

// newRenderer: not implemented yet (stub).
func (e *MjAccordionTitle) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
