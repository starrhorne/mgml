package mjml

import (
	"errors"

	"github.com/starrhorne/mgml/internal/jsonx"
)

// errJSON builds a JSON decode error. The root package wraps every decode
// error in ErrInvalidJSON; the message is informative only.
func errJSON(msg string) error { return errors.New("mjml json: " + msg) }

// appendComponentJSON writes the generic component shape:
// {"type":tag[,"attributes":{...}][,"children":[...]]}.
func appendComponentJSON(dst []byte, tag string, attrs *AttrMap, children []Child) []byte {
	dst = append(dst, `{"type":`...)
	dst = jsonx.AppendString(dst, tag)
	if attrs != nil && attrs.Len() > 0 {
		dst = append(dst, `,"attributes":`...)
		dst = appendAttrMapJSON(dst, attrs)
	}
	if len(children) > 0 {
		dst = append(dst, `,"children":`...)
		dst = appendChildrenJSON(dst, children)
	}
	return append(dst, '}')
}

// appendAttrMapJSON writes the map in insertion order; valueless -> null.
func appendAttrMapJSON(dst []byte, m *AttrMap) []byte {
	dst = append(dst, '{')
	for i, a := range m.Items() {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = jsonx.AppendString(dst, a.Name)
		dst = append(dst, ':')
		if a.Value.OK {
			dst = jsonx.AppendString(dst, a.Value.V)
		} else {
			dst = append(dst, "null"...)
		}
	}
	return append(dst, '}')
}

func appendChildrenJSON(dst []byte, cs []Child) []byte {
	dst = append(dst, '[')
	for i, c := range cs {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = c.appendJSON(dst)
	}
	return append(dst, ']')
}

// fields holds the attributes and children members of a component object.
type fields struct{ attrs, children *jsonx.Value } // nil = key absent

// componentFields checks the generic rules: v is an object; only the keys
// type, attributes, children; no duplicate of those; type is a string equal
// to tag.
func componentFields(v jsonx.Value, tag string) (fields, error) {
	var f fields
	if v.Kind != jsonx.Object {
		return f, errJSON(tag + ": expected an object")
	}
	var typ *jsonx.Value
	for i := range v.Obj {
		m := &v.Obj[i]
		var slot **jsonx.Value
		switch m.Key {
		case "type":
			slot = &typ
		case "attributes":
			slot = &f.attrs
		case "children":
			slot = &f.children
		default:
			return f, errJSON(tag + ": unknown field " + m.Key)
		}
		if *slot != nil {
			return f, errJSON(tag + ": duplicate field " + m.Key)
		}
		*slot = &m.Value
	}
	if typ == nil {
		return f, errJSON(tag + ": missing type")
	}
	if typ.Kind != jsonx.String || typ.Str != tag {
		return f, errJSON(tag + ": wrong type")
	}
	return f, nil
}

// decodeAttrMap: absent -> empty; object of string or null; a duplicate key
// replaces the value at the first position; anything else is an error.
func decodeAttrMap(v *jsonx.Value) (AttrMap, error) {
	var m AttrMap
	if v == nil {
		return m, nil
	}
	if v.Kind != jsonx.Object {
		return m, errJSON("attributes must be an object")
	}
	for _, mem := range v.Obj {
		switch mem.Value.Kind {
		case jsonx.String:
			m.Set(mem.Key, Some(mem.Value.Str))
		case jsonx.Null:
			m.Set(mem.Key, None[string]())
		default:
			return m, errJSON("attribute values must be strings or null")
		}
	}
	return m, nil
}

// decodeNoAttrs: absent or null only.
func decodeNoAttrs(v *jsonx.Value) error {
	if v != nil && v.Kind != jsonx.Null {
		return errJSON("unexpected attributes")
	}
	return nil
}

// decodeNoChildren: absent or null only ([] is an error).
func decodeNoChildren(v *jsonx.Value) error {
	if v != nil && v.Kind != jsonx.Null {
		return errJSON("unexpected children")
	}
	return nil
}

// decodeStringChildren: absent -> ""; a string only.
func decodeStringChildren(v *jsonx.Value) (string, error) {
	if v == nil {
		return "", nil
	}
	if v.Kind != jsonx.String {
		return "", errJSON("children must be a string")
	}
	return v.Str, nil
}

// decodeChildArray: absent -> empty; must be an array.
func decodeChildArray(v *jsonx.Value, one func(jsonx.Value) (Child, error)) ([]Child, error) {
	if v == nil {
		return nil, nil
	}
	if v.Kind != jsonx.Array {
		return nil, errJSON("children must be an array")
	}
	var out []Child
	for _, c := range v.Arr {
		ch, err := one(c)
		if err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, nil
}

// decodeInContext implements the untagged decoding of one child: a string is
// Text when strings is true; an object with a type found in table is decoded
// by it; on failure or no entry, fallback (if any) is tried.
func decodeInContext(v jsonx.Value, table map[string]decodeFn, strings bool, fallback decodeFn) (Child, error) {
	switch v.Kind {
	case jsonx.String:
		if strings {
			return &Text{Content: v.Str}, nil
		}
		return nil, errJSON("unexpected string")
	case jsonx.Object:
		var err error = errJSON("unknown type")
		if t, _ := v.Get("type"); t != nil && t.Kind == jsonx.String {
			if f, ok := table[t.Str]; ok {
				var ch Child
				ch, err = f(v)
				if err == nil {
					return ch, nil
				}
			}
		}
		if fallback != nil {
			return fallback(v)
		}
		return nil, err
	}
	return nil, errJSON("unexpected value")
}

// decodeBodyChild is MjBodyChild (D24).
func decodeBodyChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, bodyDecoders, true, func(v jsonx.Value) (Child, error) {
		return decodeNode(v, decodeBodyChild)
	})
}

// decodeRawChild is MjRawChild: strings are ConditionalComment (same output
// as Text).
func decodeRawChild(v jsonx.Value) (Child, error) {
	if v.Kind == jsonx.String {
		return &ConditionalComment{Content: v.Str}, nil
	}
	return decodeInContext(v, rawDecoders, false, func(v jsonx.Value) (Child, error) {
		return decodeNode(v, decodeRawChild)
	})
}

// decodeHeadChild is MjHeadChild: no Node, no Text.
func decodeHeadChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, headDecoders, false, nil)
}

// decodeIncludeHeadChild is MjIncludeHeadChild: Text allowed.
func decodeIncludeHeadChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, includeHeadDecoders, true, nil)
}

// decodeNode decodes a generic Node with any type string.
func decodeNode(v jsonx.Value, child func(jsonx.Value) (Child, error)) (*Node, error) {
	if v.Kind != jsonx.Object {
		return nil, errJSON("node: expected an object")
	}
	t, _ := v.Get("type")
	if t == nil || t.Kind != jsonx.String {
		return nil, errJSON("node: missing type")
	}
	f, err := componentFields(v, t.Str)
	if err != nil {
		return nil, err
	}
	n := &Node{Tag: t.Str}
	if n.Attributes, err = decodeAttrMap(f.attrs); err != nil {
		return nil, err
	}
	if n.Children, err = decodeChildArray(f.children, child); err != nil {
		return nil, err
	}
	return n, nil
}

// decodeElement decodes the generic AttrMap + Vec children shape.
func decodeElement(v jsonx.Value, tag string, e *Element, child func(jsonx.Value) (Child, error)) error {
	f, err := componentFields(v, tag)
	if err != nil {
		return err
	}
	if e.Attributes, err = decodeAttrMap(f.attrs); err != nil {
		return err
	}
	e.Children, err = decodeChildArray(f.children, child)
	return err
}

// decodeLeaf decodes the generic AttrMap + () children shape.
func decodeLeaf(v jsonx.Value, tag string, l *Leaf) error {
	f, err := componentFields(v, tag)
	if err != nil {
		return err
	}
	if l.Attributes, err = decodeAttrMap(f.attrs); err != nil {
		return err
	}
	return decodeNoChildren(f.children)
}

// childrenOnly builds a decoder for a restricted children context: the given
// tags (Comment included if listed), no strings, no fallback.
func childrenOnly(table map[string]decodeFn) func(jsonx.Value) (Child, error) {
	return func(v jsonx.Value) (Child, error) { return decodeInContext(v, table, false, nil) }
}

// DecodeJSON decodes the mrml JSON AST.
func DecodeJSON(data []byte) (*Mjml, error) {
	v, err := jsonx.Parse(data)
	if err != nil {
		return nil, err
	}
	return decodeMjml(v)
}
