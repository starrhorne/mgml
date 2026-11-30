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

// newRenderer: not implemented yet (stub).
func (e *MjAccordionText) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
