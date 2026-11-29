package acceptance

import (
	"fmt"
	"slices"
	"strings"
)

// Structural comparison of rendered HTML, used only by cases whose manifest
// says {"compare": {"mode": "structural", "reason": "..."}}.
//
// It is deliberately stricter than mrml's own html-compare:
//   - token streams (doctype, start/end tags, comments, conditional-comment
//     markers, text) must match pairwise; element order is significant;
//   - attributes are order-insensitive; values are byte-equal except class
//     (compared as a set of tokens) and style (declarations normalised but
//     kept in order);
//   - text and <style>/<script> content compare after collapsing every run of
//     ASCII whitespace to one space (never removing it);
//   - comments and conditional-comment conditions compare exactly.

type tokKind int

const (
	tokDoctype tokKind = iota
	tokStart
	tokEnd
	tokComment
	tokText
	tokCondOpen  // <!--[if X]>  or  <!--[if X]><!-->
	tokCondClose // <![endif]-->  or  <!--<![endif]-->
)

var tokKindNames = [...]string{"doctype", "start tag", "end tag", "comment", "text", "conditional open", "conditional close"}

type htmlAttr struct {
	name, value string
	hasValue    bool
}

type htmlToken struct {
	kind        tokKind
	name        string // tag name
	attrs       []htmlAttr
	selfClosing bool
	text        string // text, comment body, doctype body, or condition
	revealed    bool   // downlevel-revealed conditional form (<!-->, <!--<!)
}

func (t htmlToken) String() string {
	s := tokKindNames[t.kind]
	switch t.kind {
	case tokStart:
		var b strings.Builder
		b.WriteString("<" + t.name)
		for _, a := range t.attrs {
			if a.hasValue {
				fmt.Fprintf(&b, " %s=%q", a.name, a.value)
			} else {
				b.WriteString(" " + a.name)
			}
		}
		if t.selfClosing {
			b.WriteString(" /")
		}
		b.WriteString(">")
		return s + " " + b.String()
	case tokEnd:
		return s + " </" + t.name + ">"
	case tokCondOpen, tokCondClose:
		if t.revealed {
			s += " (revealed)"
		}
		return fmt.Sprintf("%s %q", s, t.text)
	}
	return fmt.Sprintf("%s %q", s, truncate(t.text, 120))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// tokenizeHTML tokenizes machine-generated HTML.
func tokenizeHTML(s string) ([]htmlToken, error) {
	var toks []htmlToken
	i := 0
	textStart := 0
	flushText := func(end int) {
		if end > textStart {
			toks = append(toks, htmlToken{kind: tokText, text: s[textStart:end]})
		}
	}
	for i < len(s) {
		if s[i] != '<' {
			i++
			continue
		}
		rest := s[i:]
		switch {
		case strings.HasPrefix(rest, "<!--[if"):
			flushText(i)
			j := strings.Index(rest, "]>")
			if j < 0 {
				return nil, fmt.Errorf("unterminated conditional comment at byte %d", i)
			}
			t := htmlToken{kind: tokCondOpen, text: strings.TrimSpace(rest[len("<!--["):j])}
			i += j + 2
			if strings.HasPrefix(s[i:], "<!-->") {
				t.revealed = true
				i += len("<!-->")
			}
			toks = append(toks, t)
			textStart = i
		case strings.HasPrefix(rest, "<!--<![endif]-->"):
			flushText(i)
			toks = append(toks, htmlToken{kind: tokCondClose, text: "endif", revealed: true})
			i += len("<!--<![endif]-->")
			textStart = i
		case strings.HasPrefix(rest, "<![endif]-->"):
			flushText(i)
			toks = append(toks, htmlToken{kind: tokCondClose, text: "endif"})
			i += len("<![endif]-->")
			textStart = i
		case strings.HasPrefix(rest, "<!--"):
			flushText(i)
			j := strings.Index(rest[4:], "-->")
			if j < 0 {
				return nil, fmt.Errorf("unterminated comment at byte %d", i)
			}
			toks = append(toks, htmlToken{kind: tokComment, text: rest[4 : 4+j]})
			i += 4 + j + 3
			textStart = i
		case strings.HasPrefix(rest, "<!"):
			flushText(i)
			j := strings.IndexByte(rest, '>')
			if j < 0 {
				return nil, fmt.Errorf("unterminated declaration at byte %d", i)
			}
			toks = append(toks, htmlToken{kind: tokDoctype, text: rest[2:j]})
			i += j + 1
			textStart = i
		case strings.HasPrefix(rest, "</") && len(rest) > 2 && isTagNameStart(rest[2]):
			flushText(i)
			j := strings.IndexByte(rest, '>')
			if j < 0 {
				return nil, fmt.Errorf("unterminated end tag at byte %d", i)
			}
			toks = append(toks, htmlToken{kind: tokEnd, name: strings.TrimSpace(rest[2:j])})
			i += j + 1
			textStart = i
		case len(rest) > 1 && isTagNameStart(rest[1]):
			flushText(i)
			t, n, err := parseStartTag(rest)
			if err != nil {
				return nil, fmt.Errorf("at byte %d: %v", i, err)
			}
			toks = append(toks, t)
			i += n
			textStart = i
			if lname := strings.ToLower(t.name); !t.selfClosing && (lname == "style" || lname == "script") {
				end := strings.Index(strings.ToLower(s[i:]), "</"+lname)
				if end < 0 {
					return nil, fmt.Errorf("unterminated <%s> at byte %d", lname, i)
				}
				flushText(i + end)
				i += end
				textStart = i
			}
		default:
			i++ // a lone '<' is text
		}
	}
	flushText(len(s))
	return toks, nil
}

func isTagNameStart(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// parseStartTag parses "<name attrs... [/]>" at the start of s and returns
// the token and the number of bytes consumed.
func parseStartTag(s string) (htmlToken, int, error) {
	t := htmlToken{kind: tokStart}
	i := 1
	for i < len(s) && !isSpace(s[i]) && s[i] != '>' && s[i] != '/' {
		i++
	}
	t.name = s[1:i]
	for {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			return t, 0, fmt.Errorf("unterminated start tag <%s", t.name)
		}
		switch {
		case s[i] == '>':
			return t, i + 1, nil
		case strings.HasPrefix(s[i:], "/>"):
			t.selfClosing = true
			return t, i + 2, nil
		case s[i] == '/':
			i++
			continue
		}
		start := i
		for i < len(s) && !isSpace(s[i]) && s[i] != '>' && s[i] != '=' && !strings.HasPrefix(s[i:], "/>") {
			i++
		}
		a := htmlAttr{name: s[start:i]}
		j := i
		for j < len(s) && isSpace(s[j]) {
			j++
		}
		if j < len(s) && s[j] == '=' {
			j++
			for j < len(s) && isSpace(s[j]) {
				j++
			}
			if j >= len(s) {
				return t, 0, fmt.Errorf("unterminated attribute %s in <%s", a.name, t.name)
			}
			a.hasValue = true
			if q := s[j]; q == '"' || q == '\'' {
				k := strings.IndexByte(s[j+1:], q)
				if k < 0 {
					return t, 0, fmt.Errorf("unterminated attribute value %s in <%s", a.name, t.name)
				}
				a.value = s[j+1 : j+1+k]
				j += k + 2
			} else {
				k := j
				for k < len(s) && !isSpace(s[k]) && s[k] != '>' {
					k++
				}
				a.value = s[j:k]
				j = k
			}
			i = j
		}
		t.attrs = append(t.attrs, a)
	}
}

// collapseSpace replaces every run of ASCII whitespace with one space.
func collapseSpace(s string) string {
	var b strings.Builder
	inSpace := false
	for i := 0; i < len(s); i++ {
		if isSpace(s[i]) {
			if !inSpace {
				b.WriteByte(' ')
			}
			inSpace = true
			continue
		}
		inSpace = false
		b.WriteByte(s[i])
	}
	return b.String()
}

func normalizeClass(v string) string {
	f := strings.Fields(v)
	slices.Sort(f)
	return strings.Join(slices.Compact(f), " ")
}

func normalizeStyle(v string) string {
	var decls []string
	for _, d := range strings.Split(v, ";") {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if k, val, ok := strings.Cut(d, ":"); ok {
			d = strings.TrimSpace(k) + ":" + strings.TrimSpace(val)
		}
		decls = append(decls, d)
	}
	return strings.Join(decls, ";")
}

func normalizeAttrValue(name, v string) string {
	switch strings.ToLower(name) {
	case "class":
		return normalizeClass(v)
	case "style":
		return normalizeStyle(v)
	}
	return v
}

func compareAttrs(want, got []htmlAttr) error {
	index := func(as []htmlAttr) (map[string]htmlAttr, bool) {
		m := make(map[string]htmlAttr, len(as))
		for _, a := range as {
			if _, dup := m[a.name]; dup {
				return nil, false
			}
			m[a.name] = a
		}
		return m, true
	}
	wm, ok1 := index(want)
	gm, ok2 := index(got)
	if !ok1 || !ok2 {
		// Duplicate attribute names: compare as ordered lists.
		if len(want) != len(got) {
			return fmt.Errorf("attribute count differs")
		}
		for i := range want {
			if want[i].name != got[i].name || normalizeAttrValue(want[i].name, want[i].value) != normalizeAttrValue(got[i].name, got[i].value) || want[i].hasValue != got[i].hasValue {
				return fmt.Errorf("attribute %d differs", i)
			}
		}
		return nil
	}
	for _, a := range want {
		g, ok := gm[a.name]
		if !ok {
			return fmt.Errorf("attribute %q missing", a.name)
		}
		if a.hasValue != g.hasValue || normalizeAttrValue(a.name, a.value) != normalizeAttrValue(g.name, g.value) {
			return fmt.Errorf("attribute %q: want %q, got %q", a.name, a.value, g.value)
		}
	}
	for _, a := range got {
		if _, ok := wm[a.name]; !ok {
			return fmt.Errorf("unexpected attribute %q", a.name)
		}
	}
	return nil
}

func tokensEqual(w, g htmlToken) error {
	if w.kind != g.kind {
		return fmt.Errorf("token kind differs")
	}
	switch w.kind {
	case tokStart:
		if w.name != g.name || w.selfClosing != g.selfClosing {
			return fmt.Errorf("tag differs")
		}
		return compareAttrs(w.attrs, g.attrs)
	case tokEnd:
		if w.name != g.name {
			return fmt.Errorf("tag differs")
		}
	case tokText:
		if collapseSpace(w.text) != collapseSpace(g.text) {
			return fmt.Errorf("text differs")
		}
	case tokCondOpen, tokCondClose:
		if w.text != g.text || w.revealed != g.revealed {
			return fmt.Errorf("condition differs")
		}
	default:
		if w.text != g.text {
			return fmt.Errorf("content differs")
		}
	}
	return nil
}

// structuralEqual returns nil when got is structurally equal to want.
func structuralEqual(want, got string) error {
	wt, err := tokenizeHTML(want)
	if err != nil {
		return fmt.Errorf("tokenizing golden: %v", err)
	}
	gt, err := tokenizeHTML(got)
	if err != nil {
		return fmt.Errorf("tokenizing output: %v", err)
	}
	for i := 0; i < len(wt) && i < len(gt); i++ {
		if err := tokensEqual(wt[i], gt[i]); err != nil {
			return fmt.Errorf("token %d: %v\n  want: %s\n  got:  %s", i, err, wt[i], gt[i])
		}
	}
	switch {
	case len(wt) > len(gt):
		return fmt.Errorf("output ends early at token %d; want %s", len(gt), wt[len(gt)])
	case len(gt) > len(wt):
		return fmt.Errorf("output has extra token %d: %s", len(wt), gt[len(wt)])
	}
	return nil
}
