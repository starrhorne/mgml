package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

func (n *Node) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, n.Tag, &n.Attributes, n.Children)
}

// print: " />" only when childless and the tag is void or starts with "mj".
func (n *Node) print(p *printer) {
	p.indent()
	p.openTag(n.Tag)
	p.attrs(&n.Attributes)
	if len(n.Children) == 0 && (len(n.Tag) >= 2 && n.Tag[:2] == "mj" || IsVoidElement(n.Tag)) {
		p.closedTag()
		p.newline()
		return
	}
	p.closeTag()
	p.newline()
	p.level++
	p.children(n.Children)
	p.level--
	p.indent()
	p.endTag(n.Tag)
	p.newline()
}

func (c *Comment) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"comment"`...)
	if c.Content != "" {
		dst = append(dst, `,"children":`...)
		dst = jsonx.AppendString(dst, c.Content)
	}
	return append(dst, '}')
}

func (c *Comment) print(p *printer) {
	p.indent()
	p.pushStr("<!--")
	p.pushStr(c.Content)
	p.pushStr("-->")
	p.newline()
}

// decodeComment: attributes (); children a string.
func decodeComment(v jsonx.Value) (*Comment, error) {
	f, err := componentFields(v, TagComment)
	if err != nil {
		return nil, err
	}
	if err := decodeNoAttrs(f.attrs); err != nil {
		return nil, err
	}
	s, err := decodeStringChildren(f.children)
	if err != nil {
		return nil, err
	}
	return &Comment{Content: s}, nil
}

func (t *Text) appendJSON(dst []byte) []byte { return jsonx.AppendString(dst, t.Content) }

func (t *Text) print(p *printer) {
	p.indent()
	p.pushStr(t.Content)
	p.newline()
}

func (t *ConditionalComment) appendJSON(dst []byte) []byte {
	return jsonx.AppendString(dst, t.Content)
}

func (t *ConditionalComment) print(p *printer) {
	p.indent()
	p.pushStr(t.Content)
	p.newline()
}
