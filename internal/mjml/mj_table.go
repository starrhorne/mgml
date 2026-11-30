package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjTable parses MjTable (generic component, body children).
func parseMjTable(c *cursor, tag token) (*MjTable, error) {
	e := &MjTable{}
	if err := parseElement(c, &e.Element, parseBodyChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjTable) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjTable, &e.Attributes, e.Children)
}
func (e *MjTable) print(p *printer) { printComponent(p, TagMjTable, &e.Attributes, e.Children) }

func decodeMjTable(v jsonx.Value) (*MjTable, error) {
	e := &MjTable{}
	if err := decodeElement(v, TagMjTable, &e.Element, decodeBodyChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjTable) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjTable) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
