package mjml

import "github.com/starrhorne/mgml/internal/htmltok"

// parseRawChildren is parse_raw_children (parser.md 5.6).
func parseRawChildren(c *cursor) ([]Child, error) {
	var out []Child
	for {
		t, err := c.assertNext()
		if err != nil {
			return nil, err
		}
		switch t.kind {
		case htmltok.Comment:
			out = append(out, &Comment{Content: t.text})
		case htmltok.ElementStart:
			n, err := parseRawNode(c, t)
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		case htmltok.Text:
			out = append(out, &Text{Content: t.text})
		case htmltok.ElementClose:
			if IsVoidElement(t.local) {
				if equalFoldASCII(t.local, "br") {
					out = append(out, &Node{Tag: "br"})
				}
				continue
			}
			c.rewind(t)
			return out, nil
		case htmltok.CondCommentStart, htmltok.CondCommentEnd:
			out = append(out, &ConditionalComment{Content: t.text})
		default:
			return nil, c.unexpected(t)
		}
	}
}

// parseRawNode parses a raw element in raw context; the tag keeps its prefix.
func parseRawNode(c *cursor, tag token) (*Node, error) {
	attrs, err := parseAttrsMap(c)
	if err != nil {
		return nil, err
	}
	empty, err := c.assertElementEnd()
	if err != nil {
		return nil, err
	}
	n := &Node{Tag: tag.qualifiedName(), Attributes: attrs}
	if empty || IsVoidElement(tag.local) {
		return n, nil
	}
	if err := c.enterNested(); err != nil {
		return nil, err
	}
	children, err := parseRawChildren(c)
	c.leaveNested()
	if err != nil {
		return nil, err
	}
	n.Children = children
	if err := c.assertElementClose(); err != nil {
		return nil, err
	}
	return n, nil
}
