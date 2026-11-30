package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/jsonx"
)

func parseMjStyle(c *cursor, tag token) (*MjStyle, error) {
	e := &MjStyle{}
	err := parseWithChildren(c,
		func() error {
			seen := false
			for {
				a, ok, err := c.nextAttribute()
				if err != nil {
					return err
				}
				if !ok {
					return nil
				}
				if a.local != "inline" {
					c.warn(WarnUnexpectedAttribute, a.span)
					continue
				}
				if isDuplicateAttr(c, &seen, a.span) {
					continue
				}
				e.Inline = a.value
			}
		},
		func() (err error) { e.Content, err = parseStringChildren(c); return })
	if err != nil {
		return nil, err
	}
	return e, nil
}

// isInline reports whether the style is inline="inline": its rules are
// applied to style attributes after the render (inline_css.go) instead of
// being written to a <style> element.
func (e *MjStyle) isInline() bool { return e.Inline.OK && e.Inline.V == "inline" }

func (e *MjStyle) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-style"`...)
	if e.Inline.OK {
		dst = append(dst, `,"attributes":{"inline":`...)
		dst = jsonx.AppendString(dst, e.Inline.V)
		dst = append(dst, '}')
	}
	if e.Content != "" {
		dst = append(dst, `,"children":`...)
		dst = jsonx.AppendString(dst, e.Content)
	}
	return append(dst, '}')
}

// print: dense keeps the content verbatim (B14); pretty re-indents lines.
// The inline attribute is kept (mrml drops it), so a printed document that
// is parsed again still has its CSS inlining.
func (e *MjStyle) print(p *printer) {
	open := func() {
		p.openTag(TagMjStyle)
		if e.Inline.OK {
			p.attr("inline", e.Inline)
		}
		p.closeTag()
	}
	if !p.pretty {
		open()
		p.pushStr(e.Content)
		p.pushStr("</mj-style>")
		return
	}
	p.indent()
	open()
	p.newline()
	p.level++
	for _, line := range strings.Split(e.Content, "\n") {
		p.indent()
		p.pushStr(trimRust(line))
		p.newline()
	}
	p.level--
	p.indent()
	p.pushStr("</mj-style>")
	p.newline()
}

func decodeMjStyle(v jsonx.Value) (*MjStyle, error) {
	f, err := componentFields(v, TagMjStyle)
	if err != nil {
		return nil, err
	}
	e := &MjStyle{}
	if f.attrs != nil && f.attrs.Kind != jsonx.Null {
		if f.attrs.Kind != jsonx.Object {
			return nil, errJSON("mj-style: attributes must be an object")
		}
		seen := false
		for _, m := range f.attrs.Obj {
			if m.Key != "inline" {
				continue
			}
			if seen {
				return nil, errJSON("mj-style: duplicate inline")
			}
			seen = true
			switch m.Value.Kind {
			case jsonx.String:
				e.Inline = Some(m.Value.Str)
			case jsonx.Null:
			default:
				return nil, errJSON("mj-style: inline must be a string")
			}
		}
	}
	if e.Content, err = decodeStringChildren(f.children); err != nil {
		return nil, err
	}
	return e, nil
}
