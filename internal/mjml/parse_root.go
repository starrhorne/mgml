package mjml

import "github.com/starrhorne/mgml/internal/htmltok"

// Parse parses an MJML document (mrml::parse_with_options). loader is never
// nil (the root package passes a noop loader).
func Parse(src string, loader Loader) (*Mjml, []Warning, error) {
	st := &parseState{loader: loader}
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
		return nil, nil, &Error{Kind: ErrNoRootElement}
	}
	return root, st.warnings, nil
}
