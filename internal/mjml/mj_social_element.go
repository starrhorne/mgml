package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjSocialElement parses MjSocialElement (generic component, opaque content).
func parseMjSocialElement(c *cursor, tag token) (*MjSocialElement, error) {
	e := &MjSocialElement{}
	if err := parseElement(c, &e.Element, opaqueChildren(TagMjSocialElement)); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSocialElement) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjSocialElement, &e.Attributes, e.Children)
}
func (e *MjSocialElement) print(p *printer) {
	printComponent(p, TagMjSocialElement, &e.Attributes, e.Children)
}

func decodeMjSocialElement(v jsonx.Value) (*MjSocialElement, error) {
	e := &MjSocialElement{}
	if err := decodeElement(v, TagMjSocialElement, &e.Element, decodeRawChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSocialElement) isRaw() bool { return false }
