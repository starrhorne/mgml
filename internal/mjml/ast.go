// Package mjml is the core of the mgml port of mrml: the AST, the parser,
// include handling, the renderer, the JSON codec and the MJML printer.
package mjml

// Tag names.
const (
	TagMjml               = "mjml"
	TagMjHead             = "mj-head"
	TagMjBody             = "mj-body"
	TagMjAttributes       = "mj-attributes"
	TagMjAll              = "mj-all"
	TagMjClass            = "mj-class"
	TagMjElement          = "mj-element" // JSON type of any other tag inside mj-attributes
	TagMjBreakpoint       = "mj-breakpoint"
	TagMjFont             = "mj-font"
	TagMjStyle            = "mj-style"
	TagMjTitle            = "mj-title"
	TagMjPreview          = "mj-preview"
	TagMjRaw              = "mj-raw"
	TagMjInclude          = "mj-include"
	TagMjSection          = "mj-section"
	TagMjWrapper          = "mj-wrapper"
	TagMjColumn           = "mj-column"
	TagMjGroup            = "mj-group"
	TagMjHero             = "mj-hero"
	TagMjButton           = "mj-button"
	TagMjTable            = "mj-table"
	TagMjText             = "mj-text"
	TagMjImage            = "mj-image"
	TagMjDivider          = "mj-divider"
	TagMjSpacer           = "mj-spacer"
	TagMjAccordion        = "mj-accordion"
	TagMjAccordionElement = "mj-accordion-element"
	TagMjAccordionTitle   = "mj-accordion-title"
	TagMjAccordionText    = "mj-accordion-text"
	TagMjCarousel         = "mj-carousel"
	TagMjCarouselImage    = "mj-carousel-image"
	TagMjNavbar           = "mj-navbar"
	TagMjNavbarLink       = "mj-navbar-link"
	TagMjSocial           = "mj-social"
	TagMjSocialElement    = "mj-social-element"
	TagComment            = "comment" // JSON type of a comment
)

// Attr is one attribute. Value.OK is false for a valueless attribute
// (`<input disabled>`), which is JSON null and prints as a bare name.
type Attr struct {
	Name  string // qualified name: "prefix:local" or "local"
	Value Opt[string]
}

// AttrMap is mrml's AttributeMap (IndexMap<String, Option<String>>):
// insertion-ordered, unique names. The zero value is an empty map.
type AttrMap struct{ items []Attr }

// Len returns the number of attributes.
func (m *AttrMap) Len() int { return len(m.items) }

// Items returns the attributes in insertion order (read-only).
func (m *AttrMap) Items() []Attr { return m.items }

func (m *AttrMap) index(name string) int {
	for i := range m.items {
		if m.items[i].Name == name {
			return i
		}
	}
	return -1
}

// Get returns Some only if name is present with a value (raw_attribute).
func (m *AttrMap) Get(name string) Opt[string] {
	if i := m.index(name); i >= 0 {
		return m.items[i].Value
	}
	return Opt[string]{}
}

// Add is the parser insert: the first value wins. It returns false for a
// duplicate, leaving the map unchanged.
func (m *AttrMap) Add(name string, v Opt[string]) bool {
	if m.index(name) >= 0 {
		return false
	}
	m.items = append(m.items, Attr{Name: name, Value: v})
	return true
}

// Set replaces the value in place, else appends (JSON decoding).
func (m *AttrMap) Set(name string, v Opt[string]) {
	if i := m.index(name); i >= 0 {
		m.items[i].Value = v
		return
	}
	m.items = append(m.items, Attr{Name: name, Value: v})
}

// Remove is shift_remove: it deletes name keeping the order of the others.
func (m *AttrMap) Remove(name string) (Opt[string], bool) {
	i := m.index(name)
	if i < 0 {
		return Opt[string]{}, false
	}
	v := m.items[i].Value
	m.items = append(m.items[:i:i], m.items[i+1:]...)
	return v, true
}

// Child is any node that can appear in a children list.
type Child interface {
	appendJSON(dst []byte) []byte            // serde_json::to_string form of this node
	print(p *printer)                        // MJML printer (dense or pretty, see p)
	isRaw() bool                             // Renderable::is_raw: true for Comment, Text, MjRaw only
	newRenderer(ctx *renderContext) renderer // Renderable::renderer; called exactly once per render
}

// headOnly is embedded by elements that are never rendered through a
// renderer. isRaw is false, newRenderer panics.
type headOnly struct{}

func (headOnly) isRaw() bool { return false }
func (headOnly) newRenderer(*renderContext) renderer {
	panic("mjml: head element rendered as a body child")
}

// Element is Component<Tag, AttributeMap, Vec<Child>>.
type Element struct {
	Attributes AttrMap
	Children   []Child
}

// Leaf is Component<Tag, AttributeMap, ()>.
type Leaf struct{ Attributes AttrMap }

// ---- root, head ----

// Mjml is the root element.
type Mjml struct {
	Attributes MjmlAttributes
	Head       *MjHead // nil when absent
	Body       *MjBody // nil when absent
}

// MjmlAttributes: JSON order owa, lang, dir; print order dir, lang, owa.
type MjmlAttributes struct{ Owa, Lang, Dir Opt[string] }

// MjHead children: Comment, MjAttributes, MjBreakpoint, MjFont,
// MjIncludeHead, MjPreview, MjRaw, MjStyle, MjTitle.
type MjHead struct{ Children []Child }

// MjAttributes children: *MjAll, *MjClass, *MjElement.
type MjAttributes struct {
	headOnly
	Children []Child
}

// MjAll is mj-all.
type MjAll struct {
	headOnly
	Leaf
}

// MjClass attributes are always serialized: {"name": ..., others...}.
type MjClass struct {
	headOnly
	Name       string
	Attributes AttrMap // the others; "name" removed
}

// MjElement is any other tag inside mj-attributes; JSON type "mj-element".
type MjElement struct {
	headOnly
	Name       string
	Attributes AttrMap
}

// MjBreakpoint is mj-breakpoint.
type MjBreakpoint struct {
	headOnly
	Width string
}

// MjFont is mj-font.
type MjFont struct {
	headOnly
	Name, Href string
}

// MjStyle is mj-style.
type MjStyle struct {
	headOnly
	Inline  Opt[string]
	Content string
}

// MjTitle is mj-title.
type MjTitle struct {
	headOnly
	Content string
}

// MjPreview children: *Comment, *Text.
type MjPreview struct {
	headOnly
	Children []Child
	// One is OneOrMany::One: JSON-decoded from a bare child; then
	// len(Children) == 1. The parser always gives Many.
	One bool
}

// MjRaw has raw children; used in head and body. Parse gives it one *Text
// (its opaque content) or none; FromJSON may give any raw children.
type MjRaw struct{ Children []Child }

// ---- body ----

type MjBody struct{ Element }    // body children
type MjSection struct{ Element } // body children
type MjWrapper struct{ Element } // body children
type MjColumn struct{ Element }  // body children
type MjGroup struct{ Element }   // body children
type MjHero struct{ Element }    // body children
type MjButton struct{ Element }  // body children; Parse gives one *Text (opaque) or none
type MjTable struct{ Element }   // body children; Parse gives one *Text (opaque) or none
type MjText struct{ Element }    // raw children; Parse gives one *Text (opaque) or none
type MjImage struct{ Leaf }
type MjDivider struct{ Leaf }
type MjSpacer struct{ Leaf }

type MjAccordion struct{ Element } // children: *Comment, *MjAccordionElement

// MjAccordionElement has a fixed child structure.
type MjAccordionElement struct {
	Attributes AttrMap
	Title      *MjAccordionTitle // nil when absent; last one wins
	Text       *MjAccordionText
}

type MjAccordionTitle struct{ Element } // children: *Text only
type MjAccordionText struct{ Element }  // raw children; Parse gives one *Text (opaque) or none
type MjCarousel struct{ Element }       // children: *Comment, *MjCarouselImage
type MjCarouselImage struct{ Leaf }
type MjNavbar struct{ Element }        // children: *Comment, *MjNavbarLink
type MjNavbarLink struct{ Element }    // raw children; Parse gives one *Text (opaque) or none
type MjSocial struct{ Element }        // children: *Comment, *MjSocialElement
type MjSocialElement struct{ Element } // raw children; Parse gives one *Text (opaque) or none

// ---- includes ----

// IncludeKind is the type attribute of an mj-include.
type IncludeKind uint8

const (
	IncludeMjml      IncludeKind = iota // default; "type" omitted in JSON and print
	IncludeHTML                         // "html"
	IncludeCSS                          // head only: {"css":{"inline":false}}
	IncludeCSSInline                    // head only: {"css":{"inline":true}}; JSON input only
)

// MjIncludeBody children: body components except mj-include, plus
// Comment, Node, Text.
type MjIncludeBody struct {
	Path     string
	Kind     IncludeKind // IncludeMjml or IncludeHTML
	Children []Child
}

// MjIncludeHead children: Comment, MjAttributes, MjBreakpoint, MjFont,
// MjPreview, MjRaw, MjStyle, MjTitle, Text.
type MjIncludeHead struct {
	headOnly
	Path     string
	Kind     IncludeKind
	Children []Child
}

// ---- generic nodes ----

// Node is a raw HTML element; Tag keeps its prefix ("o:p").
type Node struct {
	Tag        string
	Attributes AttrMap
	Children   []Child // body children or raw children, depending on where it was created
}

type Comment struct{ Content string }            // text between <!-- and -->
type Text struct{ Content string }               // verbatim, never decoded or escaped
type ConditionalComment struct{ Content string } // the marker only, e.g. "<!--[if mso]>"

// IsVoidElement: area base br col embed hr img input link meta param source
// track wbr, ignoring ASCII case as HTML does ("BR" is void).
func IsVoidElement(local string) bool {
	const maxLen = len("source")
	if len(local) > maxLen {
		return false
	}
	var buf [maxLen]byte
	for i := 0; i < len(local); i++ {
		buf[i] = lowerASCII(local[i])
	}
	switch string(buf[:len(local)]) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}
