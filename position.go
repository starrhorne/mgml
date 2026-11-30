package mgml

import "unicode/utf8"

// LineCol converts a byte offset into src (for example Span.Start of a
// ParseError or Warning, with src the text of its Origin) to a 1-based line
// and column. Lines end at "\n". The column counts UTF-8 characters, so a
// tab or a wide character is one column. An offset outside src is clamped
// to it; an offset inside a multi-byte character gives that character's
// column.
func LineCol(src string, offset int) (line, col int) {
	offset = max(0, min(offset, len(src)))
	line, col = 1, 1
	for i := 0; i < offset; {
		r, n := utf8.DecodeRuneInString(src[i:])
		if i+n > offset {
			break
		}
		i += n
		if r == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return line, col
}
