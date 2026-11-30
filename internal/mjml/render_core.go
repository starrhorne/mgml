package mjml

import (
	"errors"
	"fmt"

	"github.com/starrhorne/mgml/internal/units"
)

// RenderOptions are the resolved render options.
type RenderOptions struct {
	DisableComments  bool
	SocialIconOrigin string            // never empty
	Fonts            map[string]string // never nil; lookup only
	MaxOutputBytes   int               // > 0; larger output is ErrOutputLimit
	SourceBytes      int               // size of the source, to pre-size the buffer (S6)
}

// maxPresize caps the initial size of the render buffer.
const maxPresize = 4 << 20

// newBuffer returns a buffer with room for about n bytes, capped by the
// output limit and maxPresize.
func newBuffer(n int, opts RenderOptions) *buffer {
	b := &buffer{limit: opts.MaxOutputBytes}
	n = min(n, maxPresize)
	if opts.MaxOutputBytes > 0 {
		n = min(n, opts.MaxOutputBytes+1)
	}
	if n > 0 {
		b.sb.Grow(n)
	}
	return b
}

// ErrOutputLimit is returned by Render when the HTML is larger than
// RenderOptions.MaxOutputBytes (S2).
var ErrOutputLimit = errors.New("output larger than the limit")

type renderContext struct {
	opts   RenderOptions
	header *header // immutable, built from mj-head
	nextID uint16  // generator
}

// newID returns "00000000", "00000001", ...; taken in newRenderer.
func (c *renderContext) newID() string {
	id := c.nextID
	c.nextID++
	return fmt.Sprintf("%08d", id)
}

type renderCursor struct {
	buf    *buffer
	header *variableHeader // filled while the body renders
}

type renderer interface {
	context() *renderContext

	// attribute sources, in lookup order (see attr)
	rawAttribute(key string) Opt[string]      // own attribute with a value
	rawExtraAttribute(key string) Opt[string] // pushed by the parent
	tag() string                              // "" = no per-tag lookup (mj-body, mj-include)
	defaultAttribute(key string) Opt[string]

	// context pushed by the parent before render
	setContainerWidth(w Opt[units.Pixel])
	setIndex(i int)
	setSiblings(n int)
	setRawSiblings(n int)
	addExtraAttribute(key, value string)

	// hooks called by a parent on its child
	setStyle(name string, t *Tag) // "td-outlook": column and group add vertical-align and width
	getWidth() Opt[units.Size]    // default attrSize(r, "width"); column and group override

	render(c *renderCursor)
}

// base gives every default. Each component renderer embeds it and calls init.
type base struct {
	self           renderer // the embedding renderer, for virtual calls
	ctx            *renderContext
	containerWidth Opt[units.Pixel]
	siblings       int // starts at 1
	rawSiblings    int
	index          int
}

func (b *base) init(self renderer, ctx *renderContext) {
	b.self = self
	b.ctx = ctx
	b.siblings = 1
}

func (b *base) context() *renderContext              { return b.ctx }
func (b *base) rawAttribute(string) Opt[string]      { return Opt[string]{} }
func (b *base) rawExtraAttribute(string) Opt[string] { return Opt[string]{} }
func (b *base) tag() string                          { return "" }
func (b *base) defaultAttribute(string) Opt[string]  { return Opt[string]{} }
func (b *base) setContainerWidth(w Opt[units.Pixel]) { b.containerWidth = w }
func (b *base) setIndex(i int)                       { b.index = i }
func (b *base) setSiblings(n int)                    { b.siblings = n }
func (b *base) setRawSiblings(n int)                 { b.rawSiblings = n }
func (b *base) addExtraAttribute(string, string)     {}
func (b *base) setStyle(string, *Tag)                {}
func (b *base) getWidth() Opt[units.Size]            { return attrSize(b.self, "width") }

// Shorthands through b.self.
func (b *base) attr(key string) Opt[string]           { return attr(b.self, key) }
func (b *base) attrPixel(key string) Opt[units.Pixel] { return attrPixel(b.self, key) }
func (b *base) attrSize(key string) Opt[units.Size]   { return attrSize(b.self, key) }
func (b *base) attrExists(key string) bool            { return attrExists(b.self, key) }
func (b *base) attrEquals(key, value string) bool     { return attrEquals(b.self, key, value) }

// extras is embedded by the renderers that keep parent extras.
type extras struct{ m map[string]string }

func (e *extras) addExtraAttribute(key, value string) {
	if e.m == nil {
		e.m = map[string]string{}
	}
	e.m[key] = value
}

func (e *extras) rawExtraAttribute(key string) Opt[string] {
	if v, ok := e.m[key]; ok {
		return Some(v)
	}
	return Opt[string]{}
}

// renderChildren renders children with no context pushed (the content of
// mj-text, mj-button and the other ending-tag components).
func renderChildren(ctx *renderContext, c *renderCursor, children []Child) {
	for _, ch := range children {
		ch.newRenderer(ctx).render(c)
	}
}

// renderChildrenIndexed renders children with only the index set (Node,
// mj-table).
func renderChildrenIndexed(ctx *renderContext, c *renderCursor, children []Child) {
	for i, ch := range children {
		r := ch.newRenderer(ctx)
		r.setIndex(i)
		r.render(c)
	}
}

// countRaw counts the raw children.
func countRaw(children []Child) int {
	n := 0
	for _, ch := range children {
		if ch.isRaw() {
			n++
		}
	}
	return n
}
