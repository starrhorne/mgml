package mjml

import (
	"github.com/starrhorne/mgml/internal/htmltok"
	"github.com/starrhorne/mgml/internal/jsonx"
)

// parseIncludeAttrs parses the attributes of a body or head mj-include:
// path and type (B16), with kinds for the context. An invalid type is an
// immediate invalid-attribute error at the value span.
func parseIncludeAttrs(c *cursor, tag token, kinds map[string]IncludeKind) (string, IncludeKind, error) {
	var path Opt[string]
	kind := IncludeMjml
	var seenPath, seenType bool
	for {
		a, ok, err := c.nextAttribute()
		if err != nil {
			return "", 0, err
		}
		if !ok {
			break
		}
		switch {
		case a.local == "path" && a.value.OK:
			if !isDuplicateAttr(c, &seenPath, a.span) {
				path = a.value
			}
		case a.local == "type" && a.value.OK:
			if isDuplicateAttr(c, &seenType, a.span) {
				continue
			}
			k, ok := kinds[a.value.V]
			if !ok {
				return "", 0, c.errAt(ErrInvalidAttribute, a.valueSpan)
			}
			kind = k
		default:
			c.warn(WarnUnexpectedAttribute, a.span)
		}
	}
	if !path.OK {
		e := c.errAt(ErrMissingAttribute, tag.localSpan)
		e.Attribute = "path"
		return "", 0, e
	}
	return path.V, kind, nil
}

var includeBodyKinds = map[string]IncludeKind{"html": IncludeHTML, "mjml": IncludeMjml}

// parseIncludeBodyChildren is ParseChildren<Vec<MjIncludeBodyChild>>: only
// the 16 body components, comments and text (D11).
func parseIncludeBodyChildren(c *cursor) ([]Child, error) {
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
		case htmltok.ElementStart:
			f, ok := includeBodyParsers[t.local]
			if !ok {
				return nil, c.errAt(ErrUnexpectedElement, t.localSpan)
			}
			ch, err := f(c, t)
			if err != nil {
				return nil, err
			}
			out = append(out, ch)
		case htmltok.ElementClose:
			c.rewind(t)
			return out, nil
		case htmltok.Text:
			out = append(out, &Text{Content: t.text})
		default:
			return nil, c.unexpected(t)
		}
	}
}

// parseIncludeBody parses an mj-include in body context.
func parseIncludeBody(c *cursor, tag token) (Child, error) {
	inc := &MjIncludeBody{}
	err := parseAttrsAndChildren(c,
		func() (err error) {
			inc.Path, inc.Kind, err = parseIncludeAttrs(c, tag, includeBodyKinds)
			return
		},
		func() (err error) { inc.Children, err = parseIncludeBodyChildren(c); return })
	if err != nil {
		return nil, err
	}
	if len(inc.Children) > 0 {
		return inc, nil // D9: an include with content is never loaded
	}
	sub, err := c.loadInclude(inc.Path, tag.localSpan, "mrml-fragment")
	if err != nil {
		return nil, err
	}
	if inc.Kind == IncludeHTML {
		children, err := parseBodyChildren(sub)
		if err != nil {
			return nil, err
		}
		if err := sub.finishInclude(); err != nil {
			return nil, err
		}
		inc.Children = []Child{&MjWrapper{Element{Children: children}}}
		return inc, nil
	}
	children, err := parseIncludeBodyChildren(sub)
	if err != nil {
		return nil, err
	}
	if err := sub.finishInclude(); err != nil {
		return nil, err
	}
	inc.Children = children
	return inc, nil
}

func (e *MjIncludeBody) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-include","attributes":{"path":`...)
	dst = jsonx.AppendString(dst, e.Path)
	if e.Kind == IncludeHTML {
		dst = append(dst, `,"type":"html"`...)
	}
	dst = append(dst, '}')
	if len(e.Children) > 0 {
		dst = append(dst, `,"children":`...)
		dst = appendChildrenJSON(dst, e.Children)
	}
	return append(dst, '}')
}

func (e *MjIncludeBody) print(p *printer) {
	p.indent()
	p.openTag(TagMjInclude)
	p.attr("path", Some(e.Path))
	if e.Kind == IncludeHTML {
		p.attr("type", Some("html"))
	}
	p.closedTag()
	p.newline()
}

// decodeIncludeBody decodes a body mj-include (fields path and type).
func decodeIncludeBody(v jsonx.Value) (*MjIncludeBody, error) {
	f, err := componentFields(v, TagMjInclude)
	if err != nil {
		return nil, err
	}
	if f.attrs == nil {
		return nil, errJSON("mj-include: missing attributes")
	}
	inc := &MjIncludeBody{}
	path, kind, err := decodeIncludeAttrs(f.attrs, false)
	if err != nil {
		return nil, err
	}
	inc.Path, inc.Kind = path, kind
	inc.Children, err = decodeChildArray(f.children, decodeIncludeBodyChild)
	if err != nil {
		return nil, err
	}
	return inc, nil
}

// decodeIncludeBodyChild: comment, the 16 body components, Node, Text.
func decodeIncludeBodyChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, includeBodyDecoders, true, func(v jsonx.Value) (Child, error) {
		return decodeNode(v, decodeBodyChild)
	})
}

// decodeIncludeAttrs decodes {path, type}. Unknown keys are ignored,
// duplicate keys are errors. head allows the css kind.
func decodeIncludeAttrs(v *jsonx.Value, head bool) (string, IncludeKind, error) {
	if v.Kind != jsonx.Object {
		return "", 0, errJSON("mj-include: attributes must be an object")
	}
	var path Opt[string]
	kind := IncludeMjml
	var seenPath, seenType bool
	for _, m := range v.Obj {
		switch m.Key {
		case "path":
			if seenPath {
				return "", 0, errJSON("mj-include: duplicate path")
			}
			seenPath = true
			if m.Value.Kind != jsonx.String {
				return "", 0, errJSON("mj-include: path must be a string")
			}
			path = Some(m.Value.Str)
		case "type":
			if seenType {
				return "", 0, errJSON("mj-include: duplicate type")
			}
			seenType = true
			k, err := decodeIncludeKind(m.Value, head)
			if err != nil {
				return "", 0, err
			}
			kind = k
		}
	}
	if !path.OK {
		return "", 0, errJSON("mj-include: missing path")
	}
	return path.V, kind, nil
}

// decodeIncludeKind decodes the externally tagged kind enum.
func decodeIncludeKind(v jsonx.Value, head bool) (IncludeKind, error) {
	unit := func(name string) (IncludeKind, bool) {
		switch name {
		case "mjml":
			return IncludeMjml, true
		case "html":
			return IncludeHTML, true
		}
		return 0, false
	}
	switch v.Kind {
	case jsonx.String:
		if k, ok := unit(v.Str); ok {
			return k, nil
		}
	case jsonx.Object:
		if len(v.Obj) == 1 {
			m := v.Obj[0]
			if k, ok := unit(m.Key); ok && m.Value.Kind == jsonx.Null {
				return k, nil
			}
			if head && m.Key == "css" && m.Value.Kind == jsonx.Object {
				inline, ok := decodeCSSInline(m.Value)
				if ok {
					if inline {
						return IncludeCSSInline, nil
					}
					return IncludeCSS, nil
				}
			}
		}
	}
	return 0, errJSON("mj-include: invalid type")
}

func decodeCSSInline(v jsonx.Value) (bool, bool) {
	var inline Opt[bool]
	for _, m := range v.Obj {
		if m.Key == "inline" {
			if inline.OK || m.Value.Kind != jsonx.Bool {
				return false, false
			}
			inline = Some(m.Value.Bool)
		}
	}
	return inline.V, inline.OK
}

func (e *MjIncludeBody) isRaw() bool { return false }

// mjIncludeBodyRenderer renders the include's children inline
// (mj_include/body/render.rs). It recomputes index and siblings from its
// own children.
type mjIncludeBodyRenderer struct {
	base
	e *MjIncludeBody
}

func (e *MjIncludeBody) newRenderer(ctx *renderContext) renderer {
	r := &mjIncludeBodyRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjIncludeBodyRenderer) render(c *renderCursor) {
	rawSiblings := 0
	for _, ch := range r.e.Children {
		if ch.isRaw() {
			rawSiblings++
		}
	}
	for i, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		cr.setIndex(i)
		cr.setSiblings(len(r.e.Children))
		cr.setRawSiblings(rawSiblings)
		cr.setContainerWidth(r.containerWidth)
		cr.render(c)
	}
}
