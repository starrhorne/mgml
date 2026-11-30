package mjml

import "strings"

// printer is the MJML printer (prelude/print.rs).
type printer struct {
	sb     strings.Builder
	pretty bool
	level  int
}

// indent writes 2 spaces per level (pretty only).
func (p *printer) indent() {
	if p.pretty {
		for i := 0; i < p.level; i++ {
			p.sb.WriteString("  ")
		}
	}
}

// newline writes "\n" (pretty only).
func (p *printer) newline() {
	if p.pretty {
		p.sb.WriteByte('\n')
	}
}

func (p *printer) pushStr(s string)    { p.sb.WriteString(s) }
func (p *printer) openTag(name string) { p.sb.WriteByte('<'); p.sb.WriteString(name) }
func (p *printer) closeTag()           { p.sb.WriteByte('>') }
func (p *printer) closedTag()          { p.sb.WriteString(" />") }
func (p *printer) endTag(name string) {
	p.sb.WriteString("</")
	p.sb.WriteString(name)
	p.sb.WriteByte('>')
}
func (p *printer) attrs(m *AttrMap) {
	for _, a := range m.Items() {
		p.attr(a.Name, a.Value)
	}
}
func (p *printer) children(cs []Child) {
	for _, c := range cs {
		c.print(p)
	}
}

// attr writes ` name="v"` with `"` -> `&quot;`; None -> ` name`.
func (p *printer) attr(name string, v Opt[string]) {
	p.sb.WriteByte(' ')
	p.sb.WriteString(name)
	if v.OK {
		p.sb.WriteString(`="`)
		p.sb.WriteString(strings.ReplaceAll(v.V, `"`, "&quot;"))
		p.sb.WriteByte('"')
	}
}

// printComponent is the generic element printer:
// indent <tag attrs; with children: ">" NL, children one level deeper,
// indent </tag>; else " />"; NL.
func printComponent(p *printer, tag string, attrs *AttrMap, children []Child) {
	p.indent()
	p.openTag(tag)
	if attrs != nil {
		p.attrs(attrs)
	}
	if len(children) > 0 {
		p.closeTag()
		p.newline()
		p.level++
		p.children(children)
		p.level--
		p.indent()
		p.endTag(tag)
	} else {
		p.closedTag()
	}
	p.newline()
}
