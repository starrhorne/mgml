package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

func parseMjRaw(c *cursor, tag token) (*MjRaw, error) {
	e := &MjRaw{}
	err := parseWithChildren(c,
		func() error { return parseAttrsEmpty(c) },
		func() (err error) { e.Children, err = parseRawChildren(c); return })
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjRaw) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjRaw, nil, e.Children)
}
func (e *MjRaw) print(p *printer) { printComponent(p, TagMjRaw, nil, e.Children) }

func decodeMjRaw(v jsonx.Value) (*MjRaw, error) {
	f, err := componentFields(v, TagMjRaw)
	if err != nil {
		return nil, err
	}
	if err := decodeNoAttrs(f.attrs); err != nil {
		return nil, err
	}
	e := &MjRaw{}
	if e.Children, err = decodeChildArray(f.children, decodeRawChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjRaw) isRaw() bool { return true }

type mjRawRenderer struct {
	base
	e *MjRaw
}

func (e *MjRaw) newRenderer(ctx *renderContext) renderer {
	r := &mjRawRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjRawRenderer) tag() string { return TagMjRaw }

func (r *mjRawRenderer) render(c *renderCursor) {
	n := len(r.e.Children)
	for i, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		cr.setIndex(i)
		cr.setSiblings(n)
		cr.setRawSiblings(n)
		cr.setContainerWidth(r.containerWidth)
		cr.render(c)
	}
}
