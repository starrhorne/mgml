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

type mjSpacerRenderer struct {
	base
	e *MjSpacer
}

func (e *MjSpacer) newRenderer(ctx *renderContext) renderer {
	r := &mjSpacerRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjSpacerRenderer) tag() string                       { return TagMjSpacer }
func (r *mjSpacerRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

func (r *mjSpacerRenderer) defaultAttribute(k string) Opt[string] {
	if k == "height" {
		return Some("20px")
	}
	return Opt[string]{}
}

func (r *mjSpacerRenderer) render(c *renderCursor) {
	h := r.attr("height")
	tagDiv().maybeStyle("height", h).maybeStyle("line-height", h).text(c.buf, "&#8202;")
}
