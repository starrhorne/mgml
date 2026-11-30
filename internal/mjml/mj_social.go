package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjSocialChildren: comments and MjSocialElement only; any other element is an
// unexpected-element error at the tag span; text is unexpected.
func parseMjSocialChildren(c *cursor) ([]Child, error) {
	return parseRestrictedChildren(c, TagMjSocialElement, func(t token) (Child, error) { return parseMjSocialElement(c, t) })
}

var mjSocialDecoders map[string]decodeFn

func init() {
	mjSocialDecoders = map[string]decodeFn{TagComment: df(decodeComment), TagMjSocialElement: df(decodeMjSocialElement)}
}

func decodeMjSocialChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, mjSocialDecoders, false, nil)
}

// parseMjSocial parses MjSocial (generic component, restricted children).
func parseMjSocial(c *cursor, tag token) (*MjSocial, error) {
	e := &MjSocial{}
	if err := parseElement(c, &e.Element, parseMjSocialChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSocial) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjSocial, &e.Attributes, e.Children)
}
func (e *MjSocial) print(p *printer) { printComponent(p, TagMjSocial, &e.Attributes, e.Children) }

func decodeMjSocial(v jsonx.Value) (*MjSocial, error) {
	e := &MjSocial{}
	if err := decodeElement(v, TagMjSocial, &e.Element, decodeMjSocialChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjSocial) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjSocial) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
