package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjImage parses MjImage (leaf, no depth).
func parseMjImage(c *cursor, tag token) (*MjImage, error) {
	e := &MjImage{}
	if err := parseLeafElement(c, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjImage) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjImage, &e.Attributes, nil)
}
func (e *MjImage) print(p *printer) { printComponent(p, TagMjImage, &e.Attributes, nil) }

func decodeMjImage(v jsonx.Value) (*MjImage, error) {
	e := &MjImage{}
	if err := decodeLeaf(v, TagMjImage, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjImage) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjImage) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
