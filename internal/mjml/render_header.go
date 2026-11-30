package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/units"
)

// header is immutable; built once per render from mj-head and the <mjml>
// attributes.
type header struct {
	all        omap[string]        // mj-all
	class      omap[*omap[string]] // mj-class name -> attributes
	element    omap[*omap[string]] // tag -> attributes
	breakpoint units.Pixel         // last mj-breakpoint that parses as px, else 480px
	fonts      omap[string]        // mj-font name -> href, last wins
	preview    Opt[string]
	title      Opt[string]
	lang, dir  string // defaults "und", "auto"
}

// headAttributes yields, for each head child in order, its mj-attributes and
// then (mjml-kind include) the include's mj-attributes.
func headAttributes(head *MjHead, f func(*MjAttributes)) {
	for _, ch := range head.Children {
		switch e := ch.(type) {
		case *MjAttributes:
			f(e)
		case *MjIncludeHead:
			if e.Kind == IncludeMjml {
				for _, ic := range e.Children {
					if a, ok := ic.(*MjAttributes); ok {
						f(a)
					}
				}
			}
		}
	}
}

func setNested(m *omap[*omap[string]], name, key, value string) {
	inner, ok := m.Get(name)
	if !ok {
		inner = &omap[string]{}
		m.Set(name, inner)
	}
	inner.Set(key, value)
}

func newHeader(head *MjHead, lang, dir string) *header {
	h := &header{breakpoint: 480, lang: lang, dir: dir}
	if head == nil {
		return h
	}
	headAttributes(head, func(a *MjAttributes) {
		for _, c := range a.Children {
			switch e := c.(type) {
			case *MjAll:
				for _, it := range e.Attributes.Items() {
					if it.Value.OK {
						h.all.Set(it.Name, it.Value.V)
					}
				}
			case *MjClass:
				for _, it := range e.Attributes.Items() {
					if it.Value.OK {
						setNested(&h.class, e.Name, it.Name, it.Value.V)
					}
				}
			case *MjElement:
				for _, it := range e.Attributes.Items() {
					if it.Value.OK {
						setNested(&h.element, e.Name, it.Name, it.Value.V)
					}
				}
			}
		}
	})
	if bp := head.breakpoint(); bp != nil {
		if p, ok := units.ParsePixel(bp.Width); ok {
			h.breakpoint = p
		}
	}
	for _, ch := range head.Children {
		switch e := ch.(type) {
		case *MjFont:
			h.fonts.Set(e.Name, e.Href)
		case *MjIncludeHead:
			for _, ic := range e.Children {
				if f, ok := ic.(*MjFont); ok {
					h.fonts.Set(f.Name, f.Href)
				}
			}
		}
	}
	if p := head.preview(); p != nil {
		h.preview = Some(p.content())
	}
	if t := head.title(); t != nil {
		h.title = Some(t.Content)
	}
	return h
}

func (h *header) attributeAll(key string) Opt[string] {
	if v, ok := h.all.Get(key); ok {
		return Some(v)
	}
	return Opt[string]{}
}

func (h *header) attributeClass(name, key string) Opt[string] {
	if m, ok := h.class.Get(name); ok {
		if v, ok := m.Get(key); ok {
			return Some(v)
		}
	}
	return Opt[string]{}
}

func (h *header) attributeElement(tag, key string) Opt[string] {
	if m, ok := h.element.Get(tag); ok {
		if v, ok := m.Get(key); ok {
			return Some(v)
		}
	}
	return Opt[string]{}
}

// variableHeader is filled while the body renders.
type variableHeader struct {
	usedFonts    oset             // first-use order
	mediaQueries omap[units.Size] // class -> size
	styles       oset             // exact-string dedup
	inlineStyles []string         // trimmed inline mj-style content, document order
}

// addFontFamilies parses a font-family value (B3) and records each name.
func (v *variableHeader) addFontFamilies(value string) {
	if strings.Contains(value, "&quot;") {
		value = strings.ReplaceAll(value, "&quot;", `"`)
	}
	for _, name := range parseFontFamilies(value) {
		v.usedFonts.Add(name)
	}
}

func (v *variableHeader) maybeAddFontFamilies(value Opt[string]) {
	if value.OK {
		v.addFontFamilies(value.V)
	}
}

func (v *variableHeader) addMediaQuery(class string, size units.Size) {
	v.mediaQueries.Set(class, size)
}

func (v *variableHeader) addStyle(css string) { v.styles.Add(css) }

func (v *variableHeader) maybeAddStyle(css Opt[string]) {
	if css.OK {
		v.addStyle(css.V)
	}
}

// parseFontFamilies splits on commas outside quotes, trims, strips one layer
// of matching quotes and drops empty tokens.
func parseFontFamilies(value string) []string {
	var out []string
	var inQuote rune
	start := 0
	emit := func(tok string) {
		tok = unwrapQuotes(trimRust(tok))
		if tok != "" {
			out = append(out, tok)
		}
	}
	for i, c := range value {
		switch {
		case inQuote == 0 && c == ',':
			emit(value[start:i])
			start = i + 1
		case inQuote == 0 && (c == '\'' || c == '"'):
			inQuote = c
		case inQuote != 0 && c == inQuote:
			inQuote = 0
		}
	}
	emit(value[start:])
	return out
}

func unwrapQuotes(tok string) string {
	for _, q := range []string{"'", `"`} {
		if strings.HasPrefix(tok, q) {
			rest := tok[1:]
			if strings.HasSuffix(rest, q) {
				return rest[:len(rest)-1]
			}
		}
	}
	return tok
}
