package mjml

import "strings"

// buffer is RenderBuffer. There is no indentation or newline logic.
type buffer struct{ sb strings.Builder }

func (b *buffer) String() string   { return b.sb.String() }
func (b *buffer) pushStr(s string) { b.sb.WriteString(s) }
func (b *buffer) pushByte(c byte)  { b.sb.WriteByte(c) }
func (b *buffer) openTag(name string) {
	b.sb.WriteByte('<')
	b.sb.WriteString(name)
}
func (b *buffer) closeTag()  { b.sb.WriteByte('>') }
func (b *buffer) closedTag() { b.sb.WriteString(" />") }
func (b *buffer) endTag(name string) {
	b.sb.WriteString("</")
	b.sb.WriteString(name)
	b.sb.WriteByte('>')
}

// pushAttr writes ` name="value"` with `"` -> `&quot;` only (B3).
func (b *buffer) pushAttr(name, value string) {
	b.sb.WriteByte(' ')
	b.sb.WriteString(name)
	b.sb.WriteByte('=')
	writeAttrValue(&b.sb, value)
}

// pushOptAttr writes ` name="v"`, or ` name` for None.
func (b *buffer) pushOptAttr(name string, v Opt[string]) {
	if v.OK {
		b.pushAttr(name, v.V)
		return
	}
	b.sb.WriteByte(' ')
	b.sb.WriteString(name)
}

func (b *buffer) startConditional()            { b.sb.WriteString("<!--[if mso | IE]>") }
func (b *buffer) startMsoConditional()         { b.sb.WriteString("<!--[if mso]>") }
func (b *buffer) endConditional()              { b.sb.WriteString("<![endif]-->") }
func (b *buffer) startNegationConditional()    { b.sb.WriteString("<!--[if !mso | IE]><!-->") }
func (b *buffer) startMsoNegationConditional() { b.sb.WriteString("<!--[if !mso]><!-->") }
func (b *buffer) endNegationConditional()      { b.sb.WriteString("<!--<![endif]-->") }

// writeAttrValue writes v quoted, with `"` -> `&quot;`.
func writeAttrValue(sb *strings.Builder, v string) {
	sb.WriteByte('"')
	sb.WriteString(strings.ReplaceAll(v, `"`, "&quot;"))
	sb.WriteByte('"')
}
