package mjml

import "strings"

// buffer is RenderBuffer. There is no indentation or newline logic.
//
// With a limit > 0, the buffer stops writing once it holds more than limit
// bytes and reports over (S2). The render goes on, but writes nothing more.
type buffer struct {
	sb    strings.Builder
	limit int
	over  bool
}

func (b *buffer) String() string { return b.sb.String() }

// ws and wb are the only writes to sb.
func (b *buffer) ws(s string) {
	if b.over {
		return
	}
	b.sb.WriteString(s)
	b.check()
}

func (b *buffer) wb(c byte) {
	if b.over {
		return
	}
	b.sb.WriteByte(c)
	b.check()
}

func (b *buffer) check() {
	if b.limit > 0 && b.sb.Len() > b.limit {
		b.over = true
	}
}

func (b *buffer) pushStr(s string) { b.ws(s) }
func (b *buffer) openTag(name string) {
	b.wb('<')
	b.ws(name)
}
func (b *buffer) closeTag()  { b.wb('>') }
func (b *buffer) closedTag() { b.ws(" />") }
func (b *buffer) endTag(name string) {
	b.ws("</")
	b.ws(name)
	b.wb('>')
}

// pushAttr writes ` name="value"` with `"` -> `&quot;` only (B3).
func (b *buffer) pushAttr(name, value string) {
	b.wb(' ')
	b.ws(name)
	b.wb('=')
	b.pushAttrValue(value)
}

// pushAttrValue writes value quoted, with `"` -> `&quot;`.
func (b *buffer) pushAttrValue(value string) {
	b.wb('"')
	b.ws(strings.ReplaceAll(value, `"`, "&quot;"))
	b.wb('"')
}

// pushOptAttr writes ` name="v"`, or ` name` for None.
func (b *buffer) pushOptAttr(name string, v Opt[string]) {
	if v.OK {
		b.pushAttr(name, v.V)
		return
	}
	b.wb(' ')
	b.ws(name)
}

func (b *buffer) startConditional()            { b.ws("<!--[if mso | IE]>") }
func (b *buffer) startMsoConditional()         { b.ws("<!--[if mso]>") }
func (b *buffer) endConditional()              { b.ws("<![endif]-->") }
func (b *buffer) startNegationConditional()    { b.ws("<!--[if !mso | IE]><!-->") }
func (b *buffer) startMsoNegationConditional() { b.ws("<!--[if !mso]><!-->") }
func (b *buffer) endNegationConditional()      { b.ws("<!--<![endif]-->") }
