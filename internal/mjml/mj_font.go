package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// parseHeadStringAttrs parses custom attributes matched on (local, Some
// value) with B16; anything else warns.
func parseHeadStringAttrs(c *cursor, slots map[string]*string) error {
	seen := map[string]bool{}
	for {
		a, ok, err := c.nextAttribute()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		slot, known := slots[a.local]
		if !known || !a.value.OK {
			c.warn(WarnUnexpectedAttribute, a.span)
			continue
		}
		s := seen[a.local]
		if !isDuplicateAttr(c, &s, a.span) {
			*slot = a.value.V
		}
		seen[a.local] = true
	}
}

func parseMjFont(c *cursor, tag token) (*MjFont, error) {
	e := &MjFont{}
	err := parseLeaf(c, func() error {
		return parseHeadStringAttrs(c, map[string]*string{"name": &e.Name, "href": &e.Href})
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjFont) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-font","attributes":{"name":`...)
	dst = jsonx.AppendString(dst, e.Name)
	dst = append(dst, `,"href":`...)
	dst = jsonx.AppendString(dst, e.Href)
	return append(dst, "}}"...)
}

func (e *MjFont) print(p *printer) {
	p.indent()
	p.openTag(TagMjFont)
	p.attr("name", Some(e.Name))
	p.attr("href", Some(e.Href))
	p.closedTag()
	p.newline()
}

// decodeStructStrings decodes a serde-derived struct of required string
// fields: unknown keys ignored, duplicates and non-strings are errors.
func decodeStructStrings(v *jsonx.Value, slots map[string]*string) error {
	if v.Kind != jsonx.Object {
		return errJSON("attributes must be an object")
	}
	seen := map[string]bool{}
	for _, m := range v.Obj {
		slot, ok := slots[m.Key]
		if !ok {
			continue
		}
		if seen[m.Key] {
			return errJSON("duplicate field " + m.Key)
		}
		seen[m.Key] = true
		if m.Value.Kind != jsonx.String {
			return errJSON(m.Key + " must be a string")
		}
		*slot = m.Value.Str
	}
	for k := range slots {
		if !seen[k] {
			return errJSON("missing field " + k)
		}
	}
	return nil
}

func decodeMjFont(v jsonx.Value) (*MjFont, error) {
	f, err := componentFields(v, TagMjFont)
	if err != nil {
		return nil, err
	}
	if err := decodeNoChildren(f.children); err != nil {
		return nil, err
	}
	if f.attrs == nil || f.attrs.Kind == jsonx.Null {
		return nil, errJSON("mj-font: missing attributes")
	}
	e := &MjFont{}
	if err := decodeStructStrings(f.attrs, map[string]*string{"name": &e.Name, "href": &e.Href}); err != nil {
		return nil, err
	}
	return e, nil
}
