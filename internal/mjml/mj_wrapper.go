package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjWrapper parses MjWrapper (generic component, body children).
func parseMjWrapper(c *cursor, tag token) (*MjWrapper, error) {
	e := &MjWrapper{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjWrapper) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjWrapper, &e.Attributes, e.Children)
}
func (e *MjWrapper) print(p *printer) { printComponent(p, TagMjWrapper, &e.Attributes, e.Children) }

func decodeMjWrapper(v jsonx.Value) (*MjWrapper, error) {
	e := &MjWrapper{}
	if err := decodeElement(v, TagMjWrapper, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjWrapper) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjWrapper) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
