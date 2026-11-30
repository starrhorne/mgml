package mjml

import (
	"sort"
	"strings"
)

// Checks of the opaque content of mj-raw and the other ending tags.
//
// The content is copied to the output as written (R11, B26), so an author
// error in it reaches the email without an error. scanOpaque reads the text
// like a browser reads HTML and reports what is certain to be an error. It
// never changes the text.

// opaqueFinding is one finding of scanOpaque. start and end are offsets into
// the scanned text; the span starts at "<".
type opaqueFinding struct {
	kind       string // WarnUncompiledElement
	start, end int
	msg        string
}

// scanOpaque scans the content of the element host (for example "mj-text").
func scanOpaque(s, host string) []opaqueFinding {
	var out []opaqueFinding
	n := len(s)
	for i := 0; i < n; {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			break
		}
		i += j
		switch {
		case hasPrefixFold(s[i:], "<!--"):
			end, ok := skipComment(s, i)
			if !ok {
				return finish(out)
			}
			i = end
		case len(s) > i+1 && s[i+1] == '/':
			// An end tag, or "</" that is not one.
			if i+2 < n && isASCIILetter(s[i+2]) {
				end, _, ok := scanTag(s, i, i+2)
				if !ok {
					return finish(out)
				}
				i = end
			} else {
				i += 2
			}
		case len(s) > i+1 && isASCIILetter(s[i+1]):
			end, name, ok := scanTag(s, i, i+1)
			if !ok {
				return finish(out)
			}
			if hasPrefixFold(name, "mj-") {
				out = append(out, uncompiledFinding(s, host, i, name))
			}
			i = end
			if rawTextElement(name) {
				at := indexCloseFold(s[i:], name)
				if at < 0 {
					return finish(out)
				}
				i += at
			}
		default:
			i++
		}
	}
	return finish(out)
}

// finish orders the findings by position.
func finish(out []opaqueFinding) []opaqueFinding {
	sort.SliceStable(out, func(a, b int) bool { return out[a].start < out[b].start })
	return out
}

func uncompiledFinding(s, host string, at int, name string) opaqueFinding {
	f := opaqueFinding{kind: WarnUncompiledElement, start: at, end: at + 1 + len(name)}
	if equalFoldASCII(name, "mj-include") {
		f.msg = "<" + name + "> inside <" + host + "> is not loaded in this place; it is copied to the email as written. " +
			"Move the mj-include out of <" + host + ">"
	} else {
		f.msg = "<" + name + "> inside <" + host + "> is copied to the email as written; " +
			"MJML elements are not allowed in HTML content"
	}
	return f
}

// skipComment returns the offset after the comment that starts at i. Text
// in a comment is not scanned, except Outlook conditional comments: their
// content is markup for Outlook, so it is scanned as markup.
func skipComment(s string, i int) (end int, ok bool) {
	body := i + 4
	rest := s[body:]
	switch {
	case isCondOpen(rest):
		// <!--[if mso]> ... <![endif]-->: the browser sees a comment, Outlook
		// sees the markup. Scan the markup.
		if !strings.Contains(rest, "-->") {
			return 0, false
		}
		k := strings.Index(rest, "]>")
		end = body + k + 2
		if strings.HasPrefix(s[end:], "<!-->") {
			end += 5 // downlevel-revealed: <!--[if !mso]><!-->
		}
		return end, true
	case strings.HasPrefix(rest, ">"):
		return body + 1, true
	case strings.HasPrefix(rest, "->"):
		return body + 2, true
	case hasPrefixFold(rest, "<![endif]-->"):
		return body + len("<![endif]-->"), true // downlevel-revealed end
	}
	a := strings.Index(rest, "-->")
	b := strings.Index(rest, "--!>")
	switch {
	case a < 0 && b < 0:
		return 0, false
	case b >= 0 && (a < 0 || b < a):
		return body + b + 4, true
	}
	return body + a + 3, true
}

// isCondOpen reports "[if" ... "]>" at the start of s (after "<!--").
func isCondOpen(s string) bool {
	return hasPrefixFold(s, "[if") && strings.Contains(s, "]>")
}

// scanTag scans the tag that starts at s[at] ("<"); nameStart is the offset
// of its name. It returns the offset after ">" and the name as written. ok
// is false when the text ends inside the tag.
func scanTag(s string, at, nameStart int) (end int, name string, ok bool) {
	n := len(s)
	p := nameStart
	for p < n && !isHTMLSpace(s[p]) && s[p] != '/' && s[p] != '>' {
		p++
	}
	name = s[nameStart:p]
	for {
		for p < n && isHTMLSpace(s[p]) {
			p++
		}
		if p >= n {
			return 0, name, false
		}
		switch s[p] {
		case '>':
			return p + 1, name, true
		case '/':
			if p+1 < n && s[p+1] == '>' {
				return p + 2, name, true
			}
			p++
			continue
		}
		// Attribute name (a first "=" is part of the name).
		p++
		for p < n && !isHTMLSpace(s[p]) && s[p] != '/' && s[p] != '>' && s[p] != '=' {
			p++
		}
		for p < n && isHTMLSpace(s[p]) {
			p++
		}
		if p < n && s[p] == '=' {
			p++
			for p < n && isHTMLSpace(s[p]) {
				p++
			}
			if p >= n {
				return 0, name, false
			}
			if q := s[p]; q == '"' || q == '\'' {
				k := strings.IndexByte(s[p+1:], q)
				if k < 0 {
					return 0, name, false
				}
				p += k + 2
			} else {
				for p < n && !isHTMLSpace(s[p]) && s[p] != '>' {
					p++
				}
			}
		}
	}
}

// rawTextElement reports an element whose content a browser reads as text,
// not as markup.
func rawTextElement(name string) bool {
	switch strings.ToLower(name) {
	case "script", "style", "textarea", "title", "xmp", "iframe", "noembed", "noframes":
		return true
	}
	return false
}

// indexCloseFold returns the offset of the end tag "</name" in s (ASCII case
// folded, followed by a space, "/" or ">"), or -1.
func indexCloseFold(s, name string) int {
	for from := 0; ; {
		k := strings.Index(s[from:], "</")
		if k < 0 {
			return -1
		}
		at := from + k
		rest := s[at+2:]
		if hasPrefixFold(rest, name) {
			if e := len(name); e >= len(rest) || isHTMLSpace(rest[e]) || rest[e] == '/' || rest[e] == '>' {
				return at
			}
		}
		from = at + 2
	}
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && equalFoldASCII(s[:len(prefix)], prefix)
}

func isASCIILetter(b byte) bool { return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' }

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\f' || b == '\r'
}

// checkOpaque runs the checks on the content of host, which starts at raw
// offset textStart of the cursor's source. The findings are warnings; in
// Strict mode the first one is returned as an error.
func (c *cursor) checkOpaque(host, text string, textStart int) error {
	if !strings.Contains(text, "<") {
		return nil
	}
	for _, f := range scanOpaque(text, host) {
		span := Span{textStart + f.start, textStart + f.end}
		if c.st.strict {
			e := c.errAt(f.kind, span)
			e.Message = f.msg
			return e
		}
		c.warnMsg(f.kind, span, f.msg)
	}
	return nil
}
