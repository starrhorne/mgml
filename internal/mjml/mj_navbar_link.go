package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjNavbarLink parses MjNavbarLink (generic component, raw children).
func parseMjNavbarLink(c *cursor, tag token) (*MjNavbarLink, error) {
	e := &MjNavbarLink{}
	if err := parseElement(c, &e.Element, parseRawChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbarLink) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjNavbarLink, &e.Attributes, e.Children)
}
func (e *MjNavbarLink) print(p *printer) {
	printComponent(p, TagMjNavbarLink, &e.Attributes, e.Children)
}

func decodeMjNavbarLink(v jsonx.Value) (*MjNavbarLink, error) {
	e := &MjNavbarLink{}
	if err := decodeElement(v, TagMjNavbarLink, &e.Element, decodeRawChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbarLink) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjNavbarLink) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
