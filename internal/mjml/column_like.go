package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/units"
)

// column_like.go holds the width code shared by mj-column and mj-group.

// columnLikeCurrentWidth is current_width of mj-column and mj-group: the
// container width share minus paddings, borders and inner borders.
func columnLikeCurrentWidth(r renderer, container Opt[units.Pixel], nonRaw int) Opt[units.Pixel] {
	if !container.OK {
		return Opt[units.Pixel]{}
	}
	parent := float32(container.V)
	borders := float32(borderHorizontal(r))
	paddings := float32(paddingHorizontal(r))
	innerBorders := float32(innerBorderLeft(r).Or(0)) + float32(innerBorderRight(r).Or(0))
	all := paddings + borders + innerBorders
	cw := attrSize(r, "width").Or(units.PixelSize(parent / float32(nonRaw)))
	if cw.IsPercent() {
		return Some(units.Pixel(float32(float32(parent*cw.V)/100.0) - all))
	}
	return Some(units.Pixel(cw.V - all))
}

// columnLikeParsedWidth is get_parsed_width.
func columnLikeParsedWidth(width Opt[units.Size], nonRaw int) units.Size {
	return width.Or(units.PercentSize(100.0 / float32(nonRaw)))
}

// columnLikeClass is get_column_class.
func columnLikeClass(width Opt[units.Size], nonRaw int) (string, units.Size) {
	pw := columnLikeParsedWidth(width, nonRaw)
	var name string
	if pw.IsPercent() {
		name = "mj-column-per-" + units.FormatF32(pw.V)
	} else {
		name = "mj-column-px-" + units.FormatF32(pw.V)
	}
	return strings.ReplaceAll(name, ".", "-"), pw
}
