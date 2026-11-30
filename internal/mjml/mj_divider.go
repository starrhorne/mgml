package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjDivider parses MjDivider (leaf, no depth).
func parseMjDivider(c *cursor, tag token) (*MjDivider, error) {
	e := &MjDivider{}
	if err := parseLeafElement(c, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjDivider) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjDivider, &e.Attributes, nil)
}
func (e *MjDivider) print(p *printer) { printComponent(p, TagMjDivider, &e.Attributes, nil) }

func decodeMjDivider(v jsonx.Value) (*MjDivider, error) {
	e := &MjDivider{}
	if err := decodeLeaf(v, TagMjDivider, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjDivider) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjDivider) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
