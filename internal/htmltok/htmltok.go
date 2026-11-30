// Package htmltok is a port of the htmlparser 0.2.1 tokenizer used by mrml.
//
// It produces the same token sequence, the same byte spans and fails in the
// same situations as the Rust crate. Where the Rust crate would panic
// (malformed conditional comments), an Error is returned instead.
package htmltok

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Span is a half-open range of byte offsets into the tokenized string.
type Span struct{ Start, End int }

// Kind is the kind of a token.
type Kind uint8

const (
	ElementStart          Kind = iota // Span "<name" incl. "<" and prefix; Prefix, Local set
	Attribute                         // Span name..closing quote (name only if valueless); Prefix, Local, Value, HasValue
	ElementEndOpen                    // ">"
	ElementEndEmpty                   // "/>"
	ElementClose                      // "</name   >"; Prefix, Local set
	Text                              // Span = the text run up to the next "<"
	Comment                           // Span whole comment; Text = between "<!--" and "-->"
	CondCommentStart                  // Span = the opening marker only
	CondCommentEnd                    // Span = the closing marker only
	Declaration                       // the kinds below are valid tokens that mrml rejects (unexpected-token)
	ProcessingInstruction
	Doctype // EmptyDtd or DtdStart
	DtdEnd
	EntityDecl
	Cdata
)

var kindNames = [...]string{"ElementStart", "Attribute", "ElementEndOpen", "ElementEndEmpty", "ElementClose", "Text", "Comment", "CondCommentStart", "CondCommentEnd", "Declaration", "ProcessingInstruction", "Doctype", "DtdEnd", "EntityDecl", "Cdata"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return fmt.Sprintf("Kind(%d)", k)
}

// Token is one token. Spans are absolute offsets into the tokenized string.
type Token struct {
	Kind     Kind
	Span     Span
	Prefix   Span // empty span when there is no prefix
	Local    Span
	Value    Span // attribute value, between the quotes
	HasValue bool
	Text     Span // Comment: inner text

	dtdStart bool // internal: Doctype token was a DtdStart
}

// Error is a tokenizer error. mrml maps every one to the "syntax" kind.
type Error struct {
	Code  string // InvalidElement, InvalidAttribute, UnknownToken, ...
	Cause string // the stream-level cause, if any
	Pos   int    // byte offset where the error was detected
}

func (e *Error) Error() string {
	if e.Cause != "" {
		return fmt.Sprintf("%s at %d: %s", e.Code, e.Pos, e.Cause)
	}
	return fmt.Sprintf("%s at %d", e.Code, e.Pos)
}

type state uint8

const (
	stDeclaration state = iota
	stAfterDeclaration
	stDtd
	stAfterDtd
	stElements
	stAttributes
	stAfterElements
	stEnd
)

// Tokenizer is the htmlparser tokenizer.
type Tokenizer struct {
	s        stream
	state    state
	depth    int
	fragment bool
}

// New returns a tokenizer over src. A leading UTF-8 BOM is skipped; offsets
// stay absolute.
func New(src string) *Tokenizer {
	t := &Tokenizer{s: stream{text: src, pos: 0, end: len(src)}, state: stDeclaration}
	if strings.HasPrefix(src, "\xEF\xBB\xBF") {
		t.s.pos = 3
	}
	return t
}

// NewFragment returns a fragment-mode tokenizer over src[start:] (state
// Elements, depth 0, never moving to the after-root state).
func NewFragment(src string, start int) *Tokenizer {
	return &Tokenizer{s: stream{text: src, pos: start, end: len(src)}, state: stElements, fragment: true}
}

// Next returns the next token. ok is false and err nil at the end of input.
// After an error the tokenizer is at the end.
func (t *Tokenizer) Next() (tok Token, ok bool, err error) {
	for !t.s.atEnd() && t.state != stEnd {
		var got bool
		tok, got, err = t.parseNext()
		if err != nil {
			t.s.pos = t.s.end
			t.state = stEnd
			return Token{}, false, err
		}
		if got {
			return tok, true, nil
		}
	}
	return Token{}, false, nil
}

func isConditionalComment(s *stream) bool {
	return s.startsWith("<!--[if") || s.startsWith("<![if") || s.startsWith("<![endif") || s.startsWith("<!--<![endif")
}

func (t *Tokenizer) parseNext() (Token, bool, error) {
	s := &t.s
	if s.atEnd() {
		return Token{}, false, nil
	}
	start := s.pos
	switch t.state {
	case stDeclaration:
		t.state = stAfterDeclaration
		if s.startsWith("<?xml ") {
			return wrap(s, start, "InvalidDeclaration", parseDeclaration)
		}
		return Token{}, false, nil
	case stAfterDeclaration:
		switch {
		case s.startsWith("<!DOCTYPE") || s.startsWith("<!doctype"):
			tok, ok, err := wrap(s, start, "InvalidDoctype", parseDoctype)
			if err == nil {
				if tok.dtdStart {
					t.state = stDtd
				} else {
					t.state = stAfterDtd
				}
			}
			tok.dtdStart = false
			return tok, ok, err
		case isConditionalComment(s):
			return wrapCond(s, start)
		case s.startsWith("<!--"):
			return wrap(s, start, "InvalidComment", parseComment)
		case s.startsWith("<?"):
			if s.startsWith("<?xml ") {
				return unknown(s)
			}
			return wrap(s, start, "InvalidPI", parsePI)
		case s.startsWithSpace():
			s.skipSpaces()
			return Token{}, false, nil
		default:
			t.state = stAfterDtd
			return Token{}, false, nil
		}
	case stDtd:
		switch {
		case s.startsWith("<!ENTITY"):
			return wrap(s, start, "InvalidEntity", parseEntityDecl)
		case s.startsWith("<!--"):
			return wrap(s, start, "InvalidComment", parseComment)
		case s.startsWith("<?"):
			if s.startsWith("<?xml ") {
				return unknown(s)
			}
			return wrap(s, start, "InvalidPI", parsePI)
		case s.startsWith("]"):
			s.advance(1)
			s.skipSpaces()
			c, err := s.currByte()
			if err != nil {
				return Token{}, false, &Error{Code: "InvalidDoctype", Cause: err.Error(), Pos: start}
			}
			if c == '>' {
				t.state = stAfterDtd
				s.advance(1)
				return Token{Kind: DtdEnd, Span: Span{start, s.pos}}, true, nil
			}
			return Token{}, false, &Error{Code: "InvalidDoctype", Cause: "invalid char", Pos: start}
		case s.startsWithSpace():
			s.skipSpaces()
			return Token{}, false, nil
		case s.startsWith("<!ELEMENT") || s.startsWith("<!ATTLIST") || s.startsWith("<!NOTATION"):
			for !s.atEnd() && s.currByteUnchecked() != '>' {
				s.advance(1)
			}
			if err := s.consumeByte('>'); err != nil {
				return Token{}, false, &Error{Code: "UnknownToken", Pos: start}
			}
			return Token{}, false, nil
		default:
			return unknown(s)
		}
	case stAfterDtd:
		switch {
		case isConditionalComment(s):
			return wrapCond(s, start)
		case s.startsWith("<!--"):
			return wrap(s, start, "InvalidComment", parseComment)
		case s.startsWith("<?"):
			if s.startsWith("<?xml ") {
				return unknown(s)
			}
			return wrap(s, start, "InvalidPI", parsePI)
		case s.startsWith("<!"):
			return unknown(s)
		case s.startsWith("<"):
			t.state = stAttributes
			return wrap(s, start, "InvalidElement", parseElementStart)
		case s.startsWithSpace():
			s.skipSpaces()
			return Token{}, false, nil
		default:
			return unknown(s)
		}
	case stElements:
		c := s.currByteUnchecked()
		if c != '<' {
			return wrap(s, start, "InvalidCharData", parseText)
		}
		nb, err := s.nextByte()
		if err != nil {
			return unknown(s)
		}
		switch nb {
		case '!':
			switch {
			case isConditionalComment(s):
				return wrapCond(s, start)
			case s.startsWith("<!--"):
				return wrap(s, start, "InvalidComment", parseComment)
			case s.startsWith("<![CDATA["):
				return wrap(s, start, "InvalidCdata", parseCdata)
			default:
				return unknown(s)
			}
		case '?':
			if !s.startsWith("<?xml ") {
				return wrap(s, start, "InvalidPI", parsePI)
			}
			return unknown(s)
		case '/':
			if t.depth > 0 {
				t.depth--
			}
			if t.depth == 0 && !t.fragment {
				t.state = stAfterElements
			} else {
				t.state = stElements
			}
			return wrap(s, start, "InvalidElement", parseCloseElement)
		default:
			t.state = stAttributes
			return wrap(s, start, "InvalidElement", parseElementStart)
		}
	case stAttributes:
		tok, err := parseAttribute(s)
		if err != nil {
			return Token{}, false, &Error{Code: "InvalidAttribute", Cause: err.Error(), Pos: start}
		}
		if tok.Kind == ElementEndOpen || tok.Kind == ElementEndEmpty {
			if tok.Kind == ElementEndOpen {
				t.depth++
			}
			if t.depth == 0 && !t.fragment {
				t.state = stAfterElements
			} else {
				t.state = stElements
			}
		}
		return tok, true, nil
	case stAfterElements:
		switch {
		case isConditionalComment(s):
			return wrapCond(s, start)
		case s.startsWith("<!--"):
			return wrap(s, start, "InvalidComment", parseComment)
		case s.startsWith("<?"):
			if s.startsWith("<?xml ") {
				return unknown(s)
			}
			return wrap(s, start, "InvalidPI", parsePI)
		case s.startsWithSpace():
			s.skipSpaces()
			return Token{}, false, nil
		default:
			return unknown(s)
		}
	}
	return Token{}, false, nil
}

func unknown(s *stream) (Token, bool, error) {
	return Token{}, false, &Error{Code: "UnknownToken", Pos: s.pos}
}

func wrap(s *stream, start int, code string, f func(*stream) (Token, error)) (Token, bool, error) {
	tok, err := f(s)
	if err != nil {
		return Token{}, false, &Error{Code: code, Cause: err.Error(), Pos: start}
	}
	return tok, true, nil
}

func wrapCond(s *stream, start int) (Token, bool, error) {
	return wrap(s, start, "InvalidConditionalComment", parseConditionalComment)
}

// streamError is a stream-level failure (StreamError in Rust).
type streamError string

func (e streamError) Error() string { return string(e) }

const (
	errEOF          streamError = "unexpected end of stream"
	errInvalidName  streamError = "invalid name"
	errNonXMLChar   streamError = "non-XML character"
	errInvalidChar  streamError = "invalid character"
	errInvalidStr   streamError = "invalid string"
	errInvalidSpace streamError = "invalid space"
	errInvalidQuote streamError = "invalid quote"
	errCommentData  streamError = "'--' is not allowed in comments"
	errCommentEnd   streamError = "comment cannot end with '-'"
	errCharData     streamError = "']]>' is not allowed inside a character data"
	errExternalID   streamError = "invalid ExternalID"
	errCondComment  streamError = "malformed conditional comment"
)

// XMLDecl ::= '<?xml' VersionInfo EncodingDecl? SDDecl? S? '?>'
func parseDeclaration(s *stream) (Token, error) {
	consumeSpaces := func() error {
		if s.startsWithSpace() {
			s.skipSpaces()
		} else if !s.startsWith("?>") && !s.atEnd() {
			return errInvalidSpace
		}
		return nil
	}
	start := s.pos
	s.advance(6)
	// VersionInfo
	s.skipSpaces()
	if err := s.skipString("version"); err != nil {
		return Token{}, err
	}
	if err := s.consumeEq(); err != nil {
		return Token{}, err
	}
	q, err := s.consumeQuote()
	if err != nil {
		return Token{}, err
	}
	if err := s.skipString("1."); err != nil {
		return Token{}, err
	}
	for !s.atEnd() && isDigit(s.currByteUnchecked()) {
		s.advance(1)
	}
	if err := s.consumeByte(q); err != nil {
		return Token{}, err
	}
	if err := consumeSpaces(); err != nil {
		return Token{}, err
	}
	// EncodingDecl
	if s.startsWith("encoding") {
		s.advance(8)
		if err := s.consumeEq(); err != nil {
			return Token{}, err
		}
		q, err := s.consumeQuote()
		if err != nil {
			return Token{}, err
		}
		for !s.atEnd() {
			c := s.currByteUnchecked()
			if isLetter(c) || isDigit(c) || c == '.' || c == '-' || c == '_' {
				s.advance(1)
			} else {
				break
			}
		}
		if err := s.consumeByte(q); err != nil {
			return Token{}, err
		}
		if err := consumeSpaces(); err != nil {
			return Token{}, err
		}
	}
	// SDDecl
	if s.startsWith("standalone") {
		s.advance(10)
		if err := s.consumeEq(); err != nil {
			return Token{}, err
		}
		q, err := s.consumeQuote()
		if err != nil {
			return Token{}, err
		}
		vs := s.pos
		if err := s.consumeName(); err != nil {
			return Token{}, err
		}
		v := s.text[vs:s.pos]
		if v != "yes" && v != "no" {
			return Token{}, errInvalidStr
		}
		if err := s.consumeByte(q); err != nil {
			return Token{}, err
		}
	}
	s.skipSpaces()
	if err := s.skipString("?>"); err != nil {
		return Token{}, err
	}
	return Token{Kind: Declaration, Span: Span{start, s.pos}}, nil
}

func parseConditionalComment(s *stream) (Token, error) {
	start := s.pos
	isStart := false
	switch {
	case s.startsWith("<!--[if"):
		s.advance(5)
		isStart = true
	case s.startsWith("<![if"):
		s.advance(3)
		isStart = true
	case s.startsWith("<![endif]"):
		s.advance(3)
	case s.startsWith("<!--<![endif"):
		s.advance(7)
	default:
		// Rust panics here.
		return Token{}, errCondComment
	}
	if err := s.skipChars(func(c rune) bool { return c != ']' }); err != nil {
		return Token{}, err
	}
	if s.atEnd() {
		// Rust panics (slice out of range) here.
		return Token{}, errCondComment
	}
	s.advance(1)
	switch {
	case s.startsWith(">-->"):
		s.advance(4)
	case s.startsWith("><!-->"):
		s.advance(6)
	case s.startsWith("-->"):
		s.advance(3)
	case s.startsWith(">"):
		s.advance(1)
	default:
		return Token{}, errCondComment
	}
	k := CondCommentEnd
	if isStart {
		k = CondCommentStart
	}
	return Token{Kind: k, Span: Span{start, s.pos}}, nil
}

// '<!--' ((Char - '-') | ('-' (Char - '-')))* '-->'
func parseComment(s *stream) (Token, error) {
	start := s.pos
	s.advance(4)
	ts := s.pos
	if err := s.skipChars(func(c rune) bool { return !(c == '-' && s.startsWith("-->")) }); err != nil {
		return Token{}, err
	}
	te := s.pos
	if err := s.skipString("-->"); err != nil {
		return Token{}, err
	}
	text := s.text[ts:te]
	if strings.Contains(text, "--") {
		return Token{}, errCommentData
	}
	if strings.HasSuffix(text, "-") {
		return Token{}, errCommentEnd
	}
	return Token{Kind: Comment, Span: Span{start, s.pos}, Text: Span{ts, te}}, nil
}

// PI ::= '<?' PITarget (S (Char* - (Char* '?>' Char*)))? '?>'
func parsePI(s *stream) (Token, error) {
	start := s.pos
	s.advance(2)
	if err := s.consumeName(); err != nil {
		return Token{}, err
	}
	s.skipSpaces()
	if err := s.skipChars(func(c rune) bool { return !(c == '?' && s.startsWith("?>")) }); err != nil {
		return Token{}, err
	}
	if err := s.skipString("?>"); err != nil {
		return Token{}, err
	}
	return Token{Kind: ProcessingInstruction, Span: Span{start, s.pos}}, nil
}

// doctypedecl ::= '<!DOCTYPE' S Name (S ExternalID)? S? ('[' intSubset ']' S?)? '>'
func parseDoctype(s *stream) (Token, error) {
	start := s.pos
	s.advance(9)
	if err := s.consumeSpaces(); err != nil {
		return Token{}, err
	}
	if err := s.consumeName(); err != nil {
		return Token{}, err
	}
	s.skipSpaces()
	if _, err := parseExternalID(s); err != nil {
		return Token{}, err
	}
	s.skipSpaces()
	c, err := s.currByte()
	if err != nil {
		return Token{}, err
	}
	if c != '[' && c != '>' {
		return Token{}, errInvalidChar
	}
	s.advance(1)
	return Token{Kind: Doctype, Span: Span{start, s.pos}, dtdStart: c == '['}, nil
}

// ExternalID ::= 'SYSTEM' S SystemLiteral | 'PUBLIC' S PubidLiteral S SystemLiteral
func parseExternalID(s *stream) (bool, error) {
	if !(s.startsWith("SYSTEM") || s.startsWith("PUBLIC")) {
		return false, nil
	}
	system := s.startsWith("SYSTEM")
	s.advance(6)
	lit := func() error {
		if err := s.consumeSpaces(); err != nil {
			return err
		}
		q, err := s.consumeQuote()
		if err != nil {
			return err
		}
		for !s.atEnd() && s.currByteUnchecked() != q {
			s.advance(1)
		}
		return s.consumeByte(q)
	}
	if err := lit(); err != nil {
		return false, err
	}
	if !system {
		if err := lit(); err != nil {
			return false, err
		}
	}
	return true, nil
}

func parseEntityDecl(s *stream) (Token, error) {
	start := s.pos
	s.advance(8)
	if err := s.consumeSpaces(); err != nil {
		return Token{}, err
	}
	isGE := true
	if !s.atEnd() && s.currByteUnchecked() == '%' {
		s.advance(1)
		if err := s.consumeSpaces(); err != nil {
			return Token{}, err
		}
		isGE = false
	}
	if err := s.consumeName(); err != nil {
		return Token{}, err
	}
	if err := s.consumeSpaces(); err != nil {
		return Token{}, err
	}
	c, err := s.currByte()
	if err != nil {
		return Token{}, err
	}
	switch c {
	case '"', '\'':
		q, _ := s.consumeQuote()
		for !s.atEnd() && s.currByteUnchecked() != q {
			s.advance(1)
		}
		if err := s.consumeByte(q); err != nil {
			return Token{}, err
		}
	case 'S', 'P':
		ok, err := parseExternalID(s)
		if err != nil {
			return Token{}, err
		}
		if !ok {
			return Token{}, errExternalID
		}
		if isGE {
			s.skipSpaces()
			if s.startsWith("NDATA") {
				s.advance(5)
				if err := s.consumeSpaces(); err != nil {
					return Token{}, err
				}
				if err := s.skipName(); err != nil {
					return Token{}, err
				}
			}
		}
	default:
		return Token{}, errInvalidChar
	}
	s.skipSpaces()
	if err := s.consumeByte('>'); err != nil {
		return Token{}, err
	}
	return Token{Kind: EntityDecl, Span: Span{start, s.pos}}, nil
}

func parseCdata(s *stream) (Token, error) {
	start := s.pos
	s.advance(9)
	ts := s.pos
	if err := s.skipChars(func(c rune) bool { return !(c == ']' && s.startsWith("]]>")) }); err != nil {
		return Token{}, err
	}
	te := s.pos
	if err := s.skipString("]]>"); err != nil {
		return Token{}, err
	}
	return Token{Kind: Cdata, Span: Span{start, s.pos}, Text: Span{ts, te}}, nil
}

// '<' Name
func parseElementStart(s *stream) (Token, error) {
	start := s.pos
	s.advance(1)
	prefix, local, err := s.consumeQName()
	if err != nil {
		return Token{}, err
	}
	return Token{Kind: ElementStart, Span: Span{start, s.pos}, Prefix: prefix, Local: local}, nil
}

// '</' Name S? '>'
func parseCloseElement(s *stream) (Token, error) {
	start := s.pos
	s.advance(2)
	prefix, local, err := s.consumeQName()
	if err != nil {
		return Token{}, err
	}
	s.skipSpaces()
	if err := s.consumeByte('>'); err != nil {
		return Token{}, err
	}
	return Token{Kind: ElementClose, Span: Span{start, s.pos}, Prefix: prefix, Local: local}, nil
}

func parseAttribute(s *stream) (Token, error) {
	hasSpace := s.startsWithSpace()
	s.skipSpaces()
	if !s.atEnd() {
		start := s.pos
		switch s.currByteUnchecked() {
		case '/':
			s.advance(1)
			if err := s.consumeByte('>'); err != nil {
				return Token{}, err
			}
			return Token{Kind: ElementEndEmpty, Span: Span{start, s.pos}}, nil
		case '>':
			s.advance(1)
			return Token{Kind: ElementEndOpen, Span: Span{start, s.pos}}, nil
		}
	}
	if !hasSpace {
		if !s.atEnd() {
			return Token{}, errInvalidSpace
		}
		return Token{}, errEOF
	}
	start := s.pos
	prefix, local, err := s.consumeQName()
	if err != nil {
		return Token{}, err
	}
	tok := Token{Kind: Attribute, Prefix: prefix, Local: local}
	if s.tryConsumeEq() {
		q, err := s.consumeQuote()
		if err != nil {
			return Token{}, err
		}
		vs := s.pos
		qr := rune(q)
		if err := s.skipChars(func(c rune) bool { return c != qr }); err != nil {
			return Token{}, err
		}
		ve := s.pos
		if err := s.consumeByte(q); err != nil {
			return Token{}, err
		}
		tok.Value = Span{vs, ve}
		tok.HasValue = true
	}
	tok.Span = Span{start, s.pos}
	return tok, nil
}

func parseText(s *stream) (Token, error) {
	ts := s.pos
	if err := s.skipChars(func(c rune) bool { return c != '<' }); err != nil {
		return Token{}, err
	}
	text := s.text[ts:s.pos]
	if p := strings.IndexByte(text, '>'); p >= 0 {
		q := p - 2
		if q < 0 {
			q = 0
		}
		if strings.HasPrefix(text[q:], "]]>") {
			return Token{}, errCharData
		}
	}
	return Token{Kind: Text, Span: Span{ts, s.pos}}, nil
}

// ---- stream ----

type stream struct {
	text     string
	pos, end int
}

func (s *stream) atEnd() bool { return s.pos >= s.end }

func (s *stream) currByte() (byte, error) {
	if s.atEnd() {
		return 0, errEOF
	}
	return s.text[s.pos], nil
}

func (s *stream) currByteUnchecked() byte { return s.text[s.pos] }

func (s *stream) nextByte() (byte, error) {
	if s.pos+1 >= s.end {
		return 0, errEOF
	}
	return s.text[s.pos+1], nil
}

func (s *stream) advance(n int) { s.pos += n }

func (s *stream) startsWith(p string) bool { return strings.HasPrefix(s.text[s.pos:s.end], p) }

func (s *stream) consumeByte(c byte) error {
	cur, err := s.currByte()
	if err != nil {
		return err
	}
	if cur != c {
		return errInvalidChar
	}
	s.advance(1)
	return nil
}

func (s *stream) skipString(p string) error {
	if !s.startsWith(p) {
		return errInvalidStr
	}
	s.advance(len(p))
	return nil
}

// skipChars advances while f holds; every char must be an XML char.
func (s *stream) skipChars(f func(rune) bool) error {
	for s.pos < s.end {
		c, w := utf8.DecodeRuneInString(s.text[s.pos:s.end])
		if c == utf8.RuneError && w <= 1 {
			return errNonXMLChar
		}
		if !isXMLChar(c) {
			return errNonXMLChar
		}
		if !f(c) {
			break
		}
		s.advance(w)
	}
	return nil
}

func (s *stream) skipSpaces() {
	for !s.atEnd() && isXMLSpace(s.currByteUnchecked()) {
		s.advance(1)
	}
}

func (s *stream) startsWithSpace() bool { return !s.atEnd() && isXMLSpace(s.currByteUnchecked()) }

func (s *stream) consumeSpaces() error {
	if s.atEnd() {
		return errEOF
	}
	if !s.startsWithSpace() {
		return errInvalidSpace
	}
	s.skipSpaces()
	return nil
}

func (s *stream) consumeName() error {
	start := s.pos
	if err := s.skipName(); err != nil {
		return err
	}
	if s.pos == start {
		return errInvalidName
	}
	return nil
}

func (s *stream) skipName() error {
	first := true
	for s.pos < s.end {
		c, w := utf8.DecodeRuneInString(s.text[s.pos:s.end])
		if c == utf8.RuneError && w <= 1 {
			if first {
				return errInvalidName
			}
			break
		}
		if first {
			if !isNameStart(c) {
				return errInvalidName
			}
			first = false
		} else if !isNameChar(c) {
			break
		}
		s.advance(w)
	}
	return nil
}

func (s *stream) consumeQName() (prefix, local Span, err error) {
	start := s.pos
	splitter := -1
	for !s.atEnd() {
		b := s.currByteUnchecked()
		if b < 128 {
			if b == ':' {
				if splitter < 0 {
					splitter = s.pos
					s.advance(1)
				} else {
					return Span{}, Span{}, errInvalidName
				}
			} else if isNameByte(b) {
				s.advance(1)
			} else {
				break
			}
		} else {
			c, w := utf8.DecodeRuneInString(s.text[s.pos:s.end])
			if (c == utf8.RuneError && w <= 1) || !isNameChar(c) {
				break
			}
			s.advance(w)
		}
	}
	if splitter >= 0 {
		prefix = Span{start, splitter}
		local = Span{splitter + 1, s.pos}
	} else {
		prefix = Span{start, start}
		local = Span{start, s.pos}
	}
	if prefix.End > prefix.Start {
		c, _ := utf8.DecodeRuneInString(s.text[prefix.Start:prefix.End])
		if !isNameStart(c) {
			return Span{}, Span{}, errInvalidName
		}
	}
	if local.End > local.Start {
		c, _ := utf8.DecodeRuneInString(s.text[local.Start:local.End])
		if !isNameStart(c) {
			return Span{}, Span{}, errInvalidName
		}
	} else {
		return Span{}, Span{}, errInvalidName
	}
	return prefix, local, nil
}

func (s *stream) consumeEq() error {
	s.skipSpaces()
	if err := s.consumeByte('='); err != nil {
		return err
	}
	s.skipSpaces()
	return nil
}

func (s *stream) tryConsumeEq() bool {
	p := s.pos
	for p < s.end && isXMLSpace(s.text[p]) {
		p++
	}
	if p < s.end && s.text[p] == '=' {
		p++
		for p < s.end && isXMLSpace(s.text[p]) {
			p++
		}
		s.pos = p
		return true
	}
	return false
}

func (s *stream) consumeQuote() (byte, error) {
	c, err := s.currByte()
	if err != nil {
		return 0, err
	}
	if c == '\'' || c == '"' {
		s.advance(1)
		return c, nil
	}
	return 0, errInvalidQuote
}

// ---- character classes (xmlchar.rs) ----

func isXMLSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }
func isDigit(b byte) bool    { return b >= '0' && b <= '9' }
func isLetter(b byte) bool   { return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') }

func isNameByte(b byte) bool {
	return isLetter(b) || isDigit(b) || b == ':' || b == '_' || b == '-' || b == '.'
}

func isXMLChar(c rune) bool {
	if c < 0x20 {
		return c == ' ' || c == '\t' || c == '\n' || c == '\r'
	}
	return c != 0xFFFF && c != 0xFFFE
}

func isNameStart(c rune) bool {
	if c <= 128 {
		b := byte(c)
		return isLetter(b) || b == ':' || b == '_'
	}
	return inNameStartRanges(c)
}

func inNameStartRanges(c rune) bool {
	switch {
	case c >= 0xC0 && c <= 0xD6, c >= 0xD8 && c <= 0xF6, c >= 0xF8 && c <= 0x2FF,
		c >= 0x370 && c <= 0x37D, c >= 0x37F && c <= 0x1FFF, c >= 0x200C && c <= 0x200D,
		c >= 0x2070 && c <= 0x218F, c >= 0x2C00 && c <= 0x2FEF, c >= 0x3001 && c <= 0xD7FF,
		c >= 0xF900 && c <= 0xFDCF, c >= 0xFDF0 && c <= 0xFFFD, c >= 0x10000 && c <= 0xEFFFF:
		return true
	}
	return false
}

func isNameChar(c rune) bool {
	if c <= 128 {
		return isNameByte(byte(c))
	}
	if c == 0xB7 || (c >= 0x300 && c <= 0x36F) || (c >= 0x203F && c <= 0x2040) {
		return true
	}
	return inNameStartRanges(c)
}
