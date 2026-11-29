package acceptance

import (
	"bytes"
	"fmt"
)

const diffContext = 80

// describeMismatch returns "" when want and got are byte-identical, else a
// report with both lengths, the first differing offset (with line and
// column) and up to 80 bytes of context on each side of it.
func describeMismatch(want, got []byte) string {
	if bytes.Equal(want, got) {
		return ""
	}
	n := min(len(want), len(got))
	i := 0
	for i < n && want[i] == got[i] {
		i++
	}
	line := bytes.Count(want[:i], []byte("\n")) + 1
	col := i - bytes.LastIndexByte(want[:i], '\n')
	start := max(0, i-diffContext)
	return fmt.Sprintf("  lengths: want %d, got %d\n  first difference at byte %d (line %d, column %d)\n  before: %q\n  want:   %q\n  got:    %q",
		len(want), len(got), i, line, col,
		want[start:i], window(want, i), window(got, i))
}

func window(b []byte, i int) []byte {
	if i >= len(b) {
		return nil
	}
	return b[i:min(len(b), i+diffContext)]
}
