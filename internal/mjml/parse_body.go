package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/htmltok"
)

// parseBodyChildren is ParseChildren<Vec<MjBodyChild>> (parser.md 5.5).
// End of input ends the loop; the caller's assertElementClose then fails.
func parseBodyChildren(c *cursor) ([]Child, error) {
	var out []Child
	for {
		t, ok, err := c.next()
		if err != nil {
			return nil, err
		}
		if !ok {
			return out, nil
		}
		switch t.kind {
		case htmltok.Comment:
			out = append(out, &Comment{Content: t.text})
		case htmltok.Text:
			out = append(out, &Text{Content: t.text})
		case htmltok.ElementStart:
			ch, err := parseBodyChild(c, t)
			if err != nil {
				return nil, err
			}
			out = append(out, ch)
		case htmltok.ElementClose:
			if IsVoidElement(t.local) {
				// stray void end tag (B4): `</br>` (any case) is `<br>`, others dropped
				if equalFoldASCII(t.local, "br") {
					out = append(out, &Node{Tag: "br"})
				}
				continue
			}
			c.rewind(t)
			return out, nil
		default:
			return nil, c.unexpected(t)
		}
	}
}

// parseBodyChild parses a body element whose start tag has been read. A
// prefixed element is always a raw node that keeps its prefix (B11).
func parseBodyChild(c *cursor, tag token) (Child, error) {
	if tag.prefix != "" {
		return parseBodyNode(c, tag, tag.qualifiedName())
	}
	if f, ok := bodyParsers[tag.local]; ok {
		return f(c, tag)
	}
	if isUnknownMjElement(tag.local) {
		// An unknown mj-* element (a typing error such as mj-buton) is
		// still a raw node, but gets a warning (S5), or in Strict mode an
		// error.
		if c.st.strict {
			e := c.errAt(ErrUnexpectedElement, tag.span)
			e.Message = "<" + tag.local + "> is not an MJML component; it would be copied to the email as written. " +
				"Fix the name, or remove the element"
			return nil, e
		}
		c.warn(WarnUnexpectedElement, tag.span)
	}
	return parseBodyNode(c, tag, tag.local)
}

// parseBodyNode parses a raw element in body context. name is the tag to
// keep; the void check uses the local name.
func parseBodyNode(c *cursor, tag token, name string) (*Node, error) {
	attrs, err := parseAttrsMap(c)
	if err != nil {
		return nil, err
	}
	empty, err := c.assertElementEnd()
	if err != nil {
		return nil, err
	}
	n := &Node{Tag: name, Attributes: attrs}
	if empty || IsVoidElement(tag.local) {
		return n, nil
	}
	if err := c.enterNested(); err != nil {
		return nil, err
	}
	children, err := parseBodyChildren(c)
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

// isUnknownMjElement reports a name that starts with "mj-" and is not a
// body component. parseBodyChild warns for such an element.
func isUnknownMjElement(local string) bool {
	_, known := bodyParsers[local]
	return !known && strings.HasPrefix(local, "mj-")
}
