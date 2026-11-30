package mjml

import "github.com/starrhorne/mgml/internal/htmltok"

// parseMjml parses the <mjml> element (generic Component with custom
// attributes and children).
func parseMjml(c *cursor, tag token) (*Mjml, error) {
	m := &Mjml{}
	err := parseWithChildren(c,
		func() error { return parseMjmlAttributes(c, &m.Attributes) },
		func() error { return parseMjmlChildren(c, m) })
	if err != nil {
		return nil, err
	}
	return m, nil
}

func parseMjmlAttributes(c *cursor, a *MjmlAttributes) error {
	var seenOwa, seenLang, seenDir bool
	for {
		t, ok, err := c.nextAttribute()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		var slot *Opt[string]
		var seen *bool
		switch t.local {
		case "owa":
			slot, seen = &a.Owa, &seenOwa
		case "lang":
			slot, seen = &a.Lang, &seenLang
		case "dir":
			slot, seen = &a.Dir, &seenDir
		default:
			c.warn(WarnUnexpectedAttribute, t.span)
			continue
		}
		if !isDuplicateAttr(c, seen, t.span) {
			*slot = t.value
		}
	}
}

// parseMjmlChildren is ParseChildren<MjmlChildren> (parser.md 6.2). It fills
// m.Head and m.Body.
func parseMjmlChildren(c *cursor, m *Mjml) error {
	for {
		t, err := c.assertNext()
		if err != nil {
			return err
		}
		switch {
		case t.kind == htmltok.ElementClose && t.local == TagMjml:
			c.rewind(t)
			return nil
		case t.kind == htmltok.Text && isBlank(t.text):
		case t.kind == htmltok.Comment:
		case t.kind == htmltok.ElementStart && t.prefix != "":
			c.warn(WarnUnexpectedElement, t.span)
			if _, err := parseBodyChild(c, t); err != nil {
				return err
			}
		case t.kind == htmltok.ElementStart:
			switch t.local {
			case TagMjHead:
				h, err := parseMjHead(c, t)
				if err != nil {
					return err
				}
				m.Head = h
			case TagMjBody:
				b, err := parseMjBody(c, t)
				if err != nil {
					return err
				}
				m.Body = b
			case TagMjInclude:
				head, body, err := parseMjmlInclude(c, t)
				if err != nil {
					return err
				}
				if head != nil {
					m.Head = head
				}
				if body != nil {
					m.Body = body
				}
			default:
				// parseBodyChild warns for an unknown mj-* itself.
				if !isUnknownMjElement(t.local) {
					c.warn(WarnUnexpectedElement, t.span)
				}
				if _, err := parseBodyChild(c, t); err != nil {
					return err
				}
			}
		default:
			return c.unexpected(t)
		}
	}
}
