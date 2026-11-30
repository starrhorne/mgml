package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjCarouselChildren: comments and MjCarouselImage only; any other element is an
// unexpected-element error at the tag span; text is unexpected.
func parseMjCarouselChildren(c *cursor) ([]Child, error) {
	return parseRestrictedChildren(c, TagMjCarouselImage, func(t token) (Child, error) { return parseMjCarouselImage(c, t) })
}

var mjCarouselDecoders map[string]decodeFn

func init() {
	mjCarouselDecoders = map[string]decodeFn{TagComment: df(decodeComment), TagMjCarouselImage: df(decodeMjCarouselImage)}
}

func decodeMjCarouselChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, mjCarouselDecoders, false, nil)
}

// parseMjCarousel parses MjCarousel (generic component, restricted children).
func parseMjCarousel(c *cursor, tag token) (*MjCarousel, error) {
	e := &MjCarousel{}
	if err := parseElement(c, &e.Element, parseMjCarouselChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjCarousel) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjCarousel, &e.Attributes, e.Children)
}
func (e *MjCarousel) print(p *printer) { printComponent(p, TagMjCarousel, &e.Attributes, e.Children) }

func decodeMjCarousel(v jsonx.Value) (*MjCarousel, error) {
	e := &MjCarousel{}
	if err := decodeElement(v, TagMjCarousel, &e.Element, decodeMjCarouselChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjCarousel) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjCarousel) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
