package mjml

import (
	"github.com/starrhorne/mgml/internal/htmltok"
	"github.com/starrhorne/mgml/internal/jsonx"
)

// ---- parse ----

func parseMjAttributes(c *cursor, tag token) (*MjAttributes, error) {
	a := &MjAttributes{}
	err := parseWithChildren(c,
		func() error { return parseAttrsEmpty(c) },
		func() (err error) { a.Children, err = parseMjAttributesChildren(c); return })
	if err != nil {
		return nil, err
	}
	return a, nil
}

// parseMjAttributesChildren: mj-include is spliced in; mj-all, mj-class,
// any other tag is an mj-element. Text and comments are unexpected.
func parseMjAttributesChildren(c *cursor) ([]Child, error) {
	var out []Child
	for {
		t, err := c.assertNext()
		if err != nil {
			return nil, err
		}
		switch t.kind {
		case htmltok.ElementStart:
			switch t.local {
			case TagMjInclude:
				cs, err := parseAttributesInclude(c, t)
				if err != nil {
					return nil, err
				}
				out = append(out, cs...)
			case TagMjAll:
				e := &MjAll{}
				if err := parseLeafElement(c, &e.Leaf); err != nil {
					return nil, err
				}
				out = append(out, e)
			case TagMjClass:
				e, err := parseMjClass(c, t)
				if err != nil {
					return nil, err
				}
				out = append(out, e)
			default:
				e := &MjElement{Name: t.local}
				if err := parseLeaf(c, func() (err error) { e.Attributes, err = parseAttrsMap(c); return }); err != nil {
					return nil, err
				}
				out = append(out, e)
			}
		case htmltok.ElementClose:
			c.rewind(t)
			return out, nil
		default:
			return nil, c.unexpected(t)
		}
	}
}

func parseMjClass(c *cursor, tag token) (*MjClass, error) {
	others, err := parseAttrsMap(c)
	if err != nil {
		return nil, err
	}
	name, _ := others.Remove("name")
	if !name.OK {
		e := c.errAt(ErrMissingAttribute, tag.localSpan)
		e.Attribute = "name"
		return nil, e
	}
	empty, err := c.assertElementEnd()
	if err != nil {
		return nil, err
	}
	if !empty {
		if err := c.assertElementClose(); err != nil {
			return nil, err
		}
	}
	return &MjClass{Name: name.V, Attributes: others}, nil
}

// ---- JSON ----

func (e *MjAttributes) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjAttributes, nil, e.Children)
}

func (e *MjAll) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjAll, &e.Attributes, nil)
}

func (e *MjClass) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-class","attributes":{"name":`...)
	dst = jsonx.AppendString(dst, e.Name)
	for _, a := range e.Attributes.Items() {
		dst = append(dst, ',')
		dst = jsonx.AppendString(dst, a.Name)
		dst = append(dst, ':')
		if a.Value.OK {
			dst = jsonx.AppendString(dst, a.Value.V)
		} else {
			dst = append(dst, "null"...)
		}
	}
	return append(dst, "}}"...)
}

func (e *MjElement) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-element","name":`...)
	dst = jsonx.AppendString(dst, e.Name)
	if e.Attributes.Len() > 0 {
		dst = append(dst, `,"attributes":`...)
		dst = appendAttrMapJSON(dst, &e.Attributes)
	}
	return append(dst, '}')
}

func decodeMjAttributes(v jsonx.Value) (*MjAttributes, error) {
	f, err := componentFields(v, TagMjAttributes)
	if err != nil {
		return nil, err
	}
	if err := decodeNoAttrs(f.attrs); err != nil {
		return nil, err
	}
	a := &MjAttributes{}
	if a.Children, err = decodeChildArray(f.children, decodeMjAttributesChild); err != nil {
		return nil, err
	}
	return a, nil
}

// decodeMjAttributesChild tries mj-all, mj-class, mj-element in order.
func decodeMjAttributesChild(v jsonx.Value) (Child, error) {
	if e, err := decodeMjAll(v); err == nil {
		return e, nil
	}
	if e, err := decodeMjClass(v); err == nil {
		return e, nil
	}
	return decodeMjElement(v)
}

func decodeMjAll(v jsonx.Value) (*MjAll, error) {
	e := &MjAll{}
	if err := decodeLeaf(v, TagMjAll, &e.Leaf); err != nil {
		return nil, err
	}
	return e, nil
}

func decodeMjClass(v jsonx.Value) (*MjClass, error) {
	f, err := componentFields(v, TagMjClass)
	if err != nil {
		return nil, err
	}
	if err := decodeNoChildren(f.children); err != nil {
		return nil, err
	}
	if f.attrs == nil || f.attrs.Kind != jsonx.Object {
		return nil, errJSON("mj-class: attributes must be an object")
	}
	e := &MjClass{}
	var name Opt[string]
	for _, m := range f.attrs.Obj {
		if m.Key == "name" {
			if name.OK || m.Value.Kind != jsonx.String {
				return nil, errJSON("mj-class: invalid name")
			}
			name = Some(m.Value.Str)
			continue
		}
		switch m.Value.Kind {
		case jsonx.String:
			e.Attributes.Set(m.Key, Some(m.Value.Str))
		case jsonx.Null:
			e.Attributes.Set(m.Key, None[string]())
		default:
			return nil, errJSON("mj-class: invalid attribute value")
		}
	}
	if !name.OK {
		return nil, errJSON("mj-class: missing name")
	}
	e.Name = name.V
	return e, nil
}

// decodeMjElement is the hand-written visitor: keys type, name, attributes
// in any order; duplicates are not errors (last wins).
func decodeMjElement(v jsonx.Value) (*MjElement, error) {
	if v.Kind != jsonx.Object {
		return nil, errJSON("mj-element: expected an object")
	}
	e := &MjElement{}
	for _, m := range v.Obj {
		switch m.Key {
		case "type":
			if m.Value.Kind != jsonx.String || m.Value.Str != TagMjElement {
				return nil, errJSON("mj-element: wrong type")
			}
		case "name":
			if m.Value.Kind != jsonx.String {
				return nil, errJSON("mj-element: name must be a string")
			}
			e.Name = m.Value.Str
		case "attributes":
			mv := m.Value
			attrs, err := decodeAttrMap(&mv)
			if err != nil {
				return nil, err
			}
			e.Attributes = attrs
		default:
			return nil, errJSON("mj-element: unknown field " + m.Key)
		}
	}
	return e, nil
}

// ---- print ----

func (e *MjAttributes) print(p *printer) { printComponent(p, TagMjAttributes, nil, e.Children) }
func (e *MjAll) print(p *printer)        { printComponent(p, TagMjAll, &e.Attributes, nil) }

func (e *MjClass) print(p *printer) {
	p.indent()
	p.openTag(TagMjClass)
	p.attr("name", Some(e.Name))
	p.attrs(&e.Attributes)
	p.closedTag()
	p.newline()
}

func (e *MjElement) print(p *printer) {
	p.indent()
	p.openTag(e.Name)
	p.attrs(&e.Attributes)
	p.closedTag()
	p.newline()
}
