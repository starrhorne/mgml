package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjCarouselImage parses MjCarouselImage (leaf, no depth).
func parseMjCarouselImage(c *cursor, tag token) (*MjCarouselImage, error) {
	e := &MjCarouselImage{}
	if err := parseLeafElement(c, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjCarouselImage) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjCarouselImage, &e.Attributes, nil)
}
func (e *MjCarouselImage) print(p *printer) {
	printComponent(p, TagMjCarouselImage, &e.Attributes, nil)
}

func decodeMjCarouselImage(v jsonx.Value) (*MjCarouselImage, error) {
	e := &MjCarouselImage{}
	if err := decodeLeaf(v, TagMjCarouselImage, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjCarouselImage) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjCarouselImage) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
