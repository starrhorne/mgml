package mgml

import (
	"errors"
	"fmt"

	"github.com/starrhorne/mgml/internal/mjml"
)

// Document is a parsed MJML document.
type Document struct{ root *mjml.Mjml }

// Parse parses an MJML template. The error, if any, is a *ParseError.
func Parse(src string, opts ParseOptions) (*Document, []Warning, error) {
	var loader mjml.Loader = noopLoader{}
	if opts.IncludeLoader != nil {
		loader = opts.IncludeLoader
	}
	root, ws, err := mjml.Parse(src, loader)
	if err != nil {
		return nil, nil, convertError(err)
	}
	var warnings []Warning
	for _, w := range ws {
		warnings = append(warnings, Warning{
			Kind:   WarningKind(w.Kind),
			Origin: Origin(w.Origin),
			Span:   Span(w.Span),
		})
	}
	return &Document{root: root}, warnings, nil
}

// FromJSON builds a document from the mrml JSON AST. Errors wrap
// ErrInvalidJSON.
func FromJSON(data []byte) (*Document, error) {
	root, err := mjml.DecodeJSON(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	return &Document{root: root}, nil
}

// Render renders the document to HTML. The error is not nil only when the
// document has inline mj-style CSS (mj-style inline="inline") and applying
// it to the HTML fails; such an error wraps ErrInlineCSS. Render never
// panics.
func (d *Document) Render(opts RenderOptions) (string, error) {
	ro := mjml.RenderOptions{
		DisableComments:  opts.DisableComments,
		SocialIconOrigin: opts.SocialIconOrigin,
		Fonts:            opts.Fonts,
	}
	if ro.Fonts == nil {
		ro.Fonts = DefaultFonts()
	}
	if ro.SocialIconOrigin == "" {
		ro.SocialIconOrigin = DefaultSocialIconOrigin
	}
	html, err := d.root.Render(ro)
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

// noopLoader is used when ParseOptions.IncludeLoader is nil.
type noopLoader struct{}

func (noopLoader) Resolve(path string) (string, error) {
	return "", &LoaderError{Path: path, Reason: LoaderNotFound}
}

func convertError(err error) error {
	var e *mjml.Error
	if !errors.As(err, &e) {
		return &ParseError{Kind: ErrSyntax, Err: err}
	}
	pe := &ParseError{
		Kind:        ErrorKind(e.Kind),
		Origin:      Origin(e.Origin),
		Attribute:   e.Attribute,
		IncludeType: e.IncludeType,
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
