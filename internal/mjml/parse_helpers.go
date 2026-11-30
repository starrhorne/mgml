package mjml

import "github.com/starrhorne/mgml/internal/htmltok"

// parseAttrsMap is parse_attributes_map: first wins; a duplicate gets a
// duplicate-attribute warning at the later attribute's span.
func parseAttrsMap(c *cursor) (AttrMap, error) {
	var m AttrMap
	for {
		a, ok, err := c.nextAttribute()
		if err != nil {
			return AttrMap{}, err
		}
		if !ok {
			return m, nil
		}
		if !m.Add(a.qualifiedName(), a.value) {
			c.warn(WarnDuplicateAttribute, a.span)
		}
	}
}

// parseAttrsEmpty is parse_attributes_empty: every attribute warns (B12).
func parseAttrsEmpty(c *cursor) error {
	for {
		a, ok, err := c.nextAttribute()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		c.warn(WarnUnexpectedAttribute, a.span)
	}
}

// isDuplicateAttr is is_duplicate_attribute (B16).
func isDuplicateAttr(c *cursor, seen *bool, span Span) bool {
	if *seen {
		c.warn(WarnDuplicateAttribute, span)
		return true
	}
	*seen = true
	return false
}

// parseWithChildren is the generic Component parse with children:
// enterNested, attrs, element end, children unless "/>",
// assertElementClose, leaveNested.
func parseWithChildren(c *cursor, attrs func() error, children func() error) error {
	if err := c.enterNested(); err != nil {
		return err
	}
	err := parseAttrsAndChildren(c, attrs, children)
	c.leaveNested()
	return err
}

// parseAttrsAndChildren is parse_attributes_and_children (no depth).
func parseAttrsAndChildren(c *cursor, attrs func() error, children func() error) error {
	if err := attrs(); err != nil {
		return err
	}
	empty, err := c.assertElementEnd()
	if err != nil {
		return err
	}
	if empty {
		return nil
	}
	if err := children(); err != nil {
		return err
	}
	return c.assertElementClose()
}

// parseLeaf is the generic Component parse with () children: attrs, element
// end, assertElementClose unless "/>". No depth.
func parseLeaf(c *cursor, attrs func() error) error {
	if err := attrs(); err != nil {
		return err
	}
	empty, err := c.assertElementEnd()
	if err != nil {
		return err
	}
	if !empty {
		return c.assertElementClose()
	}
	return nil
}

// parseStringChildren is ParseChildren<String>: one optional Text token.
func parseStringChildren(c *cursor) (string, error) {
	t, ok, err := c.nextText()
	if err != nil || !ok {
		return "", err
	}
	return t.text, nil
}

// parseElement parses an AttrMap element with children.
func parseElement(c *cursor, e *Element, children func(*cursor) ([]Child, error)) error {
	return parseWithChildren(c,
		func() (err error) { e.Attributes, err = parseAttrsMap(c); return },
		func() (err error) { e.Children, err = children(c); return })
}

// parseLeafElement parses an AttrMap element without children.
func parseLeafElement(c *cursor, l *Leaf) error {
	return parseLeaf(c, func() (err error) { l.Attributes, err = parseAttrsMap(c); return })
}

// parseRestrictedChildren is the children parser of mj-accordion,
// mj-carousel, mj-navbar and mj-social: comments and the one allowed element
// (allowed); any other element is an unexpected-element error at its tag
// span; anything else is an unexpected token.
func parseRestrictedChildren(c *cursor, allowed string, parse func(token) (Child, error)) ([]Child, error) {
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
			if t.local != allowed {
				return nil, c.errAt(ErrUnexpectedElement, t.span)
			}
			ch, err := parse(t)
			if err != nil {
				return nil, err
			}
			out = append(out, ch)
		case htmltok.ElementClose:
			c.rewind(t)
			return out, nil
		default:
			return nil, c.unexpected(t)
		}
	}
}
