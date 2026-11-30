package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

func parseMjTitle(c *cursor, tag token) (*MjTitle, error) {
	e := &MjTitle{}
	err := parseWithChildren(c,
		func() error { return parseAttrsEmpty(c) },
		func() (err error) { e.Content, err = parseStringChildren(c); return })
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjTitle) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-title"`...)
	if e.Content != "" {
		dst = append(dst, `,"children":`...)
		dst = jsonx.AppendString(dst, e.Content)
	}
	return append(dst, '}')
}

func (e *MjTitle) print(p *printer) {
	p.indent()
	p.pushStr("<mj-title>")
	p.pushStr(e.Content)
	p.pushStr("</mj-title>")
	p.newline()
}

func decodeMjTitle(v jsonx.Value) (*MjTitle, error) {
	f, err := componentFields(v, TagMjTitle)
	if err != nil {
		return nil, err
	}
	if err := decodeNoAttrs(f.attrs); err != nil {
		return nil, err
	}
	e := &MjTitle{}
	if e.Content, err = decodeStringChildren(f.children); err != nil {
		return nil, err
	}
	return e, nil
}
