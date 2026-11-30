package mjml

import (
	"github.com/starrhorne/mgml/internal/htmltok"
	"github.com/starrhorne/mgml/internal/jsonx"
)

var includeHeadKinds = map[string]IncludeKind{"html": IncludeHTML, "mjml": IncludeMjml, "css": IncludeCSS}

// parseIncludeHeadChildren is ParseChildren<Vec<MjIncludeHeadChild>>.
func parseIncludeHeadChildren(c *cursor) ([]Child, error) {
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
			f, ok := includeHeadParsers[t.local]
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
		default:
			return nil, c.unexpected(t)
		}
	}
}

// parseIncludeHead parses an mj-include in head context.
func parseIncludeHead(c *cursor, tag token) (Child, error) {
	inc := &MjIncludeHead{}
	err := parseAttrsAndChildren(c,
		func() (err error) {
			inc.Path, inc.Kind, err = parseIncludeAttrs(c, tag, includeHeadKinds)
			return
		},
		func() (err error) { inc.Children, err = parseIncludeHeadChildren(c); return })
	if err != nil {
		return nil, err
	}
	if len(inc.Children) > 0 {
		return inc, nil
	}
	content, lerr := c.st.loader.Resolve(inc.Path)
	if lerr != nil {
		e := c.errAt(ErrIncludeLoad, tag.localSpan)
		e.Err = lerr
		e.IncludePath = inc.Path
		return nil, e
	}
	switch inc.Kind {
	case IncludeCSS:
		inc.Children = []Child{&MjStyle{Content: content}}
		return inc, nil
	case IncludeCSSInline:
		e := c.errAt(ErrUnsupportedInclude, tag.localSpan)
		e.IncludeType = "css-inline"
		return nil, e
	case IncludeHTML:
		e := c.errAt(ErrUnsupportedInclude, tag.localSpan)
		e.IncludeType = "html"
		return nil, e
	}
	sub, err := c.newChild(inc.Path, fragmentOpen+content+fragmentClose, len(fragmentOpen), len(fragmentClose))
	if err != nil {
		return nil, err
	}
	if _, err := sub.assertElementStart(); err != nil {
		return nil, err
	}
	if _, err := sub.assertElementEnd(); err != nil {
		return nil, err
	}
	if inc.Children, err = parseIncludeHeadChildren(sub); err != nil {
		return nil, err
	}
	if err := sub.finishInclude(); err != nil {
		return nil, err
	}
	return inc, nil
}

func (e *MjIncludeHead) appendJSON(dst []byte) []byte {
	dst = append(dst, `{"type":"mj-include","attributes":{"path":`...)
	dst = jsonx.AppendString(dst, e.Path)
	switch e.Kind {
	case IncludeHTML:
		dst = append(dst, `,"type":"html"`...)
	case IncludeCSS:
		dst = append(dst, `,"type":{"css":{"inline":false}}`...)
	case IncludeCSSInline:
		dst = append(dst, `,"type":{"css":{"inline":true}}`...)
	}
	dst = append(dst, '}')
	if len(e.Children) > 0 {
		dst = append(dst, `,"children":`...)
		dst = appendChildrenJSON(dst, e.Children)
	}
	return append(dst, '}')
}

func (e *MjIncludeHead) print(p *printer) {
	p.indent()
	p.openTag(TagMjInclude)
	p.attr("path", Some(e.Path))
	switch e.Kind {
	case IncludeHTML:
		p.attr("type", Some("html"))
	case IncludeCSS:
		p.attr("type", Some("css"))
	case IncludeCSSInline:
		p.attr("type", Some("css"))
		p.attr("css-inline", Some("inline"))
	}
	p.closedTag()
	p.newline()
}

// decodeIncludeHead decodes a head mj-include; attributes are required.
func decodeIncludeHead(v jsonx.Value) (*MjIncludeHead, error) {
	f, err := componentFields(v, TagMjInclude)
	if err != nil {
		return nil, err
	}
	if f.attrs == nil {
		return nil, errJSON("mj-include: missing attributes")
	}
	inc := &MjIncludeHead{}
	if inc.Path, inc.Kind, err = decodeIncludeAttrs(f.attrs, true); err != nil {
		return nil, err
	}
	if inc.Children, err = decodeChildArray(f.children, decodeIncludeHeadChild); err != nil {
		return nil, err
	}
	return inc, nil
}
