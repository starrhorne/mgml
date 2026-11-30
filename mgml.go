package mgml

import (
	"errors"
	"fmt"

	"github.com/starrhorne/mgml/internal/mjml"
)

// Document is a parsed MJML document.
type Document struct {
	root *mjml.Mjml
	size int // bytes of the source (MJML or JSON), to pre-size the render buffer
}

// Parse parses an MJML template. The error, if any, is a *ParseError.
// The warnings include the author checks on the content of mj-raw, mj-text
// and the other ending tags (WarnUncompiledElement, WarnBrokenHTML); with
// ParseOptions.Strict the first of these findings is the error instead.
// Parse never panics: a panic (a bug in mgml, or in the include loader)
// becomes a ParseError of kind ErrInternal that wraps ErrPanic.
func Parse(src string, opts ParseOptions) (doc *Document, warnings []Warning, err error) {
	defer func() {
		if r := recover(); r != nil {
			doc, warnings = nil, nil
			err = &ParseError{Kind: ErrInternal, Err: panicError(r)}
		}
	}()
	var loader mjml.Loader = noopLoader{}
	if opts.IncludeLoader != nil {
		loader = opts.IncludeLoader
	}
	root, ws, err := mjml.Parse(src, mjml.ParseOptions{
		Loader:          loader,
		MaxElementDepth: opts.MaxElementDepth,
		MaxIncludeDepth: opts.MaxIncludeDepth,
		MaxIncludeBytes: opts.MaxIncludeBytes,
		Strict:          opts.Strict,
	})
	if err != nil {
		return nil, nil, convertError(err)
	}
	for _, w := range ws {
		warnings = append(warnings, Warning{
			Kind:    WarningKind(w.Kind),
			Origin:  Origin(w.Origin),
			Span:    Span(w.Span),
			Message: w.Message,
		})
	}
	return &Document{root: root, size: len(src)}, warnings, nil
}

// FromJSON builds a document from the mrml JSON AST. Errors wrap
// ErrInvalidJSON, or ErrPanic after a panic (a bug in mgml).
func FromJSON(data []byte) (doc *Document, err error) {
	defer func() {
		if r := recover(); r != nil {
			doc, err = nil, panicError(r)
		}
	}()
	root, err := mjml.DecodeJSON(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	// The JSON form is about twice the size of the MJML.
	return &Document{root: root, size: len(data) / 2}, nil
}

// Render renders the document to HTML. The error is not nil only when the
// document has inline mj-style CSS (mj-style inline="inline") and applying
// it to the HTML fails (the error wraps ErrInlineCSS), when the HTML is
// larger than RenderOptions.MaxOutputBytes (ErrOutputTooLarge), or after a
// panic, a bug in mgml (the error wraps ErrPanic). Render never panics.
//
// The content of mj-raw and the other ending tags (mj-text, mj-button,
// mj-table, mj-navbar-link, mj-social-element, mj-accordion-text) of a
// parsed template is written as it is in the source: its whitespace, its
// self-closing slashes (or their absence) and its comments, which stay even
// with RenderOptions.DisableComments.
func (d *Document) Render(opts RenderOptions) (html string, err error) {
	defer func() {
		if r := recover(); r != nil {
			html, err = "", panicError(r)
		}
	}()
	ro := mjml.RenderOptions{
		DisableComments:  opts.DisableComments,
		SocialIconOrigin: opts.SocialIconOrigin,
		Fonts:            opts.Fonts,
		MaxOutputBytes:   opts.MaxOutputBytes,
		SourceBytes:      d.size,
	}
	if ro.MaxOutputBytes <= 0 {
		ro.MaxOutputBytes = DefaultMaxOutputBytes
	}
	if ro.Fonts == nil {
		ro.Fonts = DefaultFonts()
	}
	if ro.SocialIconOrigin == "" {
		ro.SocialIconOrigin = DefaultSocialIconOrigin
	}
	html, err = d.root.Render(ro)
	if errors.Is(err, mjml.ErrOutputLimit) {
		return "", ErrOutputTooLarge
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInlineCSS, err)
	}
	return html, nil
}

// Title returns the mj-title content; ok is false when there is none.
func (d *Document) Title() (string, bool) { return d.root.Title() }

// Preview returns the mj-preview content; ok is false when there is none.
func (d *Document) Preview() (string, bool) { return d.root.Preview() }

// JSON returns the compact mrml JSON AST.
func (d *Document) JSON() ([]byte, error) { return d.root.JSON(), nil }

// PrintDense prints the document as MJML without whitespace.
func (d *Document) PrintDense() string { return d.root.PrintDense() }

// PrintPretty prints the document as indented MJML.
func (d *Document) PrintPretty() string { return d.root.PrintPretty() }

// panicError is the error for a recovered panic value r.
func panicError(r any) error {
	return fmt.Errorf("%w: panic: %v", ErrPanic, r)
}

// noopLoader is used when ParseOptions.IncludeLoader is nil.
type noopLoader struct{}

func (noopLoader) Resolve(path string) (string, error) {
	return "", &LoaderError{Path: path, Reason: LoaderNotFound}
}

func convertError(err error) error {
	var e *mjml.Error
	if !errors.As(err, &e) {
		return &ParseError{Kind: ErrSyntax, Span: &Span{}, Err: err}
	}
	pe := &ParseError{
		Kind:        ErrorKind(e.Kind),
		Origin:      Origin(e.Origin),
		Attribute:   e.Attribute,
		IncludeType: e.IncludeType,
		Expected:    e.Expected,
		Found:       e.Found,
		Message:     e.Message,
		Err:         e.Err,
	}
	if e.Span != nil {
		s := Span(*e.Span)
		pe.Span = &s
	}
	if e.Kind == mjml.ErrIncludeLoad {
		var le *LoaderError
		if !errors.As(e.Err, &le) {
			pe.Err = &LoaderError{Path: e.IncludePath, Reason: LoaderUnreadable, Err: e.Err}
		}
	}
	return pe
}
