package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjAccordionChildren: comments and MjAccordionElement only; any other element is an
// unexpected-element error at the tag span; text is unexpected.
func parseMjAccordionChildren(c *cursor) ([]Child, error) {
	return parseRestrictedChildren(c, TagMjAccordionElement, func(t token) (Child, error) { return parseMjAccordionElement(c, t) })
}

var mjAccordionDecoders map[string]decodeFn

func init() {
	mjAccordionDecoders = map[string]decodeFn{TagComment: df(decodeComment), TagMjAccordionElement: df(decodeMjAccordionElement)}
}

func decodeMjAccordionChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, mjAccordionDecoders, false, nil)
}

// parseMjAccordion parses MjAccordion (generic component, restricted children).
func parseMjAccordion(c *cursor, tag token) (*MjAccordion, error) {
	e := &MjAccordion{}
	if err := parseElement(c, &e.Element, parseMjAccordionChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordion) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjAccordion, &e.Attributes, e.Children)
}
func (e *MjAccordion) print(p *printer) { printComponent(p, TagMjAccordion, &e.Attributes, e.Children) }

func decodeMjAccordion(v jsonx.Value) (*MjAccordion, error) {
	e := &MjAccordion{}
	if err := decodeElement(v, TagMjAccordion, &e.Element, decodeMjAccordionChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjAccordion) isRaw() bool { return false }

// accordionChildAttributes are pushed from mj-accordion to its elements and
// from each element to its title and text.
var accordionChildAttributes = []string{
	"border",
	"font-family",
	"icon-align",
	"icon-width",
	"icon-height",
	"icon-position",
	"icon-wrapped-url",
	"icon-wrapped-alt",
	"icon-unwrapped-url",
	"icon-unwrapped-alt",
}

const mjAccordionStyle = `noinput.mj-accordion-checkbox { display: block! important; }
@media yahoo, only screen and (min-width:0) {
  .mj-accordion-element { display:block; }
  .mj-accordion-checkbox[type="checkbox"], .mj-accordion-less { display: none !important; }
  .mj-accordion-checkbox[type="checkbox"]+* .mj-accordion-title { cursor: pointer; touch-action: manipulation; -webkit-user-select: none; -moz-user-select: none; user-select: none; }
  .mj-accordion-checkbox[type="checkbox"]+* .mj-accordion-content { overflow: hidden; display: none; }
  .mj-accordion-checkbox[type="checkbox"]+* .mj-accordion-more { display: block !important; }
  .mj-accordion-checkbox:checked+* .mj-accordion-content { display: block; }
  .mj-accordion-checkbox:checked+* .mj-accordion-more { display: none !important; }
  .mj-accordion-checkbox:checked+* .mj-accordion-less { display: block !important; }
}
.moz-text-html input.mj-accordion-checkbox+* .mj-accordion-title { cursor: auto; touch-action: auto; -webkit-user-select: auto; -moz-user-select: auto; user-select: auto; }
.moz-text-html input.mj-accordion-checkbox+* .mj-accordion-content { overflow: hidden; display: block; }
.moz-text-html input.mj-accordion-checkbox+* .mj-accordion-ico { display: none; }
@goodbye { @gmail }
`

type mjAccordionRenderer struct {
	base
	e *MjAccordion
}

func (e *MjAccordion) newRenderer(ctx *renderContext) renderer {
	r := &mjAccordionRenderer{e: e}
	r.init(r, ctx)
	return r
}

func (r *mjAccordionRenderer) tag() string                       { return TagMjAccordion }
func (r *mjAccordionRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

var mjAccordionDefaults = map[string]string{
	"border":             "2px solid black",
	"font-family":        "Ubuntu, Helvetica, Arial, sans-serif",
	"icon-align":         "middle",
	"icon-position":      "right",
	"icon-height":        "32px",
	"icon-width":         "32px",
	"icon-wrapped-url":   "https://i.imgur.com/bIXv1bk.png",
	"icon-wrapped-alt":   "+",
	"icon-unwrapped-url": "https://i.imgur.com/w4uTygT.png",
	"icon-unwrapped-alt": "-",
	"padding":            "10px 25px",
}

func (r *mjAccordionRenderer) defaultAttribute(k string) Opt[string] {
	return lookupDefault(mjAccordionDefaults, k)
}

func (r *mjAccordionRenderer) getWidth() Opt[units.Size] {
	if r.containerWidth.OK {
		return Some(units.PixelSize(float32(r.containerWidth.V)))
	}
	return Opt[units.Size]{}
}

func (r *mjAccordionRenderer) render(c *renderCursor) {
	c.header.maybeAddFontFamilies(r.attr("font-family"))
	c.header.addStyle(mjAccordionStyle)
	tbody := tagTbody()
	table := tagTable().
		addStyle("width", "100%").
		addStyle("border-collapse", "collapse").
		maybeStyle("border", r.attr("border")).
		addStyle("border-bottom", "none").
		maybeStyle("font-family", r.attr("font-family")).
		addAttr("cellspacing", "0").
		addAttr("cellpadding", "0").
		addClass("mj-accordion")
	table.open(c.buf)
	tbody.open(c.buf)
	var childAttrs []kv
	for _, k := range accordionChildAttributes {
		if v := r.attr(k); v.OK {
			childAttrs = append(childAttrs, kv{k, v.V})
		}
	}
	for _, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		for _, a := range childAttrs {
			cr.addExtraAttribute(a.k, a.v)
		}
		cr.render(c)
	}
	tbody.close(c.buf)
	table.close(c.buf)
}

// lookupDefault returns m[k] as an Opt.
func lookupDefault(m map[string]string, k string) Opt[string] {
	if v, ok := m[k]; ok {
		return Some(v)
	}
	return Opt[string]{}
}
