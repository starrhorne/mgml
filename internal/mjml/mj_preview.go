package mjml

import (
	"github.com/starrhorne/mgml/internal/htmltok"
	"github.com/starrhorne/mgml/internal/jsonx"
)

func parseMjPreview(c *cursor, tag token) (*MjPreview, error) {
	e := &MjPreview{}
	err := parseWithChildren(c,
		func() error { return parseAttrsEmpty(c) },
		func() error {
			for {
				t, err := c.assertNext()
				if err != nil {
					return err
				}
				switch t.kind {
				case htmltok.Comment:
					e.Children = append(e.Children, &Comment{Content: t.text})
				case htmltok.Text:
					e.Children = append(e.Children, &Text{Content: t.text})
				case htmltok.ElementClose:
					c.rewind(t)
					return nil
				default:
					return c.unexpected(t)
				}
			}
		})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjPreview) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-preview"`...)
	if e.One && len(e.Children) == 1 {
		dst = append(dst, `,"children":`...)
		dst = e.Children[0].appendJSON(dst)
	} else if len(e.Children) > 0 {
		dst = append(dst, `,"children":`...)
		dst = appendChildrenJSON(dst, e.Children)
	}
	return append(dst, '}')
}

func (e *MjPreview) print(p *printer) {
	p.indent()
	p.openTag(TagMjPreview)
	p.closeTag()
	for _, c := range e.Children {
		switch x := c.(type) {
		case *Text:
			p.pushStr(x.Content)
		default:
			x.print(p)
		}
	}
	p.endTag(TagMjPreview)
	p.newline()
}

var previewDecoders map[string]decodeFn

func init() { previewDecoders = map[string]decodeFn{TagComment: df(decodeComment)} }

func decodePreviewChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, previewDecoders, true, nil)
}

func decodeMjPreview(v jsonx.Value) (*MjPreview, error) {
	f, err := componentFields(v, TagMjPreview)
	if err != nil {
		return nil, err
	}
	if err := decodeNoAttrs(f.attrs); err != nil {
		return nil, err
	}
	e := &MjPreview{}
	if f.children == nil {
		return e, nil
	}
	if f.children.Kind != jsonx.Array {
		ch, err := decodePreviewChild(*f.children)
		if err != nil {
			return nil, err
		}
		e.Children = []Child{ch}
		e.One = true
		return e, nil
	}
	if e.Children, err = decodeChildArray(f.children, decodePreviewChild); err != nil {
		return nil, err
	}
	return e, nil
}
