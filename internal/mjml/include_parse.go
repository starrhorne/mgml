package mjml

const (
	fragmentOpen  = "<mrml-fragment>"
	fragmentClose = "</mrml-fragment>"
	mjmlOpen      = "<mjml>"
	mjmlClose     = "</mjml>"
)

// loadInclude resolves path with the loader, wraps the content and returns a
// child cursor positioned after the wrapper's start tag.
//
//	wrapper "mrml-fragment" (offset 15) or "mjml" (offset 6)
//	loader failure -> include-load at span (Err = the loader's error)
//	include depth > 8 -> depth-limit, origin = the include being opened
func (c *cursor) loadInclude(path string, span Span, wrapper string) (*cursor, error) {
	content, err := c.resolve(path, span)
	if err != nil {
		return nil, err
	}
	open, close := fragmentOpen, fragmentClose
	if wrapper == TagMjml {
		open, close = mjmlOpen, mjmlClose
	}
	sub, err := c.newChild(path, open+content+close, len(open), len(close))
	if err != nil {
		return nil, err
	}
	if _, err := sub.assertElementStart(); err != nil {
		return nil, err
	}
	if _, err := sub.assertElementEnd(); err != nil {
		return nil, err
	}
	return sub, nil
}

// resolve loads path with the loader. A loader failure is include-load at
// span (Err = the loader's error). The bytes the loader returns count
// toward MaxIncludeBytes for the whole parse, repeats included; over it is
// size-limit at span (S2).
func (c *cursor) resolve(path string, span Span) (string, error) {
	content, err := c.st.loader.Resolve(path)
	if err != nil {
		e := c.errAt(ErrIncludeLoad, span)
		e.Err = err
		e.IncludePath = path
		return "", e
	}
	c.st.includeBytes += len(content)
	if c.st.includeBytes > c.st.maxIncludeBytes {
		return "", c.errAt(ErrSizeLimit, span)
	}
	return content, nil
}

// finishInclude consumes the wrapper's close tag (any close tag).
func (sub *cursor) finishInclude() error { return sub.assertElementClose() }

// parseIncludePath parses the attributes of an mj-include under <mjml> or in
// mj-attributes: "path" only (B16: first wins, a valueless path marks it seen).
func parseIncludePath(c *cursor, tag token) (string, error) {
	var path Opt[string]
	seen := false
	for {
		a, ok, err := c.nextAttribute()
		if err != nil {
			return "", err
		}
		if !ok {
			break
		}
		if a.local == "path" {
			if !isDuplicateAttr(c, &seen, a.span) {
				path = a.value
			}
		} else {
			c.warn(WarnUnexpectedAttribute, a.span)
		}
	}
	if !path.OK {
		e := c.errAt(ErrMissingAttribute, tag.localSpan)
		e.Attribute = "path"
		return "", e
	}
	return path.V, nil
}

// parseMjmlInclude parses an mj-include directly under <mjml> (D11). The
// included head or body (if any) replaces the current one.
func parseMjmlInclude(c *cursor, tag token) (head *MjHead, body *MjBody, err error) {
	path, err := parseIncludePath(c, tag)
	if err != nil {
		return nil, nil, err
	}
	empty, err := c.assertElementEnd()
	if err != nil {
		return nil, nil, err
	}
	if !empty {
		if err := c.assertElementClose(); err != nil {
			return nil, nil, err
		}
	}
	sub, err := c.loadInclude(path, tag.span, TagMjml)
	if err != nil {
		return nil, nil, err
	}
	m := &Mjml{}
	if err := parseMjmlChildren(sub, m); err != nil {
		return nil, nil, err
	}
	if err := sub.finishInclude(); err != nil {
		return nil, nil, err
	}
	return m.Head, m.Body, nil
}

// parseAttributesInclude parses an mj-include inside mj-attributes; the
// result is spliced into the parent's children (B17: an empty open/close
// form loads).
func parseAttributesInclude(c *cursor, tag token) ([]Child, error) {
	path, err := parseIncludePath(c, tag)
	if err != nil {
		return nil, err
	}
	empty, err := c.assertElementEnd()
	if err != nil {
		return nil, err
	}
	if !empty {
		children, err := parseMjAttributesChildren(c)
		if err != nil {
			return nil, err
		}
		if err := c.assertElementClose(); err != nil {
			return nil, err
		}
		if len(children) > 0 {
			return children, nil
		}
	}
	sub, err := c.loadInclude(path, tag.localSpan, "mrml-fragment")
	if err != nil {
		return nil, err
	}
	children, err := parseMjAttributesChildren(sub)
	if err != nil {
		return nil, err
	}
	if err := sub.finishInclude(); err != nil {
		return nil, err
	}
	return children, nil
}
