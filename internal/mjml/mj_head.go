package mjml

import (
	"sort"

	"github.com/starrhorne/mgml/internal/htmltok"
	"github.com/starrhorne/mgml/internal/jsonx"
)

// ---- parse ----

func parseMjHead(c *cursor, tag token) (*MjHead, error) {
	h := &MjHead{}
	err := parseWithChildren(c,
		func() error { return parseAttrsEmpty(c) },
		func() (err error) { h.Children, err = parseHeadChildren(c, headParsers); return })
	if err != nil {
		return nil, err
	}
	return h, nil
}

// parseHeadChildren is ParseChildren<Vec<MjHeadChild>>: comments and the
// head elements of table; the prefix is ignored; unknown elements are an
// unexpected-element error at the local name.
func parseHeadChildren(c *cursor, table map[string]parseFn) ([]Child, error) {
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
			f, ok := table[t.local]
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

// ---- JSON, print ----

func (h *MjHead) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjHead, nil, h.Children)
}

func (h *MjHead) print(p *printer) { printComponent(p, TagMjHead, nil, h.Children) }

func decodeMjHead(v jsonx.Value) (*MjHead, error) {
	f, err := componentFields(v, TagMjHead)
	if err != nil {
		return nil, err
	}
	if err := decodeNoAttrs(f.attrs); err != nil {
		return nil, err
	}
	h := &MjHead{}
	if h.Children, err = decodeChildArray(f.children, decodeHeadChild); err != nil {
		return nil, err
	}
	return h, nil
}

// ---- accessors (last one, looking through mjml-kind includes) ----

func headLast[T any](h *MjHead) T {
	var last T
	for _, ch := range h.Children {
		if v, ok := ch.(T); ok {
			last = v
		}
		if inc, ok := ch.(*MjIncludeHead); ok && inc.Kind == IncludeMjml {
			for _, ic := range inc.Children {
				if v, ok := ic.(T); ok {
					last = v
				}
			}
		}
	}
	return last
}

func (h *MjHead) breakpoint() *MjBreakpoint { return headLast[*MjBreakpoint](h) }
func (h *MjHead) preview() *MjPreview       { return headLast[*MjPreview](h) }
func (h *MjHead) title() *MjTitle           { return headLast[*MjTitle](h) }

// content is the concatenation of the text children.
func (p *MjPreview) content() string {
	s := ""
	for _, c := range p.Children {
		if t, ok := c.(*Text); ok {
			s += t.Content
		}
	}
	return s
}

// ---- render ----

const styleBase = `
<style type="text/css">
#outlook a { padding: 0; }
body { margin: 0; padding: 0; -webkit-text-size-adjust: 100%; -ms-text-size-adjust: 100%; }
table, td { border-collapse: collapse; mso-table-lspace: 0pt; mso-table-rspace: 0pt; }
img { border: 0; height: auto; line-height: 100%; outline: none; text-decoration: none; -ms-interpolation-mode: bicubic; }
p { display: block; margin: 13px 0; }
</style>
<!--[if mso]>
<noscript>
<xml>
<o:OfficeDocumentSettings>
  <o:AllowPNG/>
  <o:PixelsPerInch>96</o:PixelsPerInch>
</o:OfficeDocumentSettings>
</xml>
</noscript>
<![endif]-->
<!--[if lte mso 11]>
<style type="text/css">
.mj-outlook-group-fix { width:100% !important; }
</style>
<![endif]-->
`

// renderHead writes the document head (mj_head/render.rs). h may be nil.
func renderHead(h *MjHead, ctx *renderContext, c *renderCursor) {
	if h == nil {
		h = &MjHead{}
	}
	b := c.buf
	b.pushStr("<head>")
	b.pushStr("<title>")
	if t := h.title(); t != nil {
		b.pushStr(t.Content)
	}
	b.pushStr("</title>")
	b.startMsoNegationConditional()
	b.pushStr(`<meta http-equiv="X-UA-Compatible" content="IE=edge">`)
	b.endNegationConditional()
	b.pushStr(`<meta http-equiv="Content-Type" content="text/html; charset=UTF-8">`)
	b.pushStr(`<meta name="viewport" content="width=device-width, initial-scale=1">`)
	b.pushStr(styleBase)
	renderFontFamilies(ctx, c)
	renderMediaQueries(ctx, c)
	renderHeadStyles(h, c)
	renderHeadRaw(h, ctx, c)
	b.pushStr("</head>")
}

func renderFontFamilies(ctx *renderContext, c *renderCursor) {
	if c.header.usedFonts.Len() == 0 {
		return
	}
	var links, imports []byte
	add := func(href string) {
		var sb buffer
		sb.pushStr("<link href=")
		writeAttrValue(&sb.sb, href)
		sb.pushStr(` rel="stylesheet" type="text/css">`)
		links = append(links, sb.String()...)
		imports = append(imports, "@import url("+href+");"...)
	}
	for _, name := range c.header.usedFonts.Items() {
		if href, ok := ctx.header.fonts.Get(name); ok {
			add(href)
		} else if href, ok := ctx.opts.Fonts[name]; ok {
			add(href)
		}
	}
	if len(links) == 0 && len(imports) == 0 {
		return
	}
	b := c.buf
	b.startMsoNegationConditional()
	b.pushStr(string(links))
	if len(imports) > 0 {
		b.pushStr(`<style type="text/css">`)
		b.pushStr(string(imports))
		b.pushStr("</style>")
	}
	b.endNegationConditional()
}

func renderMediaQueries(ctx *renderContext, c *renderCursor) {
	mq := &c.header.mediaQueries
	if mq.Len() == 0 {
		return
	}
	idx := make([]int, mq.Len())
	for i := range idx {
		idx[i] = i
	}
	keys := mq.Keys()
	sort.SliceStable(idx, func(a, b int) bool { return keys[idx[a]] < keys[idx[b]] })
	bp := ctx.header.breakpoint.String()
	b := c.buf
	b.pushStr(`<style type="text/css">`)
	b.pushStr("@media only screen and (min-width:")
	b.pushStr(bp)
	b.pushStr(") { ")
	for _, i := range idx {
		k, s := mq.At(i)
		size := s.String()
		b.pushStr("." + k + " { width:" + size + " !important; max-width:" + size + "; } ")
	}
	b.pushStr(" }")
	b.pushStr("</style>")
	b.pushStr(`<style media="screen and (min-width:`)
	b.pushStr(bp)
	b.pushStr(`)">`)
	for _, i := range idx {
		k, s := mq.At(i)
		size := s.String()
		b.pushStr(".moz-text-html ." + k + " { width:" + size + " !important; max-width:" + size + "; } ")
	}
	b.pushStr("</style>")
}

func renderHeadStyles(h *MjHead, c *renderCursor) {
	b := c.buf
	if c.header.styles.Len() > 0 {
		b.pushStr(`<style type="text/css">`)
		for _, s := range c.header.styles.Items() {
			b.pushStr(s)
		}
		b.pushStr("</style>")
	}
	emit := func(s string) {
		b.pushStr(`<style type="text/css">`)
		b.pushStr(trimRust(s))
		b.pushStr("</style>")
	}
	style := func(s *MjStyle) {
		if s.isInline() {
			c.header.inlineStyles = append(c.header.inlineStyles, trimRust(s.Content))
			return
		}
		emit(s.Content)
	}
	for _, ch := range h.Children {
		switch e := ch.(type) {
		case *MjIncludeHead:
			for _, ic := range e.Children {
				if s, ok := ic.(*MjStyle); ok {
					style(s)
				}
			}
			if e.Kind == IncludeCSS {
				for _, ic := range e.Children {
					if t, ok := ic.(*Text); ok {
						emit(t.Content)
					}
				}
			}
		case *MjStyle:
			style(e)
		}
	}
}

func renderHeadRaw(h *MjHead, ctx *renderContext, c *renderCursor) {
	index := 0
	siblings := len(h.Children)
	one := func(raw *MjRaw) {
		r := raw.newRenderer(ctx)
		r.setIndex(index)
		r.setSiblings(siblings)
		r.render(c)
		index++
	}
	for _, ch := range h.Children {
		switch e := ch.(type) {
		case *MjRaw:
			one(e)
		case *MjIncludeHead:
			for _, ic := range e.Children {
				if raw, ok := ic.(*MjRaw); ok {
					one(raw)
				}
			}
		}
	}
}
