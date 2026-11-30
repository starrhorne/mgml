package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

func parseMjBreakpoint(c *cursor, tag token) (*MjBreakpoint, error) {
	e := &MjBreakpoint{}
	err := parseLeaf(c, func() error {
		return parseHeadStringAttrs(c, map[string]*string{"width": &e.Width})
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjBreakpoint) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-breakpoint"`...)
	if e.Width != "" {
		dst = append(dst, `,"attributes":{"width":`...)
		dst = jsonx.AppendString(dst, e.Width)
		dst = append(dst, '}')
	}
	return append(dst, '}')
}

func (e *MjBreakpoint) print(p *printer) {
	p.indent()
	p.openTag(TagMjBreakpoint)
	p.attr("width", Some(e.Width))
	p.closedTag()
	p.newline()
}

func decodeMjBreakpoint(v jsonx.Value) (*MjBreakpoint, error) {
	f, err := componentFields(v, TagMjBreakpoint)
	if err != nil {
		return nil, err
	}
	if err := decodeNoChildren(f.children); err != nil {
		return nil, err
	}
	e := &MjBreakpoint{}
	if f.attrs != nil && f.attrs.Kind != jsonx.Null {
		if err := decodeStructStrings(f.attrs, map[string]*string{"width": &e.Width}); err != nil {
			return nil, err
		}
	}
	return e, nil
}
