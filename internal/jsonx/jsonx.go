// Package jsonx is a strict JSON tree decoder that keeps object member order
// and duplicates (like serde's buffered Content), and a serde_json compatible
// string writer.
package jsonx

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Kind is the kind of a JSON value.
type Kind uint8

const (
	Null Kind = iota
	Bool
	Number
	String
	Array
	Object
)

func (k Kind) String() string {
	return [...]string{"null", "bool", "number", "string", "array", "object"}[k]
}

// Value is a decoded JSON value.
type Value struct {
	Kind Kind
	Bool bool
	Str  string   // String: decoded; Number: the raw text
	Arr  []Value  // Array
	Obj  []Member // Object: source order, duplicates kept
}

// Member is one object member.
type Member struct {
	Key   string
	Value Value
}

// Get returns the first member named key.
func (v *Value) Get(key string) (*Value, bool) {
	for i := range v.Obj {
		if v.Obj[i].Key == key {
			return &v.Obj[i].Value, true
		}
	}
	return nil, false
}

// Parse decodes exactly one JSON value from data.
func Parse(data []byte) (Value, error) {
	if !utf8.Valid(data) {
		return Value{}, errors.New("invalid UTF-8")
	}
	p := &parser{s: string(data), depth: 128}
	p.skipWS()
	v, err := p.value()
	if err != nil {
		return Value{}, err
	}
	p.skipWS()
	if p.pos != len(p.s) {
		return Value{}, p.errf("trailing characters")
	}
	return v, nil
}

type parser struct {
	s     string
	pos   int
	depth int
}

func (p *parser) errf(format string, args ...any) error {
	return fmt.Errorf("json: %s at offset %d", fmt.Sprintf(format, args...), p.pos)
}

func (p *parser) skipWS() {
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) value() (Value, error) {
	if p.pos >= len(p.s) {
		return Value{}, p.errf("EOF while parsing a value")
	}
	switch c := p.s[p.pos]; {
	case c == 'n':
		return Value{Kind: Null}, p.lit("null")
	case c == 't':
		return Value{Kind: Bool, Bool: true}, p.lit("true")
	case c == 'f':
		return Value{Kind: Bool}, p.lit("false")
	case c == '"':
		s, err := p.str()
		return Value{Kind: String, Str: s}, err
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	case c == '[':
		p.depth--
		if p.depth == 0 {
			return Value{}, p.errf("recursion limit exceeded")
		}
		p.pos++
		v := Value{Kind: Array, Arr: []Value{}}
		p.skipWS()
		if p.pos < len(p.s) && p.s[p.pos] == ']' {
			p.pos++
			p.depth++
			return v, nil
		}
		for {
			p.skipWS()
			e, err := p.value()
			if err != nil {
				return Value{}, err
			}
			v.Arr = append(v.Arr, e)
			p.skipWS()
			if p.pos >= len(p.s) {
				return Value{}, p.errf("EOF while parsing a list")
			}
			if p.s[p.pos] == ',' {
				p.pos++
				p.skipWS()
				if p.pos < len(p.s) && p.s[p.pos] == ']' {
					return Value{}, p.errf("trailing comma")
				}
				continue
			}
			if p.s[p.pos] == ']' {
				p.pos++
				p.depth++
				return v, nil
			}
			return Value{}, p.errf("expected `,` or `]`")
		}
	case c == '{':
		p.depth--
		if p.depth == 0 {
			return Value{}, p.errf("recursion limit exceeded")
		}
		p.pos++
		v := Value{Kind: Object, Obj: []Member{}}
		p.skipWS()
		if p.pos < len(p.s) && p.s[p.pos] == '}' {
			p.pos++
			p.depth++
			return v, nil
		}
		for {
			p.skipWS()
			if p.pos >= len(p.s) {
				return Value{}, p.errf("EOF while parsing an object")
			}
			if p.s[p.pos] != '"' {
				return Value{}, p.errf("key must be a string")
			}
			k, err := p.str()
			if err != nil {
				return Value{}, err
			}
			p.skipWS()
			if p.pos >= len(p.s) || p.s[p.pos] != ':' {
				return Value{}, p.errf("expected `:`")
			}
			p.pos++
			p.skipWS()
			e, err := p.value()
			if err != nil {
				return Value{}, err
			}
			v.Obj = append(v.Obj, Member{Key: k, Value: e})
			p.skipWS()
			if p.pos >= len(p.s) {
				return Value{}, p.errf("EOF while parsing an object")
			}
			if p.s[p.pos] == ',' {
				p.pos++
				p.skipWS()
				if p.pos < len(p.s) && p.s[p.pos] == '}' {
					return Value{}, p.errf("trailing comma")
				}
				continue
			}
			if p.s[p.pos] == '}' {
				p.pos++
				p.depth++
				return v, nil
			}
			return Value{}, p.errf("expected `,` or `}`")
		}
	default:
		return Value{}, p.errf("expected value")
	}
}

func (p *parser) lit(w string) error {
	if !strings.HasPrefix(p.s[p.pos:], w) {
		return p.errf("expected %s", w)
	}
	p.pos += len(w)
	return nil
}

func (p *parser) number() (Value, error) {
	start := p.pos
	if p.s[p.pos] == '-' {
		p.pos++
	}
	digits := func() int {
		n := 0
		for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			p.pos++
			n++
		}
		return n
	}
	if p.pos < len(p.s) && p.s[p.pos] == '0' {
		p.pos++
	} else if digits() == 0 {
		return Value{}, p.errf("invalid number")
	}
	if p.pos < len(p.s) && p.s[p.pos] == '.' {
		p.pos++
		if digits() == 0 {
			return Value{}, p.errf("invalid number")
		}
	}
	if p.pos < len(p.s) && (p.s[p.pos] == 'e' || p.s[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
			p.pos++
		}
		if digits() == 0 {
			return Value{}, p.errf("invalid number")
		}
	}
	raw := p.s[start:p.pos]
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return Value{}, p.errf("invalid number")
	}
	if math.IsInf(f, 0) {
		return Value{}, p.errf("number out of range")
	}
	return Value{Kind: Number, Str: raw}, nil
}

func hex4(s string) (rune, bool) {
	if len(s) < 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(s[:4], 16, 32)
	if err != nil {
		return 0, false
	}
	return rune(v), true
}

func (p *parser) str() (string, error) {
	p.pos++ // opening quote
	var b strings.Builder
	for {
		if p.pos >= len(p.s) {
			return "", p.errf("EOF while parsing a string")
		}
		c := p.s[p.pos]
		switch {
		case c == '"':
			p.pos++
			return b.String(), nil
		case c < 0x20:
			return "", p.errf("control character in string")
		case c == '\\':
			p.pos++
			if p.pos >= len(p.s) {
				return "", p.errf("EOF while parsing a string")
			}
			e := p.s[p.pos]
			p.pos++
			switch e {
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case '/':
				b.WriteByte('/')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'u':
				r, ok := hex4(p.s[p.pos:])
				if !ok {
					return "", p.errf("invalid escape")
				}
				p.pos += 4
				if utf16.IsSurrogate(r) {
					if r >= 0xDC00 {
						return "", p.errf("lone trailing surrogate")
					}
					if !strings.HasPrefix(p.s[p.pos:], "\\u") {
						return "", p.errf("lone leading surrogate")
					}
					r2, ok := hex4(p.s[p.pos+2:])
					if !ok {
						return "", p.errf("invalid escape")
					}
					if r2 < 0xDC00 || r2 > 0xDFFF {
						return "", p.errf("lone leading surrogate")
					}
					p.pos += 6
					r = utf16.DecodeRune(r, r2)
				}
				b.WriteRune(r)
			default:
				return "", p.errf("invalid escape")
			}
		default:
			b.WriteByte(c)
			p.pos++
		}
	}
}

const hexDigits = "0123456789abcdef"

// AppendString appends s as a serde_json compact string.
func AppendString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		var esc string
		switch {
		case c == '"':
			esc = `\"`
		case c == '\\':
			esc = `\\`
		case c == '\b':
			esc = `\b`
		case c == '\t':
			esc = `\t`
		case c == '\n':
			esc = `\n`
		case c == '\f':
			esc = `\f`
		case c == '\r':
			esc = `\r`
		case c < 0x20:
			esc = string([]byte{'\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xF]})
		default:
			continue
		}
		dst = append(dst, s[start:i]...)
		dst = append(dst, esc...)
		start = i + 1
	}
	dst = append(dst, s[start:]...)
	return append(dst, '"')
}
