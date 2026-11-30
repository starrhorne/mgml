package mjml

// Render renders the document to HTML (mjml/render.rs). The error is not nil
// only when the document has inline mj-style content and inlining it fails
// (see inlineCSS), or when the HTML is larger than opts.MaxOutputBytes
// (ErrOutputLimit).
func (m *Mjml) Render(opts RenderOptions) (string, error) {
	lang := m.Attributes.Lang.Or("und")
	dir := m.Attributes.Dir.Or("auto")
	ctx := &renderContext{opts: opts, header: newHeader(m.Head, lang, dir)}
	// The HTML is usually 5 to 10 times the size of the MJML.
	c := &renderCursor{buf: newBuffer(8*opts.SourceBytes, opts), header: &variableHeader{}}
	if m.Body != nil {
		m.Body.newRenderer(ctx).render(c)
	} else {
		c.buf.pushStr("<body></body>")
	}
	if c.buf.over {
		return "", ErrOutputLimit
	}
	body := c.buf.String()
	c.buf = newBuffer(len(body)+8<<10, opts)
	b := c.buf
	b.pushStr("<!doctype html>")
	b.openTag("html")
	b.pushAttr("lang", lang)
	b.pushAttr("dir", dir)
	b.pushAttr("xmlns", "http://www.w3.org/1999/xhtml")
	b.pushAttr("xmlns:v", "urn:schemas-microsoft-com:vml")
	b.pushAttr("xmlns:o", "urn:schemas-microsoft-com:office:office")
	b.closeTag()
	renderHead(m.Head, ctx, c)
	b.pushStr(body)
	b.endTag("html")
	if b.over {
		return "", ErrOutputLimit
	}
	if len(c.header.inlineStyles) == 0 {
		return b.String(), nil
	}
	html, err := inlineCSS(b.String(), c.header.inlineStyles)
	if err == nil && opts.MaxOutputBytes > 0 && len(html) > opts.MaxOutputBytes {
		return "", ErrOutputLimit
	}
	return html, err
}

// Title returns the last mj-title, looking through mjml-kind includes.
func (m *Mjml) Title() (string, bool) {
	if m.Head == nil {
		return "", false
	}
	if t := m.Head.title(); t != nil {
		return t.Content, true
	}
	return "", false
}

// Preview returns the text of the last mj-preview.
func (m *Mjml) Preview() (string, bool) {
	if m.Head == nil {
		return "", false
	}
	if p := m.Head.preview(); p != nil {
		return p.content(), true
	}
	return "", false
}
