package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjAccordionChildren: comments and MjAccordionElement only; any other element is an
// unexpected-element error at the tag span; text is unexpected.
func parseMjAccordionChildren(c *cursor) ([]Child, error) {
	return parseRestrictedChildren(c, TagMjAccordionElement, func(t token) (Child, error) { return parseMjAccordionElement(c, t) })
}

var mjAccordionDecoders map[string]decodeFn

func init() {
	mjAccordionDecoders = map[string]decodeFn{TagComment: df(decodeComment), TagMjAccordionElement: df(decodeMjAccordionElement)}
}

func decodeMjAccordionChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, mjAccordionDecoders, false, nil)
}

// parseMjAccordion parses MjAccordion (generic component, restricted children).
func parseMjAccordion(c *cursor, tag token) (*MjAccordion, error) {
	e := &MjAccordion{}
	if err := parseElement(c, &e.Element, parseMjAccordionChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordion) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjAccordion, &e.Attributes, e.Children)
}
func (e *MjAccordion) print(p *printer) { printComponent(p, TagMjAccordion, &e.Attributes, e.Children) }

func decodeMjAccordion(v jsonx.Value) (*MjAccordion, error) {
	e := &MjAccordion{}
	if err := decodeElement(v, TagMjAccordion, &e.Element, decodeMjAccordionChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordion) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjAccordion) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
