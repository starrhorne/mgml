package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjButton parses MjButton (generic component, body children).
func parseMjButton(c *cursor, tag token) (*MjButton, error) {
	e := &MjButton{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjButton) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjButton, &e.Attributes, e.Children)
}
func (e *MjButton) print(p *printer) { printComponent(p, TagMjButton, &e.Attributes, e.Children) }

func decodeMjButton(v jsonx.Value) (*MjButton, error) {
	e := &MjButton{}
	if err := decodeElement(v, TagMjButton, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjButton) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjButton) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
