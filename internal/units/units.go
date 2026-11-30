// Package units holds mrml's size types (helper/size.rs, helper/spacing.rs)
// with Rust-compatible float32 parsing and formatting.
package units

import (
	"math"
	"strconv"
	"strings"
)

// Pixel is a length in px.
type Pixel float32

// Percent is a percentage.
type Percent float32

// SizeKind is the variant of a Size.
type SizeKind uint8

const (
	SizePixel SizeKind = iota
	SizePercent
	SizeRaw
)

// Size is a pixel, percent or unitless value.
type Size struct {
	Kind SizeKind
	V    float32
}

// PixelSize returns Size::pixel(v).
func PixelSize(v float32) Size { return Size{Kind: SizePixel, V: v} }

// PercentSize returns Size::percent(v).
func PercentSize(v float32) Size { return Size{Kind: SizePercent, V: v} }

// Spacing is a CSS box shorthand: top, right, bottom, left.
type Spacing struct{ Top, Right, Bottom, Left Pixel }

// validFloat checks the grammar of Rust's f32::from_str:
// [+-]?(inf|infinity|nan|(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?), case-insensitive.
func validFloat(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i = 1
	}
	rest := s[i:]
	switch strings.ToLower(rest) {
	case "inf", "infinity", "nan":
		return true
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		ed := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			ed++
		}
		if ed == 0 {
			return false
		}
	}
	return i == len(s)
}

// ParseF32 is Rust's f32::from_str.
func ParseF32(s string) (float32, bool) {
	if !validFloat(s) {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 32)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return float32(f), true
		}
		return 0, false
	}
	return float32(f), true
}

// FormatF32 is Rust's `{}` for f32.
func FormatF32(v float32) string {
	switch {
	case math.IsNaN(float64(v)):
		return "NaN"
	case math.IsInf(float64(v), 1):
		return "inf"
	case math.IsInf(float64(v), -1):
		return "-inf"
	}
	return strconv.FormatFloat(float64(v), 'f', -1, 32)
}

// ParsePixel parses "<f32>px" or exactly "0". No trimming.
func ParsePixel(s string) (Pixel, bool) {
	if rest, ok := strings.CutSuffix(s, "px"); ok {
		v, ok := ParseF32(rest)
		return Pixel(v), ok
	}
	if s == "0" {
		return 0, true
	}
	return 0, false
}

// ParsePercent parses "<f32>%".
func ParsePercent(s string) (Percent, bool) {
	if rest, ok := strings.CutSuffix(s, "%"); ok {
		v, ok := ParseF32(rest)
		return Percent(v), ok
	}
	return 0, false
}

// ParseSize parses px, %, else a bare f32 (Raw).
func ParseSize(s string) (Size, bool) {
	switch {
	case strings.HasSuffix(s, "px"):
		p, ok := ParsePixel(s)
		return Size{Kind: SizePixel, V: float32(p)}, ok
	case strings.HasSuffix(s, "%"):
		p, ok := ParsePercent(s)
		return Size{Kind: SizePercent, V: float32(p)}, ok
	default:
		v, ok := ParseF32(s)
		return Size{Kind: SizeRaw, V: v}, ok
	}
}

// ParseSpacing splits on single spaces; 1-4 px values (more are ignored).
func ParseSpacing(s string) (Spacing, bool) {
	parts := strings.Split(s, " ")
	px := make([]Pixel, 0, 4)
	for i, p := range parts {
		if i == 4 {
			break
		}
		v, ok := ParsePixel(p)
		if !ok {
			return Spacing{}, false
		}
		px = append(px, v)
	}
	switch len(px) {
	case 1:
		return Spacing{px[0], px[0], px[0], px[0]}, true
	case 2:
		return Spacing{px[0], px[1], px[0], px[1]}, true
	case 3:
		return Spacing{px[0], px[1], px[2], px[1]}, true
	default:
		return Spacing{px[0], px[1], px[2], px[3]}, true
	}
}

// PixelFromBorder parses the first whitespace-separated token as px.
func PixelFromBorder(s string) (Pixel, bool) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0, false
	}
	return ParsePixel(f[0])
}

func (p Pixel) String() string   { return FormatF32(float32(p)) + "px" }
func (p Percent) String() string { return FormatF32(float32(p)) + "%" }

// Value returns the float value.
func (p Pixel) Value() float32 { return float32(p) }

// Lower is Pixel::lower: v <= 1 ? 0 : v-1.
func (p Pixel) Lower() Pixel {
	if p <= 1 {
		return 0
	}
	return p - 1
}

func (s Size) String() string {
	switch s.Kind {
	case SizePixel:
		return Pixel(s.V).String()
	case SizePercent:
		return Percent(s.V).String()
	default:
		return FormatF32(s.V)
	}
}

// Value returns the float value of any variant.
func (s Size) Value() float32 { return s.V }

// IsPercent reports a percent size.
func (s Size) IsPercent() bool { return s.Kind == SizePercent }

// IsPixel reports a pixel size.
func (s Size) IsPixel() bool { return s.Kind == SizePixel }

// Round rounds half away from zero (Rust f32::round).
func Round(v float32) float32 { return float32(math.Round(float64(v))) }
