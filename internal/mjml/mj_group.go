package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjGroup parses MjGroup (generic component, body children).
func parseMjGroup(c *cursor, tag token) (*MjGroup, error) {
	e := &MjGroup{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjGroup) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjGroup, &e.Attributes, e.Children)
}
func (e *MjGroup) print(p *printer) { printComponent(p, TagMjGroup, &e.Attributes, e.Children) }

func decodeMjGroup(v jsonx.Value) (*MjGroup, error) {
	e := &MjGroup{}
	if err := decodeElement(v, TagMjGroup, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjGroup) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjGroup) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
