package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjNavbarChildren: comments and MjNavbarLink only; any other element is an
// unexpected-element error at the tag span; text is unexpected.
func parseMjNavbarChildren(c *cursor) ([]Child, error) {
	return parseRestrictedChildren(c, TagMjNavbarLink, func(t token) (Child, error) { return parseMjNavbarLink(c, t) })
}

var mjNavbarDecoders map[string]decodeFn

func init() {
	mjNavbarDecoders = map[string]decodeFn{TagComment: df(decodeComment), TagMjNavbarLink: df(decodeMjNavbarLink)}
}

func decodeMjNavbarChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, mjNavbarDecoders, false, nil)
}

// parseMjNavbar parses MjNavbar (generic component, restricted children).
func parseMjNavbar(c *cursor, tag token) (*MjNavbar, error) {
	e := &MjNavbar{}
	if err := parseElement(c, &e.Element, parseMjNavbarChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbar) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjNavbar, &e.Attributes, e.Children)
}
func (e *MjNavbar) print(p *printer) { printComponent(p, TagMjNavbar, &e.Attributes, e.Children) }

func decodeMjNavbar(v jsonx.Value) (*MjNavbar, error) {
	e := &MjNavbar{}
	if err := decodeElement(v, TagMjNavbar, &e.Element, decodeMjNavbarChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbar) isRaw() bool { return false }

// newRenderer: not implemented yet (stub).
func (e *MjNavbar) newRenderer(ctx *renderContext) renderer { return newStub(ctx) }
