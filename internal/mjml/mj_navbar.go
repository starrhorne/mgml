package mjml

import (
	"github.com/starrhorne/mgml/internal/jsonx"
	"github.com/starrhorne/mgml/internal/units"
)

// parseMjNavbarChildren: comments and MjNavbarLink only; any other element is an
// unexpected-element error at the tag span; text is unexpected.
func parseMjNavbarChildren(c *cursor) ([]Child, error) {
	return parseRestrictedChildren(c, TagMjNavbarLink, func(t token) (Child, error) { return parseMjNavbarLink(c, t) })
}

var mjNavbarDecoders map[string]decodeFn

func init() {
	mjNavbarDecoders = map[string]decodeFn{TagComment: df(decodeComment), TagMjNavbarLink: df(decodeMjNavbarLink)}
}

func decodeMjNavbarChild(v jsonx.Value) (Child, error) {
	return decodeInContext(v, mjNavbarDecoders, false, nil)
}

// parseMjNavbar parses MjNavbar (generic component, restricted children).
func parseMjNavbar(c *cursor, tag token) (*MjNavbar, error) {
	e := &MjNavbar{}
	if err := parseElement(c, &e.Element, parseMjNavbarChildren); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbar) appendJSON(dst []byte) []byte {
	return appendComponentJSON(dst, TagMjNavbar, &e.Attributes, e.Children)
}
func (e *MjNavbar) print(p *printer) { printComponent(p, TagMjNavbar, &e.Attributes, e.Children) }

func decodeMjNavbar(v jsonx.Value) (*MjNavbar, error) {
	e := &MjNavbar{}
	if err := decodeElement(v, TagMjNavbar, &e.Element, decodeMjNavbarChild); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *MjNavbar) isRaw() bool { return false }

type mjNavbarRenderer struct {
	base
	e  *MjNavbar
	id string
}

// newRenderer takes the hamburger id here, as Rust does in renderer().
func (e *MjNavbar) newRenderer(ctx *renderContext) renderer {
	r := &mjNavbarRenderer{e: e, id: ctx.newID()}
	r.init(r, ctx)
	return r
}

func (r *mjNavbarRenderer) tag() string                       { return TagMjNavbar }
func (r *mjNavbarRenderer) rawAttribute(k string) Opt[string] { return r.e.Attributes.Get(k) }

var mjNavbarDefaults = map[string]string{
	"align":               "center",
	"ico-align":           "center",
	"ico-open":            "&#9776;",
	"ico-close":           "&#8855;",
	"ico-color":           "#000000",
	"ico-font-family":     "Ubuntu, Helvetica, Arial, sans-serif",
	"ico-font-size":       "30px",
	"ico-text-transform":  "uppercase",
	"ico-padding":         "10px",
	"ico-text-decoration": "none",
	"ico-line-height":     "30px",
}

func (r *mjNavbarRenderer) defaultAttribute(k string) Opt[string] {
	return lookupDefault(mjNavbarDefaults, k)
}

func (r *mjNavbarRenderer) getWidth() Opt[units.Size] {
	if r.containerWidth.OK {
		return Some(units.PixelSize(float32(r.containerWidth.V)))
	}
	return Opt[units.Size]{}
}

var mjNavbarLabelStyles = []kv{
	{"color", "ico-color"},
	{"font-size", "ico-font-size"},
	{"font-family", "ico-font-family"},
	{"text-transform", "ico-text-transform"},
	{"text-decoration", "ico-text-decoration"},
	{"line-height", "ico-line-height"},
	{"padding-top", "ico-padding-top"},
	{"padding-right", "ico-padding-right"},
	{"padding-bottom", "ico-padding-bottom"},
	{"padding-left", "ico-padding-left"},
	{"padding", "ico-padding"},
}

func (r *mjNavbarRenderer) renderHamburger(b *buffer) {
	input := newTag("input").
		addStyle("display", "none !important").
		addStyle("max-height", "0").
		addStyle("visibility", "hidden").
		addClass("mj-menu-checkbox").
		addAttr("id", r.id).
		addAttr("type", "checkbox")
	div := tagDiv().
		addStyle("display", "none").
		addStyle("max-height", "0px").
		addStyle("max-width", "0px").
		addStyle("font-size", "0px").
		addStyle("overflow", "hidden").
		addClass("mj-menu-trigger")
	label := newTag("label").
		addStyle("display", "block").
		addStyle("cursor", "pointer").
		addStyle("mso-hide", "all").
		addStyle("-moz-user-select", "none").
		addStyle("user-select", "none")
	for _, s := range mjNavbarLabelStyles {
		label.maybeStyle(s.k, r.attr(s.v))
	}
	label.maybeAttr("align", r.attr("ico-align")).
		addClass("mj-menu-label").
		addAttr("for", r.id)
	spanOpen := newTag("span").addStyle("mso-hide", "all").addClass("mj-menu-icon-open")
	spanClose := newTag("span").
		addStyle("display", "none").
		addStyle("mso-hide", "all").
		addClass("mj-menu-icon-close")

	b.startMsoNegationConditional()
	input.closed(b)
	b.endNegationConditional()
	div.open(b)
	label.open(b)
	spanOpen.open(b)
	if v := r.attr("ico-open"); v.OK {
		b.pushStr(v.V)
	}
	spanOpen.close(b)
	spanClose.open(b)
	if v := r.attr("ico-close"); v.OK {
		b.pushStr(v.V)
	}
	spanClose.close(b)
	label.close(b)
	div.close(b)
}

func (r *mjNavbarRenderer) style() string {
	return `
        noinput.mj-menu-checkbox { display:block!important; max-height:none!important; visibility:visible!important; }
        @media only screen and (max-width:` + r.ctx.header.breakpoint.Lower().String() + `) {
          .mj-menu-checkbox[type="checkbox"] ~ .mj-inline-links { display:none!important; }
          .mj-menu-checkbox[type="checkbox"]:checked ~ .mj-inline-links,
          .mj-menu-checkbox[type="checkbox"] ~ .mj-menu-trigger { display:block!important; max-width:none!important; max-height:none!important; font-size:inherit!important; }
          .mj-menu-checkbox[type="checkbox"] ~ .mj-inline-links > a { display:block!important; }
          .mj-menu-checkbox[type="checkbox"]:checked ~ .mj-menu-trigger .mj-menu-icon-close { display:block!important; }
          .mj-menu-checkbox[type="checkbox"]:checked ~ .mj-menu-trigger .mj-menu-icon-open { display:none!important; }
        }
        `
}

func (r *mjNavbarRenderer) render(c *renderCursor) {
	c.header.addStyle(r.style())
	div := tagDiv().addClass("mj-inline-links")
	table := tagTablePresentation().maybeAttr("align", r.attr("align"))
	tr := tagTr()
	baseURL := r.attr("base-url")
	if r.attrEquals("hamburger", "hamburger") {
		r.renderHamburger(c.buf)
	}
	div.open(c.buf)
	c.buf.startConditional()
	table.open(c.buf)
	tr.open(c.buf)
	c.buf.endConditional()
	for _, ch := range r.e.Children {
		cr := ch.newRenderer(r.ctx)
		if baseURL.OK {
			cr.addExtraAttribute("navbar-base-url", baseURL.V)
		}
		cr.render(c)
	}
	c.buf.startConditional()
	tr.close(c.buf)
	table.close(c.buf)
	c.buf.endConditional()
	div.close(c.buf)
}
