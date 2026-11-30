package mjml

import "github.com/starrhorne/mgml/internal/jsonx"

// JSON encodes the document as the mrml JSON AST.
func (m *Mjml) JSON() []byte {
	dst := []byte(`{"type":"mjml"`)
	a := m.Attributes
	if a.Owa.OK || a.Lang.OK || a.Dir.OK {
		dst = append(dst, `,"attributes":{`...)
		first := true
		for _, f := range []struct {
			k string
			v Opt[string]
		}{{"owa", a.Owa}, {"lang", a.Lang}, {"dir", a.Dir}} {
			if !f.v.OK {
				continue
			}
			if !first {
				dst = append(dst, ',')
			}
			first = false
			dst = jsonx.AppendString(dst, f.k)
			dst = append(dst, ':')
			dst = jsonx.AppendString(dst, f.v.V)
		}
		dst = append(dst, '}')
	}
	if m.Head != nil || m.Body != nil {
		dst = append(dst, `,"children":[`...)
		if m.Head != nil {
			dst = m.Head.appendJSON(dst)
		}
		if m.Body != nil {
			if m.Head != nil {
				dst = append(dst, ',')
			}
			dst = m.Body.appendJSON(dst)
		}
		dst = append(dst, ']')
	}
	return append(dst, '}')
}

func decodeMjml(v jsonx.Value) (*Mjml, error) {
	f, err := componentFields(v, TagMjml)
	if err != nil {
		return nil, err
	}
	m := &Mjml{}
	if f.attrs != nil && f.attrs.Kind != jsonx.Null {
		if f.attrs.Kind != jsonx.Object {
			return nil, errJSON("mjml: attributes must be an object")
		}
		seen := map[string]bool{}
		for _, mem := range f.attrs.Obj {
			var slot *Opt[string]
			switch mem.Key {
			case "owa":
				slot = &m.Attributes.Owa
			case "lang":
				slot = &m.Attributes.Lang
			case "dir":
				slot = &m.Attributes.Dir
			default:
				continue
			}
			if seen[mem.Key] {
				return nil, errJSON("mjml: duplicate attribute " + mem.Key)
			}
			seen[mem.Key] = true
			switch mem.Value.Kind {
			case jsonx.String:
				*slot = Some(mem.Value.Str)
			case jsonx.Null:
			default:
				return nil, errJSON("mjml: attribute must be a string")
			}
		}
	}
	if f.children != nil {
		if f.children.Kind != jsonx.Array {
			return nil, errJSON("mjml: children must be an array")
		}
		for _, c := range f.children.Arr {
			if h, err := decodeMjHead(c); err == nil {
				m.Head = h
				continue
			}
			b, err := decodeMjBody(c)
			if err != nil {
				return nil, err
			}
			m.Body = b
		}
	}
	return m, nil
}

func (m *Mjml) print(p *printer) {
	p.indent()
	p.openTag(TagMjml)
	if m.Attributes.Dir.OK {
		p.attr("dir", m.Attributes.Dir)
	}
	if m.Attributes.Lang.OK {
		p.attr("lang", m.Attributes.Lang)
	}
	if m.Attributes.Owa.OK {
		p.attr("owa", m.Attributes.Owa)
	}
	if m.Head == nil && m.Body == nil {
		p.closedTag()
		p.newline()
		return
	}
	p.closeTag()
	p.newline()
	p.level++
	if m.Head != nil {
		m.Head.print(p)
	}
	if m.Body != nil {
		m.Body.print(p)
	}
	p.level--
	p.indent()
	p.endTag(TagMjml)
	p.newline()
}

// PrintDense prints the document without indentation or newlines.
func (m *Mjml) PrintDense() string {
	p := &printer{}
	m.print(p)
	return p.sb.String()
}

// PrintPretty prints the document with 2-space indentation; it ends with
// a newline.
func (m *Mjml) PrintPretty() string {
	p := &printer{pretty: true}
	m.print(p)
	return p.sb.String()
}
