package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjSpacer parses MjSpacer (leaf, no depth).
func parseMjSpacer(c *cursor, tag token) (*MjSpacer, error) {
	e := &MjSpacer{}
	if err := parseLeafElement(c, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSpacer) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjSpacer, &e.Attributes, nil)
}
func (e *MjSpacer) print(p *printer) { printComponent(p, TagMjSpacer, &e.Attributes, nil) }

func decodeMjSpacer(v jsonx.Value) (*MjSpacer, error) {
	e := &MjSpacer{}
	if err := decodeLeaf(v, TagMjSpacer, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSpacer) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjSpacer) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
