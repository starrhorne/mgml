package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/units"
)

// sectionLike is the shared SectionLikeRender / WithMjSectionBackground
// logic of mj-section and mj-wrapper (mj_section/render.rs). The embedding
// renderer must set self via init and children.
type sectionLike struct {
	base
	children []Child
	// wrappedChildren overrides renderWrappedChildren (mj-wrapper); nil
	// means the section behaviour.
	wrappedChildren func(c *renderCursor)
}

const (
	defaultBackgroundPosition = "top center"
	defaultBackgroundRepeat   = "repeat"
	defaultBackgroundSize     = "auto"
)

func isHorizontalPosition(v string) bool { return v == "left" || v == "right" || v == "center" }
func isVerticalPosition(v string) bool   { return v == "top" || v == "bottom" || v == "center" }

func (s *sectionLike) hasBackground() bool { return s.attrExists("background-url") }
func (s *sectionLike) isFullWidth() bool   { return s.attrExists("full-width") }

func (s *sectionLike) parseBackgroundPosition() (string, string) {
	pos := s.attr("background-position").Or(defaultBackgroundPosition)
	parts := strings.FieldsFunc(pos, isRustWhitespace)
	switch {
	case len(parts) == 0:
		return "center", "top"
	case len(parts) == 1:
		if isVerticalPosition(parts[0]) {
			return "center", parts[0]
		}
		return parts[0], "center"
	default:
		if isVerticalPosition(parts[0]) && isHorizontalPosition(parts[1]) {
			return parts[1], parts[0]
		}
		return parts[0], parts[1]
	}
}

func (s *sectionLike) backgroundPosition() (string, string) {
	x, y := s.parseBackgroundPosition()
	return s.attr("background-position-x").Or(x), s.attr("background-position-y").Or(y)
}

func (s *sectionLike) backgroundPositionStr() string {
	x, y := s.backgroundPosition()
	return x + " " + y
}

func (s *sectionLike) background() Opt[string] {
	var res []string
	if c := s.attr("background-color"); c.OK {
		res = append(res, c.V)
	}
	if u := s.attr("background-url"); u.OK {
		res = append(res, "url('"+u.V+"')")
		res = append(res, s.backgroundPositionStr()+" / "+s.attr("background-size").Or(defaultBackgroundSize))
		res = append(res, s.attr("background-repeat").Or(defaultBackgroundRepeat))
	}
	if len(res) == 0 {
		return Opt[string]{}
	}
	return Some(strings.Join(res, " "))
}

func (s *sectionLike) setBackgroundStyle(t *Tag) *Tag {
	if s.hasBackground() {
		return t.maybeStyle("background", s.background()).
			addStyle("background-position", s.backgroundPositionStr()).
			maybeStyle("background-repeat", s.attr("background-repeat")).
			maybeStyle("background-size", s.attr("background-size"))
	}
	return t.maybeStyle("background", s.attr("background-color")).
		maybeStyle("background-color", s.attr("background-color"))
}

func (s *sectionLike) vfillPosition() string {
	if s.attrEquals("background-size", "auto") {
		return "0.5, 0"
	}
	x, y := s.backgroundPosition()
	repeat := s.attrEquals("background-repeat", "repeat")
	switch x {
	case "left":
		x = "0%"
	case "center":
		x = "50%"
	case "right":
		x = "100%"
	default:
		if !strings.HasSuffix(x, "%") {
			x = "50%"
		}
	}
	switch y {
	case "top":
		y = "0%"
	case "center":
		y = "50%"
	case "bottom":
		y = "100%"
	default:
		if !strings.HasSuffix(y, "%") {
			y = "0%"
		}
	}
	conv := func(v string) float32 {
		if p, ok := units.ParsePercent(v); ok {
			if repeat {
				return float32(p) * 0.01
			}
			return (float32(p) - 50.0) * 0.01
		}
		if repeat {
			return 0.5
		}
		return 0
	}
	return units.FormatF32(conv(x)) + ", " + units.FormatF32(conv(y))
}

func (s *sectionLike) vfillTag() *Tag {
	noRepeat := s.attrEquals("background-repeat", "no-repeat")
	size := s.attr("background-size")
	sizeAuto := size.OK && size.V == "auto"
	vmlType := "tile"
	if noRepeat && !sizeAuto {
		vmlType = "frame"
	}
	var vsize, aspect Opt[string]
	if size.OK {
		switch size.V {
		case "cover":
			vsize, aspect = Some("1,1"), Some("atleast")
		case "contain":
			vsize, aspect = Some("1,1"), Some("atmost")
		case "auto":
		default:
			vsize = Some(strings.ReplaceAll(size.V, " ", ","))
			if len(strings.Split(size.V, " ")) == 1 {
				aspect = Some("atmost")
			}
		}
	}
	pos := s.vfillPosition()
	return newTag("v:fill").
		addAttr("position", pos).
		addAttr("origin", pos).
		maybeAttr("src", s.attr("background-url")).
		maybeAttr("color", s.attr("background-color")).
		maybeAttr("size", vsize).
		addAttr("type", vmlType).
		maybeAttr("aspect", aspect)
}

func (s *sectionLike) containerWidthStr() Opt[string] {
	if s.containerWidth.OK {
		return Some(s.containerWidth.V.String())
	}
	return Opt[string]{}
}

func (s *sectionLike) currentWidth() Opt[units.Pixel] {
	if !s.containerWidth.OK {
		return Opt[units.Pixel]{}
	}
	hb := borderHorizontal(s.self)
	hp := paddingHorizontal(s.self)
	return Some(units.Pixel(float32(s.containerWidth.V) - float32(hb) - float32(hp)))
}

func (s *sectionLike) renderWithBackground(c *renderCursor, content func()) {
	full := s.isFullWidth()
	vrect := newTag("v:rect")
	if full {
		vrect.addStyle("mso-width-percent", "1000")
	} else {
		vrect.maybeStyle("width", s.containerWidthStr())
	}
	vrect.addAttr("xmlns:v", "urn:schemas-microsoft-com:vml").
		addAttr("fill", "true").
		addAttr("stroke", "false")
	vfill := s.vfillTag()
	vtextbox := newTag("v:textbox").addAttr("inset", "0,0,0,0").addStyle("mso-fit-shape-to-text", "true")
	vrect.open(c.buf)
	vfill.closed(c.buf)
	vtextbox.open(c.buf)
	c.buf.endConditional()
	content()
	c.buf.startConditional()
	vtextbox.close(c.buf)
	vrect.close(c.buf)
}

func (s *sectionLike) setStyleSectionDiv(t *Tag) *Tag {
	if !s.isFullWidth() {
		t = s.setBackgroundStyle(t)
	}
	br := s.attr("border-radius")
	t.addStyle("margin", "0px auto").
		maybeStyle("max-width", s.containerWidthStr()).
		maybeStyle("border-radius", br)
	if br.OK {
		t.addStyle("overflow", "hidden")
	}
	return t
}

func (s *sectionLike) renderWrap(c *renderCursor, content func()) {
	table := tagTablePresentation().
		maybeAttr("bgcolor", s.attr("background-color")).
		addAttr("align", "center")
	if s.containerWidth.OK {
		table.addAttr("width", units.FormatF32(float32(s.containerWidth.V)))
	}
	table.maybeStyle("width", s.containerWidthStr()).
		maybeSuffixedClass(s.attr("css-class"), "outlook")
	tr := tagTr()
	td := tagTd().addStyle("line-height", "0px").addStyle("font-size", "0px").addStyle("mso-line-height-rule", "exactly")
	c.buf.startConditional()
	table.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	content()
	td.close(c.buf)
	tr.close(c.buf)
	table.close(c.buf)
	c.buf.endConditional()
}

func (s *sectionLike) renderWrappedChildren(c *renderCursor) {
	if s.wrappedChildren != nil {
		s.wrappedChildren(c)
		return
	}
	siblings := len(s.children)
	raw := countRaw(s.children)
	width := s.currentWidth()
	tr := tagTr()
	tr.open(c.buf)
	c.buf.endConditional()
	for _, ch := range s.children {
		r := ch.newRenderer(s.ctx)
		r.setSiblings(siblings)
		r.setRawSiblings(raw)
		r.setContainerWidth(width)
		if ch.isRaw() {
			r.render(c)
			continue
		}
		c.buf.startConditional()
		td := tagTd()
		r.setStyle("td-outlook", td)
		td.maybeAttr("align", attr(r, "align")).
			maybeSuffixedClass(attr(r, "css-class"), "outlook")
		td.open(c.buf)
		c.buf.endConditional()
		r.render(c)
		c.buf.startConditional()
		td.close(c.buf)
		c.buf.endConditional()
	}
	c.buf.startConditional()
	tr.close(c.buf)
}

func (s *sectionLike) setStyleSectionTable(t *Tag) *Tag {
	if !s.isFullWidth() {
		t = s.setBackgroundStyle(t)
	}
	t.addStyle("width", "100%")
	if s.attr("border-radius").OK {
		t.addStyle("border-collapse", "separate")
	}
	return t
}

func (s *sectionLike) setStyleSectionTd(t *Tag) *Tag {
	for _, k := range []string{"border", "border-bottom", "border-left", "border-right", "border-top", "border-radius", "direction"} {
		t.maybeStyle(k, s.attr(k))
	}
	t.addStyle("font-size", "0px")
	for _, k := range []string{"padding", "padding-bottom", "padding-left", "padding-right", "padding-top"} {
		t.maybeStyle(k, s.attr(k))
	}
	return t.maybeStyle("text-align", s.attr("text-align"))
}

func (s *sectionLike) renderSection(c *renderCursor) {
	full := s.isFullWidth()
	div := s.setStyleSectionDiv(tagDiv())
	if !full {
		div.maybeClass(s.attr("css-class"))
	}
	innerDiv := tagDiv().addStyle("line-height", "0").addStyle("font-size", "0")
	tt := tagTablePresentation().addAttr("align", "center")
	if !full {
		tt.maybeAttr("background", s.attr("background-url"))
	}
	table := s.setStyleSectionTable(tt)
	tbody, tr := tagTbody(), tagTr()
	td := s.setStyleSectionTd(tagTd())
	innerTable := tagTablePresentation()
	hasBg := s.hasBackground()
	div.open(c.buf)
	if hasBg {
		innerDiv.open(c.buf)
	}
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	c.buf.startConditional()
	innerTable.open(c.buf)
	s.renderWrappedChildren(c)
	innerTable.close(c.buf)
	c.buf.endConditional()
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
	if hasBg {
		innerDiv.close(c.buf)
	}
	div.close(c.buf)
}

func (s *sectionLike) fullWidthTable() *Tag {
	t := tagTablePresentation()
	if s.isFullWidth() {
		t = s.setBackgroundStyle(t)
	}
	return t.maybeStyle("border-radius", s.attr("border-radius")).
		addStyle("width", "100%").
		addAttr("align", "center").
		maybeClass(s.attr("css-class")).
		maybeAttr("background", s.attr("background-url"))
}

func (s *sectionLike) renderFullWidth(c *renderCursor) {
	table := s.fullWidthTable()
	tbody, tr, td := tagTbody(), tagTr(), tagTd()
	table.open(c.buf)
	tbody.open(c.buf)
	tr.open(c.buf)
	td.open(c.buf)
	inner := func() {
		s.renderWrap(c, func() {
			c.buf.endConditional()
			s.renderSection(c)
			c.buf.startConditional()
		})
	}
	if s.hasBackground() {
		c.buf.startConditional()
		s.renderWithBackground(c, inner)
		c.buf.endConditional()
	} else {
		inner()
	}
	td.close(c.buf)
	tr.close(c.buf)
	tbody.close(c.buf)
	table.close(c.buf)
}

func (s *sectionLike) renderSimple(c *renderCursor) {
	s.renderWrap(c, func() {
		if s.hasBackground() {
			s.renderWithBackground(c, func() { s.renderSection(c) })
		} else {
			c.buf.endConditional()
			s.renderSection(c)
			c.buf.startConditional()
		}
	})
}
