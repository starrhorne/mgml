package mjml

import (
	"math"

	"github.com/starrhorne/mgml/internal/htmltok"
)

// tooLarge reports an input over the 4 GiB size limit of the contract
// (mrml declares Error::SizeLimit but never constructs it).
func tooLarge(src string) bool { return uint64(len(src)) > math.MaxUint32 }

// ParseOptions are the options of Parse.
type ParseOptions struct {
	Loader          Loader // never nil (the root package passes a noop loader)
	MaxElementDepth int    // <= 0: DefaultMaxElementDepth; at most MaxElementDepthCap
	MaxIncludeDepth int    // <= 0: DefaultMaxIncludeDepth; at most MaxIncludeDepthCap
	MaxIncludeBytes int    // <= 0: DefaultMaxIncludeBytes
	// Strict turns the findings of the opaque-content checks, and the
	// unexpected-element warning of an unknown mj-* element, into errors.
	Strict bool
}

// Parse parses an MJML document (mrml::parse_with_options).
func Parse(src string, opts ParseOptions) (*Mjml, []Warning, error) {
	if tooLarge(src) {
		return nil, nil, &Error{Kind: ErrSizeLimit, Span: &Span{}}
	}
	st := &parseState{
		loader:          opts.Loader,
		maxElementDepth: min(orDefault(opts.MaxElementDepth, DefaultMaxElementDepth), MaxElementDepthCap),
		maxIncludeDepth: min(orDefault(opts.MaxIncludeDepth, DefaultMaxIncludeDepth), MaxIncludeDepthCap),
		maxIncludeBytes: orDefault(opts.MaxIncludeBytes, DefaultMaxIncludeBytes),
		strict:          opts.Strict,
	}
	c := newCursor(src, st)
	var root *Mjml
	for {
		t, ok, err := c.next()
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			break
		}
		switch {
		case t.kind == htmltok.Comment:
			// dropped
		case t.kind == htmltok.ElementStart && t.local == TagMjml:
			m, err := parseMjml(c, t)
			if err != nil {
				return nil, nil, err
			}
			if root == nil {
				root = m
			}
		default:
			return nil, nil, c.unexpected(t)
		}
	}
	if root == nil {
		return nil, nil, &Error{Kind: ErrNoRootElement, Span: &Span{len(src), len(src)}}
	}
	return root, st.warnings, nil
}

// orDefault is v, or def when v <= 0.
func orDefault(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}
