package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseMjRaw parses mj-raw in mj-body and mj-head. Its content is opaque,
// as in mjml (M1): one text child, written as it is, or none when empty. So
// whitespace in it stays, DisableComments does not remove comments in it,
// its HTML does not count toward the element depth limit and gives no
// warnings, and an HTML element may be opened in one mj-raw and closed in
// a later one. FromJSON still accepts element children. The other ending
// tags use opaqueChildren (R11), which also drops content that is only
// whitespace.
func parseMjRaw(c *cursor, tag token) (*MjRaw, error) {
	e := &MjRaw{}
	err := parseWithChildren(c,
		func() error { return parseAttrsEmpty(c) },
		func() error {
			text, err := c.readOpaque(TagMjRaw)
			if err == nil && text != "" {
				e.Children = []Child{&Text{Content: text}}
			}
			return err
		})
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
