package mjml

import "fmt"

// Span is a half-open range of byte offsets into the file named by an Origin.
type Span struct{ Start, End int }

// Origin identifies the source text a position refers to.
type Origin struct {
	Include bool
	Path    string
}

// Warning kinds (same strings as mgml.WarningKind).
const (
	WarnUnexpectedAttribute = "unexpected-attribute"
	WarnDuplicateAttribute  = "duplicate-attribute"
	WarnUnexpectedElement   = "unexpected-element"
	WarnUncompiledElement   = "uncompiled-element"
	WarnBrokenHTML          = "broken-html"
)

// Error kinds (same strings as mgml.ErrorKind).
const (
	ErrUnexpectedElement  = "unexpected-element"
	ErrUnexpectedToken    = "unexpected-token"
	ErrMissingAttribute   = "missing-attribute"
	ErrInvalidAttribute   = "invalid-attribute"
	ErrInvalidFormat      = "invalid-format"
	ErrUnexpectedEOF      = "unexpected-eof"
	ErrSizeLimit          = "size-limit"
	ErrSyntax             = "syntax"
	ErrNoRootElement      = "no-root-element"
	ErrIncludeLoad        = "include-load"
	ErrUnsupportedInclude = "unsupported-include"
	ErrDepthLimit         = "depth-limit"
	ErrUncompiledElement  = "uncompiled-element"
	ErrBrokenHTML         = "broken-html"
)

// Warning is a non-fatal parse diagnostic.
type Warning struct {
	Kind   string
	Origin Origin
	Span   Span
	// Message tells the author what is wrong and what to do. Set for the
	// warnings of the opaque-content checks; empty for the others.
	Message string
}

// Error is a parse error.
type Error struct {
	Kind        string
	Origin      Origin
	Span        *Span
	Attribute   string
	IncludeType string
	IncludePath string // include-load: the path passed to the loader
	// Expected and Found are set for unexpected-token at a close tag that
	// does not close the innermost open element: the open element's name
	// and the close tag's name, as written (prefix included).
	Expected, Found string
	// Message is set for the errors of Strict mode.
	Message string
	Err     error // include-load: the loader's error, untouched; syntax: the tokenizer error
}

func (e *Error) Error() string {
	msg := "mjml: " + e.Kind
	if e.Attribute != "" {
		msg += fmt.Sprintf(" %q", e.Attribute)
	}
	if e.IncludeType != "" {
		msg += fmt.Sprintf(" %q", e.IncludeType)
	}
	if e.Origin.Include {
		msg += fmt.Sprintf(" in include %q", e.Origin.Path)
	}
	if e.Span != nil {
		msg += fmt.Sprintf(" at %d:%d", e.Span.Start, e.Span.End)
	}
	if e.Found != "" {
		msg += fmt.Sprintf(": </%s> does not close <%s>", e.Found, e.Expected)
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// Loader resolves include paths; mgml.IncludeLoader satisfies it.
type Loader interface {
	Resolve(path string) (string, error)
}
