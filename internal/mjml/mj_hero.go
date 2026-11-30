package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjHero parses MjHero (generic component, body children).
func parseMjHero(c *cursor, tag token) (*MjHero, error) {
	e := &MjHero{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjHero) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjHero, &e.Attributes, e.Children)
}
func (e *MjHero) print(p *printer) { printComponent(p, TagMjHero, &e.Attributes, e.Children) }

func decodeMjHero(v jsonx.Value) (*MjHero, error) {
	e := &MjHero{}
	if err := decodeElement(v, TagMjHero, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjHero) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjHero) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
