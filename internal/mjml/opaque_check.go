package mjml

import (
	"slices"
	"strings"
	"unicode/utf8"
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
	kind       string // WarnUncompiledElement or WarnBrokenHTML
	start, end int
	msg        string
}

// condOpen is an Outlook conditional comment that is open.
type condOpen struct {
	start, end int  // "<!--[if mso]>" or "<![if !mso]>"
	hidden     bool // Outlook-only content: "<!--[if mso]>" not followed by "<!-->"
}

// tableOpen is a <table> that is open; hidden is true when Outlook sees it
// alone (it is inside a hidden conditional comment).
type tableOpen struct {
	start, end int
	hidden     bool
}

// scanOpaque scans the content of the element host (for example "mj-text").
// The conditional comments of mj-raw may be split over several mj-raw (a
// ghost table, B19), so mj-raw is not checked for their balance.
func scanOpaque(s, host string) []opaqueFinding {
	var out []opaqueFinding
	var condBuf [4]condOpen
	conds := condBuf[:0]
	var tableBuf [4]tableOpen
	tables := tableBuf[:0]
	hiddenConds := 0 // open conditionals with Outlook-only content
	foreign := 0     // depth of svg and math, where "/>" closes an element
	n := len(s)
	in := func() string { return "<" + host + ">" } // only a finding needs it
	broken := func(start, end int, msg string) {
		out = append(out, opaqueFinding{WarnBrokenHTML, start, end, msg})
	}
	// closeCond handles a conditional comment end at [start, end).
	closeCond := func(start, end int) {
		if len(conds) > 0 {
			if conds[len(conds)-1].hidden {
				hiddenConds--
			}
			conds = conds[:len(conds)-1]
		} else if host != TagMjRaw {
			broken(start, end, s[start:end]+" in "+in()+" has no matching <!--[if ...]> before it in the same element; "+
				"open the conditional comment in "+in()+" too")
		}
	}
	done := func() []opaqueFinding {
		if host != TagMjRaw {
			for _, c := range conds {
				broken(c.start, c.end, s[c.start:c.end]+" in "+in()+" has no matching <![endif]--> in the same element; "+
					"close the conditional comment before </"+host+">")
			}
			for _, t := range tables {
				if t.hidden {
					broken(t.start, t.end, "<table> for Outlook in "+in()+" is not closed in the same element, so Outlook "+
						"keeps the table open; close it here, or put the split ghost table in mj-raw")
				}
			}
		}
		if len(out) > 1 {
			slices.SortStableFunc(out, func(a, b opaqueFinding) int { return a.start - b.start })
		}
		return out
	}
	for i := 0; i < n; {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			break
		}
		i += j
		rest := s[i:]
		switch {
		case len(rest) > 1 && isASCIILetter(rest[1]):
			end, name, selfClosing, ok := scanTag(s, i, i+1)
			if !ok {
				broken(i, i+1+len(name), malformedMsg(rest, in(), "a tag"))
				if isMjName(name) {
					out = append(out, uncompiledFinding(host, i, name))
				}
				return done()
			}
			switch {
			case isMjName(name):
				out = append(out, uncompiledFinding(host, i, name))
			case foldIn(name, "svg", "math"):
				if !selfClosing {
					foreign++
				}
			case foldIn(name, "table") && !selfClosing:
				tables = append(tables, tableOpen{i, i + 1 + len(name), hiddenConds > 0})
			case selfClosing && foreign == 0 && !strings.Contains(name, ":") && !isVoidName(name):
				broken(i, i+1+len(name), "<"+name+"/> in "+in()+" is not self-closing in HTML: "+
					"browsers ignore the slash and the element stays open; write <"+name+"></"+name+">")
			}
			i = end
			if rawTextElement(name) {
				at := indexCloseFold(s[i:], name)
				if at < 0 {
					return done()
				}
				i += at
			}
		case len(rest) > 1 && rest[1] == '/':
			if len(rest) > 2 && isASCIILetter(rest[2]) {
				end, name, _, ok := scanTag(s, i, i+2)
				if !ok {
					broken(i, i+2+len(name), malformedMsg(rest, in(), "an end tag"))
					return done()
				}
				switch {
				case foldIn(name, "svg", "math") && foreign > 0:
					foreign--
				case foldIn(name, "table") && len(tables) > 0:
					tables = tables[:len(tables)-1]
				case foldIn(name, "table") && hiddenConds > 0 && host != TagMjRaw:
					broken(i, i+2+len(name), "</table> for Outlook in "+in()+" closes no table that is open in the same element; "+
						"open it here, or put the split ghost table in mj-raw")
				}
				i = end
				continue
			}
			broken(i, i+2, malformedMsg(rest, in(), "an end tag"))
			k := strings.IndexByte(rest, '>')
			if k < 0 {
				return done()
			}
			i += k + 1
		case hasPrefixFold(rest, "<!--"):
			after := rest[4:]
			switch {
			case isCondOpen(after):
				// <!--[if mso]> ... <![endif]-->: the browser sees a comment,
				// Outlook sees the markup. Scan the markup.
				if !strings.Contains(after, "-->") {
					broken(i, i+4, unclosedMsg(in()))
					return done()
				}
				end := i + 4 + strings.Index(after, "]>") + 2
				c := condOpen{i, end, true}
				if strings.HasPrefix(s[end:], "<!-->") {
					end += 5 // downlevel-revealed: <!--[if !mso]><!-->
					c.hidden = false
				} else {
					hiddenConds++
				}
				conds = append(conds, c)
				i = end
			case hasPrefixFold(after, "<![endif]-->"):
				closeCond(i, i+4+len("<![endif]"))
				i += 4 + len("<![endif]-->")
			default:
				end, ok := skipPlainComment(s, i)
				if !ok {
					broken(i, i+4, unclosedMsg(in()))
					return done()
				}
				i = end
			}
		case hasPrefixFold(rest, "<![endif]-->"):
			closeCond(i, i+len("<![endif]"))
			i += len("<![endif]-->")
		case hasPrefixFold(rest, "<![endif]>"):
			closeCond(i, i+len("<![endif]"))
			i += len("<![endif]>")
		case hasPrefixFold(rest, "<![if") && strings.Contains(rest, "]>"):
			end := i + strings.Index(rest, "]>") + 2
			conds = append(conds, condOpen{i, end, false})
			i = end
		case hasPrefixFold(rest, "<![CDATA["):
			broken(i, i+len("<![CDATA["), "<![CDATA[ in "+in()+" is read as a comment by browsers, so its content is hidden; remove it")
			k := strings.IndexByte(rest, '>')
			if k < 0 {
				return done()
			}
			i += k + 1
		case len(rest) > 1 && rest[1] == '!':
			// A doctype is well formed. Any other "<!" is not a comment.
			k := strings.IndexByte(rest, '>')
			if !hasPrefixFold(rest, "<!doctype") || k < 0 {
				broken(i, i+2, malformedMsg(rest, in(), "a comment or a doctype"))
			}
			if k < 0 {
				return done()
			}
			i += k + 1
		default:
			i++
		}
	}
	return done()
}

func unclosedMsg(in string) string {
	return "<!-- in " + in + " is not closed; the rest of the email would be hidden. Close it with -->"
}

// malformedMsg is the message for a "<" that does not start a tag, comment or
// doctype; what is the thing it should have started.
func malformedMsg(rest, in, what string) string {
	return `"` + snippet(rest) + `" in ` + in + " is not " + what + "; browsers drop or hide it. " +
		"Write &lt; for a literal <"
}

// snippet is the start of s, up to 16 bytes and the end of the line.
func snippet(s string) string {
	if k := strings.IndexAny(s, "\r\n"); k >= 0 {
		s = s[:k]
	}
	if len(s) > 16 {
		s = s[:16]
		for len(s) > 0 && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
		s += "..."
	}
	return s
}

func uncompiledFinding(host string, at int, name string) opaqueFinding {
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

// skipPlainComment returns the offset after the comment that starts at i, or
// false when it is not closed.
func skipPlainComment(s string, i int) (end int, ok bool) {
	body := i + 4
	rest := s[body:]
	switch {
	case strings.HasPrefix(rest, ">"):
		return body + 1, true
	case strings.HasPrefix(rest, "->"):
		return body + 2, true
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
// of its name. It returns the offset after ">", the name as written, and
// whether the tag ends in "/>". ok is false when the text ends inside the
// tag.
func scanTag(s string, at, nameStart int) (end int, name string, selfClosing, ok bool) {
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
			return 0, name, false, false
		}
		switch s[p] {
		case '>':
			return p + 1, name, false, true
		case '/':
			if p+1 < n && s[p+1] == '>' {
				return p + 2, name, true, true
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
				return 0, name, false, false
			}
			if q := s[p]; q == '"' || q == '\'' {
				k := strings.IndexByte(s[p+1:], q)
				if k < 0 {
					return 0, name, false, false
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

// foldIn reports that name is one of the lowercase names, ASCII case folded.
func foldIn(name string, names ...string) bool {
	for _, x := range names {
		if equalFoldASCII(name, x) {
			return true
		}
	}
	return false
}

// isVoidName is IsVoidElement plus the obsolete void elements.
func isVoidName(name string) bool {
	return IsVoidElement(name) || foldIn(name, "basefont", "bgsound", "frame", "keygen")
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

// isMjName reports a tag name that starts with "mj-", ASCII case folded.
func isMjName(name string) bool {
	return len(name) >= 3 && (name[0] == 'm' || name[0] == 'M') && (name[1] == 'j' || name[1] == 'J') && name[2] == '-'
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
