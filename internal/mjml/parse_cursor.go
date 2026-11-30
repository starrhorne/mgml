package mjml

import (
	"strings"

	"github.com/starrhorne/mgml/internal/htmltok"
)

const (
	maxElementDepth = 64
	maxIncludeDepth = 8
)

// token is the cursor's token (MrmlToken). Only the nine kinds mrml accepts
// reach the parsers: ElementStart, Attribute, ElementEndOpen,
// ElementEndEmpty, ElementClose, Text, Comment, CondCommentStart,
// CondCommentEnd.
type token struct {
	kind      htmltok.Kind
	span      Span // raw span in the tokenized string
	prefix    string
	local     string
	localSpan Span
	value     Opt[string] // attribute value
	valueSpan Span
	text      string // Text content; Comment inner text; conditional marker
}

// qualifiedName is "prefix:local" or "local".
func (t token) qualifiedName() string {
	if t.prefix == "" {
		return t.local
	}
	return t.prefix + ":" + t.local
}

// isBlank reports Rust's text.trim().is_empty().
func isBlank(s string) bool { return trimRust(s) == "" }

// parseState is shared by all cursors of one Parse.
type parseState struct {
	loader   Loader
	warnings []Warning
}

// voidTracker is the B4 VoidCloseTracker.
type voidTracker struct {
	depth         int
	openVoids     int
	lastStartVoid bool
	fragment      bool
	afterRoot     bool
	// lastStart is the last element start.
	lastStart openElement
	// open holds the non-void elements that are open (opened with ">"),
	// innermost last. A close tag must name the innermost one (M1).
	open []openElement
}

// openElement is an element start: its qualified name and the raw span of
// "<name".
type openElement struct {
	name string
	span Span
}

type cursor struct {
	src          string
	tz           *htmltok.Tokenizer
	tracker      voidTracker
	buf          []token // LIFO pushback
	pos          int     // end of the last token read from the tokenizer
	origin       Origin
	offset       int // wrapper length of this include (0 for the root)
	elementDepth int // shared along the include chain; limit 64
	includeDepth int // limit 8
	st           *parseState
}

func newCursor(src string, st *parseState) *cursor {
	return &cursor{src: src, tz: htmltok.New(src), st: st}
}

// shift applies the wrapper correction (B2, D15) to a raw span.
func (c *cursor) shift(s Span) Span {
	s.Start -= c.offset
	if s.Start < 0 {
		s.Start = 0
	}
	s.End -= c.offset
	if s.End < 0 {
		s.End = 0
	}
	return s
}

func (c *cursor) warn(kind string, span Span) {
	c.st.warnings = append(c.st.warnings, Warning{Kind: kind, Origin: c.origin, Span: c.shift(span)})
}

func (c *cursor) errAt(kind string, span Span) *Error {
	s := c.shift(span)
	return &Error{Kind: kind, Origin: c.origin, Span: &s}
}

func (c *cursor) errNoSpan(kind string) *Error {
	return &Error{Kind: kind, Origin: c.origin}
}

func (c *cursor) eof() *Error { return c.errNoSpan(ErrUnexpectedEOF) }

func (c *cursor) unexpected(t token) *Error { return c.errAt(ErrUnexpectedToken, t.span) }

func (c *cursor) enterNested() error {
	c.elementDepth++
	if c.elementDepth > maxElementDepth {
		return c.errNoSpan(ErrDepthLimit)
	}
	return nil
}

func (c *cursor) leaveNested() { c.elementDepth-- }

// newChild creates the cursor of an included file. wrapped is the wrapped
// content and offset the length of the wrapper's start tag.
func (c *cursor) newChild(path, wrapped string, offset int) (*cursor, error) {
	depth := c.includeDepth + 1
	origin := Origin{Include: true, Path: path}
	if depth > maxIncludeDepth {
		return nil, &Error{Kind: ErrDepthLimit, Origin: origin}
	}
	if tooLarge(wrapped) {
		return nil, &Error{Kind: ErrSizeLimit, Origin: origin}
	}
	return &cursor{
		src:          wrapped,
		tz:           htmltok.New(wrapped),
		origin:       origin,
		offset:       offset,
		elementDepth: c.elementDepth,
		includeDepth: depth,
		st:           c.st,
	}, nil
}

// trackToken is the B4 tracker. skip reports a token to drop.
func (c *cursor) trackToken(t *htmltok.Token) (skip bool, err error) {
	st := &c.tracker
	if st.afterRoot {
		switch t.Kind {
		case htmltok.Comment, htmltok.CondCommentStart, htmltok.CondCommentEnd, htmltok.ProcessingInstruction:
			return false, nil
		case htmltok.Text:
			txt := c.src[t.Span.Start:t.Span.End]
			allSpace := true
			for i := 0; i < len(txt); i++ {
				switch txt[i] {
				case ' ', '\t', '\n', '\r':
				default:
					allSpace = false
				}
			}
			if allSpace {
				return true, nil
			}
		}
		return false, &Error{Kind: ErrSyntax, Origin: c.origin, Err: &htmltok.Error{Code: "UnknownToken", Pos: t.Span.Start}}
	}
	switch t.Kind {
	case htmltok.ElementStart:
		st.lastStartVoid = IsVoidElement(c.src[t.Local.Start:t.Local.End])
		st.lastStart = openElement{c.rawQualifiedName(t), Span{t.Span.Start, t.Span.End}}
	case htmltok.ElementEndOpen:
		st.depth++
		if st.lastStartVoid {
			st.openVoids++
		} else {
			st.open = append(st.open, st.lastStart)
		}
	case htmltok.ElementClose:
		local := c.src[t.Local.Start:t.Local.End]
		if !IsVoidElement(local) {
			// The close tag must name the innermost open element. Void
			// close tags keep the B4 rule and are not checked.
			if n := len(st.open); n > 0 {
				if c.rawQualifiedName(t) != st.open[n-1].name {
					if c.offset > 0 && t.Span.End == len(c.src) {
						// The close tag of the include wrapper: the
						// included file ends with an element open.
						return false, c.eof()
					}
					return false, c.errAt(ErrUnexpectedToken, Span{t.Span.Start, t.Span.End})
				}
				st.open = st.open[:n-1]
			}
		}
		if IsVoidElement(local) && st.openVoids == 0 {
			if !st.fragment {
				st.fragment = true
				c.tz = htmltok.NewFragment(c.src, t.Span.End)
			}
		} else {
			if IsVoidElement(local) {
				st.openVoids--
			}
			if st.depth > 0 {
				st.depth--
			}
			if st.fragment && st.depth == 0 {
				st.afterRoot = true
			}
		}
	}
	return false, nil
}

// rawQualifiedName is "prefix:local" or "local" of an element token.
func (c *cursor) rawQualifiedName(t *htmltok.Token) string {
	local := c.src[t.Local.Start:t.Local.End]
	if t.Prefix.Start == t.Prefix.End {
		return local
	}
	return c.src[t.Prefix.Start:t.Prefix.End] + ":" + local
}

// readNextToken: tokenizer, tracker, conversion, blank text filter.
func (c *cursor) readNextToken() (token, bool, error) {
	for {
		raw, ok, err := c.tz.Next()
		if err != nil {
			return token{}, false, &Error{Kind: ErrSyntax, Origin: c.origin, Err: err}
		}
		if !ok {
			return token{}, false, nil
		}
		c.pos = raw.Span.End
		skip, err := c.trackToken(&raw)
		if err != nil {
			return token{}, false, err
		}
		if skip {
			continue
		}
		t := token{kind: raw.Kind, span: Span{raw.Span.Start, raw.Span.End}}
		switch raw.Kind {
		case htmltok.ElementStart, htmltok.ElementClose:
			t.prefix = c.src[raw.Prefix.Start:raw.Prefix.End]
			t.local = c.src[raw.Local.Start:raw.Local.End]
			t.localSpan = Span{raw.Local.Start, raw.Local.End}
		case htmltok.Attribute:
			t.prefix = c.src[raw.Prefix.Start:raw.Prefix.End]
			t.local = c.src[raw.Local.Start:raw.Local.End]
			t.localSpan = Span{raw.Local.Start, raw.Local.End}
			if raw.HasValue {
				t.value = Some(c.src[raw.Value.Start:raw.Value.End])
				t.valueSpan = Span{raw.Value.Start, raw.Value.End}
			}
		case htmltok.Text:
			t.text = c.src[raw.Span.Start:raw.Span.End]
			if (strings.HasPrefix(t.text, "\n") || strings.HasPrefix(t.text, "\r")) && isBlank(t.text) {
				continue
			}
		case htmltok.Comment:
			t.text = c.src[raw.Text.Start:raw.Text.End]
		case htmltok.CondCommentStart, htmltok.CondCommentEnd:
			t.text = c.src[raw.Span.Start:raw.Span.End]
		case htmltok.ElementEndOpen, htmltok.ElementEndEmpty:
		default:
			// Declaration, PI, DOCTYPE, CDATA, entity: valid tokens mrml rejects.
			return token{}, false, c.errAt(ErrUnexpectedToken, t.span)
		}
		return t, true, nil
	}
}

// next is next_token: false at end of input.
func (c *cursor) next() (token, bool, error) {
	if n := len(c.buf); n > 0 {
		t := c.buf[n-1]
		c.buf = c.buf[:n-1]
		return t, true, nil
	}
	return c.readNextToken()
}

func (c *cursor) rewind(t token) { c.buf = append(c.buf, t) }

// assertNext: end of input is unexpected-eof.
func (c *cursor) assertNext() (token, error) {
	t, ok, err := c.next()
	if err != nil {
		return token{}, err
	}
	if !ok {
		return token{}, c.eof()
	}
	return t, nil
}

func (c *cursor) nextAttribute() (token, bool, error) {
	t, err := c.assertNext()
	if err != nil {
		return token{}, false, err
	}
	if t.kind == htmltok.Attribute {
		return t, true, nil
	}
	c.rewind(t)
	return token{}, false, nil
}

func (c *cursor) assertElementStart() (token, error) {
	t, err := c.assertNext()
	if err != nil {
		return token{}, err
	}
	if t.kind != htmltok.ElementStart {
		return token{}, c.unexpected(t)
	}
	return t, nil
}

func (c *cursor) assertElementEnd() (empty bool, err error) {
	t, err := c.assertNext()
	if err != nil {
		return false, err
	}
	switch t.kind {
	case htmltok.ElementEndOpen:
		return false, nil
	case htmltok.ElementEndEmpty:
		return true, nil
	}
	return false, c.unexpected(t)
}

// assertElementClose skips blank text and accepts a close tag. The tracker
// has already checked that the close tag names the open element (M1).
func (c *cursor) assertElementClose() error {
	for {
		t, err := c.assertNext()
		if err != nil {
			return err
		}
		switch {
		case t.kind == htmltok.ElementClose:
			return nil
		case t.kind == htmltok.Text && isBlank(t.text):
			continue
		}
		return c.unexpected(t)
	}
}

// readOpaque reads the content of an element as opaque text, as mjml does
// for its ending tags: everything up to the literal "</name" that is not
// followed by a name character. The tokenizer continues at that close tag.
// Call it right after the ">" of the start tag. No close tag is
// unexpected-eof.
func (c *cursor) readOpaque(name string) (string, error) {
	start := c.pos
	close := "</" + name
	for from := start; ; {
		i := strings.Index(c.src[from:], close)
		if i < 0 {
			return "", c.eof()
		}
		at := from + i
		if end := at + len(close); end < len(c.src) && isNameByte(c.src[end]) {
			from = end
			continue
		}
		c.tz = htmltok.NewFragment(c.src, at)
		c.tracker.fragment = true
		c.pos = at
		return c.src[start:at], nil
	}
}

// isNameByte reports a byte that can continue an element name
// (htmlparser's rule, with every non-ASCII byte allowed).
func isNameByte(b byte) bool {
	switch {
	case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9':
		return true
	case b == '-', b == '_', b == '.', b == ':', b >= 0x80:
		return true
	}
	return false
}

func (c *cursor) nextText() (token, bool, error) {
	t, err := c.assertNext()
	if err != nil {
		return token{}, false, err
	}
	if t.kind == htmltok.Text {
		return t, true, nil
	}
	c.rewind(t)
	return token{}, false, nil
}
