package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/units"
)

// attr resolves an attribute; first hit wins (D20): own attribute, parent
// extras, mj-class, per-tag defaults, mj-all, component default.
func attr(r renderer, key string) Opt[string] {
	if v := r.rawAttribute(key); v.OK {
		return v
	}
	if v := r.rawExtraAttribute(key); v.OK {
		return v
	}
	h := r.context().header
	if classes := r.rawAttribute("mj-class"); classes.OK {
		for _, c := range strings.Split(classes.V, " ") {
			if v := h.attributeClass(strings.TrimFunc(c, isRustWhitespace), key); v.OK {
				return v
			}
		}
	}
	if t := r.tag(); t != "" {
		if v := h.attributeElement(t, key); v.OK {
			return v
		}
	}
	if v := h.attributeAll(key); v.OK {
		return v
	}
	return r.defaultAttribute(key)
}

// isRustWhitespace is char::is_whitespace (White_Space property).
func isRustWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// trimRust is str::trim.
func trimRust(s string) string { return strings.TrimFunc(s, isRustWhitespace) }

func attrExists(r renderer, key string) bool { return attr(r, key).OK }

func attrEquals(r renderer, key, value string) bool {
	v := attr(r, key)
	return v.OK && v.V == value
}

// attrPixel: a parse failure gives None, no fall-through.
func attrPixel(r renderer, key string) Opt[units.Pixel] {
	if v := attr(r, key); v.OK {
		if p, ok := units.ParsePixel(v.V); ok {
			return Some(p)
		}
	}
	return Opt[units.Pixel]{}
}

func attrSize(r renderer, key string) Opt[units.Size] {
	if v := attr(r, key); v.OK {
		if s, ok := units.ParseSize(v.V); ok {
			return Some(s)
		}
	}
	return Opt[units.Size]{}
}

func attrSpacing(r renderer, key string) Opt[units.Spacing] {
	if v := attr(r, key); v.OK {
		if s, ok := units.ParseSpacing(v.V); ok {
			return Some(s)
		}
	}
	return Opt[units.Spacing]{}
}

func attrBorder(r renderer, key string) Opt[units.Pixel] {
	if v := attr(r, key); v.OK {
		if p, ok := units.PixelFromBorder(v.V); ok {
			return Some(p)
		}
	}
	return Opt[units.Pixel]{}
}

func orPixel(a Opt[units.Pixel], b func() Opt[units.Pixel]) Opt[units.Pixel] {
	if a.OK {
		return a
	}
	return b()
}

func borderLeft(r renderer) Opt[units.Pixel] {
	return orPixel(attrBorder(r, "border-left"), func() Opt[units.Pixel] { return attrBorder(r, "border") })
}

func borderRight(r renderer) Opt[units.Pixel] {
	return orPixel(attrBorder(r, "border-right"), func() Opt[units.Pixel] { return attrBorder(r, "border") })
}

func borderHorizontal(r renderer) units.Pixel {
	return units.Pixel(float32(borderLeft(r).Or(0)) + float32(borderRight(r).Or(0)))
}

func innerBorderLeft(r renderer) Opt[units.Pixel] {
	return orPixel(attrBorder(r, "inner-border-left"), func() Opt[units.Pixel] { return attrBorder(r, "inner-border") })
}

func innerBorderRight(r renderer) Opt[units.Pixel] {
	return orPixel(attrBorder(r, "inner-border-right"), func() Opt[units.Pixel] { return attrBorder(r, "inner-border") })
}

func paddingSide(r renderer, key string, side func(units.Spacing) units.Pixel) Opt[units.Pixel] {
	if p := attrPixel(r, key); p.OK {
		return p
	}
	if s := attrSpacing(r, "padding"); s.OK {
		return Some(side(s.V))
	}
	return Opt[units.Pixel]{}
}

func paddingTop(r renderer) Opt[units.Pixel] {
	return paddingSide(r, "padding-top", func(s units.Spacing) units.Pixel { return s.Top })
}

func paddingBottom(r renderer) Opt[units.Pixel] {
	return paddingSide(r, "padding-bottom", func(s units.Spacing) units.Pixel { return s.Bottom })
}

func paddingLeft(r renderer) Opt[units.Pixel] {
	return paddingSide(r, "padding-left", func(s units.Spacing) units.Pixel { return s.Left })
}

func paddingRight(r renderer) Opt[units.Pixel] {
	return paddingSide(r, "padding-right", func(s units.Spacing) units.Pixel { return s.Right })
}

func paddingHorizontal(r renderer) units.Pixel {
	return units.Pixel(float32(paddingLeft(r).Or(0)) + float32(paddingRight(r).Or(0)))
}

func paddingVertical(r renderer) units.Pixel {
	return units.Pixel(float32(paddingTop(r).Or(0)) + float32(paddingBottom(r).Or(0)))
}
