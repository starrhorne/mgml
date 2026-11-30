// Package mgml is a Go port of mrml (https://github.com/jdrouet/mrml), the
// Rust implementation of the MJML email templating language.
//
// This file holds the shared contract types only: options, include loaders,
// positions, warnings and errors. The acceptance suite in ./acceptance checks
// an implementation against goldens produced by mrml at a pinned commit.
package mgml

import (
	"errors"
	"fmt"
	"strings"
)

// DefaultSocialIconOrigin is the icon base URL used when
// RenderOptions.SocialIconOrigin is empty.
const DefaultSocialIconOrigin = "https://www.mailjet.com/images/theme/v1/icons/ico-social/"

// RenderOptions controls HTML rendering.
type RenderOptions struct {
	// DisableComments drops comments from the rendered output, except the
	// comments inside mj-raw and the other ending tags (mj-text,
	// mj-button, mj-table, mj-navbar-link, mj-social-element,
	// mj-accordion-text) of a parsed template: Parse keeps the content of
	// these elements as one text, which Render copies to the output as
	// written (whitespace kept, self-closing slashes kept or absent as in
	// the source), comments included. A comment child of one of them in a
	// document built by FromJSON is dropped.
	DisableComments bool
	// SocialIconOrigin overrides the base URL of built-in social icons.
	// "" means DefaultSocialIconOrigin.
	SocialIconOrigin string
	// Fonts maps font family names to stylesheet URLs. nil means
	// DefaultFonts(); a non-nil map (even an empty one) replaces the whole
	// default map.
	Fonts map[string]string
	// MaxOutputBytes is the largest HTML that Render returns; larger
	// output is ErrOutputTooLarge. The render stops writing once it is
	// over. Zero (or less) means DefaultMaxOutputBytes (32 MiB).
	MaxOutputBytes int
}

// DefaultMaxOutputBytes is the default of RenderOptions.MaxOutputBytes.
const DefaultMaxOutputBytes = 32 << 20

var defaultFontNames = []string{"Open Sans", "Droid Sans", "Lato", "Roboto", "Ubuntu"}

// DefaultFonts returns a fresh copy of the default font map: Open Sans,
// Droid Sans, Lato, Roboto and Ubuntu, each mapped to
// https://fonts.googleapis.com/css?family=<Name with '+'>:300,400,500,700.
func DefaultFonts() map[string]string {
	m := make(map[string]string, len(defaultFontNames))
	for _, name := range defaultFontNames {
		m[name] = "https://fonts.googleapis.com/css?family=" + strings.ReplaceAll(name, " ", "+") + ":300,400,500,700"
	}
	return m
}

// ParseOptions controls parsing.
type ParseOptions struct {
	// IncludeLoader resolves mj-include paths. nil means every mj-include
	// that needs loading fails with a LoaderNotFound LoaderError.
	IncludeLoader IncludeLoader
	// MaxElementDepth is the deepest element nesting allowed, counted
	// across includes (MJML elements and the HTML in them, except the
	// opaque content of mj-raw, mj-text and the other ending tags).
	// Deeper nesting is an ErrDepthLimit error at the element's start tag.
	// Zero (or less) means
	// DefaultMaxElementDepth (64). A value over MaxElementDepthCap (1000)
	// means MaxElementDepthCap, so that parsing, rendering and printing,
	// which recurse once per level, stay far below the goroutine stack
	// limit (a stack overflow kills the program; recover cannot catch it).
	// The JSON decoder allows 128 levels of JSON nesting, so the JSON
	// form of a document much deeper than 64 elements does not decode.
	MaxElementDepth int
	// MaxIncludeDepth is the longest mj-include chain allowed (an include
	// cycle ends here). A longer chain is an ErrDepthLimit error. Zero (or
	// less) means DefaultMaxIncludeDepth (8). A value over
	// MaxIncludeDepthCap (100) means MaxIncludeDepthCap.
	MaxIncludeDepth int
	// MaxIncludeBytes is the most bytes the include loader may return in
	// one Parse, counting each load (an include that is loaded 10 times
	// counts 10 times). More is an ErrSizeLimit error at the mj-include
	// tag, in the file that holds it. Zero (or less) means
	// DefaultMaxIncludeBytes (8 MiB).
	MaxIncludeBytes int
	// Strict makes Parse return the first finding of the author checks as
	// a *ParseError, not as a warning. The checks are:
	//   - an mj-* tag in the content of mj-raw, mj-text and the other ending
	//     tags (ErrUncompiledElement; see WarnUncompiledElement);
	//   - broken HTML in that content (ErrBrokenHTML; see WarnBrokenHTML);
	//   - an unknown mj-* element in a container, for example the typing
	//     error <mj-buton> (ErrUnexpectedElement, with a Message; it is a
	//     WarnUnexpectedElement warning when Strict is false).
	// "First" is the first in the order of the template (include content
	// counts where the mj-include is). ParseError.Message says what to do.
	// The default, false, only reports warnings; with no finding, Strict
	// changes nothing.
	Strict bool
}

// Default limits of ParseOptions.
const (
	DefaultMaxElementDepth = 64
	DefaultMaxIncludeDepth = 8
	DefaultMaxIncludeBytes = 8 << 20
)

// Caps of ParseOptions.MaxElementDepth and MaxIncludeDepth: a larger value
// means the cap. A document at both caps (1000 nested elements at the end
// of a chain of 100 includes) needs about 2 MiB of goroutine stack to parse
// and render; Go stops a goroutine at 1 GB of stack on 64-bit systems.
const (
	MaxElementDepthCap = 1000
	MaxIncludeDepthCap = 100
)

// IncludeLoader resolves the path attribute of an mj-include to its content.
// Failures should be reported as *LoaderError.
type IncludeLoader interface {
	Resolve(path string) (string, error)
}

// LoaderRoute is one route of a multi loader.
type LoaderRoute struct {
	// Prefix selects the route when strings.HasPrefix(path, Prefix);
	// "" matches every path. The prefix is not stripped from the path.
	Prefix string
	// Loader handles matching paths. nil always fails with LoaderNotFound.
	Loader IncludeLoader
}

// LoaderErrorReason classifies include loader failures.
type LoaderErrorReason string

const (
	// LoaderNotFound: missing key or file, or a local path escaping the root.
	LoaderNotFound LoaderErrorReason = "not-found"
	// LoaderNoMatchingLoader: a multi loader had no route for the path.
	LoaderNoMatchingLoader LoaderErrorReason = "no-matching-loader"
	// LoaderUnreadable: the resource exists but cannot be read (e.g. a
	// directory, or content that is not valid UTF-8).
	LoaderUnreadable LoaderErrorReason = "unreadable"
)

// LoaderError is returned by include loaders.
type LoaderError struct {
	Path   string
	Reason LoaderErrorReason
	Err    error // optional underlying cause
}

func (e *LoaderError) Error() string {
	msg := fmt.Sprintf("mgml: cannot load include %q: %s", e.Path, e.Reason)
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *LoaderError) Unwrap() error { return e.Err }

// Origin identifies the source text a position refers to. The zero value is
// the root template.
type Origin struct {
	// Include is true when the position is inside an included file.
	Include bool
	// Path is the mj-include path attribute exactly as written (Include only).
	Path string
}

func (o Origin) String() string {
	if !o.Include {
		return "root template"
	}
	return fmt.Sprintf("include %q", o.Path)
}

// Span is a half-open range of byte offsets into the source text of an
// Origin.
type Span struct {
	Start, End int
}

func (s Span) String() string { return fmt.Sprintf("%d:%d", s.Start, s.End) }

// WarningKind classifies non-fatal parse diagnostics.
type WarningKind string

const (
	WarnUnexpectedAttribute WarningKind = "unexpected-attribute"
	WarnDuplicateAttribute  WarningKind = "duplicate-attribute"
	// WarnInlineStyleUnsupported is no longer emitted: mj-style
	// inline="inline" is now applied to style attributes by Render. The
	// constant is kept for compatibility.
	WarnInlineStyleUnsupported WarningKind = "inline-style-unsupported"
	WarnUnexpectedElement      WarningKind = "unexpected-element"
	// WarnUncompiledElement: a tag whose name starts with "mj-" (any case)
	// in the opaque content of mj-raw, mj-text, mj-button, mj-table,
	// mj-navbar-link, mj-social-element or mj-accordion-text. The content is
	// copied to the email as written, so the tag is not compiled (an
	// mj-include is not loaded). Span = "<name" of the tag. Text in an
	// HTML comment is not checked, except in an Outlook conditional comment
	// (<!--[if mso]> ... <![endif]-->), whose content is markup for Outlook.
	WarnUncompiledElement WarningKind = "uncompiled-element"
	// WarnBrokenHTML: HTML in the opaque content of mj-raw, mj-text,
	// mj-button, mj-table, mj-navbar-link, mj-social-element or
	// mj-accordion-text that a browser or an email client reads in a way the
	// author does not mean (Message names the reason). Span = the "<" and
	// the start of the markup. The checks find:
	//   - a comment "<!--" that is not closed (it hides the rest of the
	//     email);
	//   - an Outlook conditional comment "<!--[if ...]>" with no
	//     "<![endif]-->" in the same element, or the reverse (not checked in
	//     mj-raw, where a ghost table is split over several elements);
	//   - a "<" followed by a letter, "/" or "!" that does not start a
	//     complete tag, comment or doctype ("a < b", "<3" and "1<2" are
	//     text);
	//   - a self-closing tag for an HTML element that is not void
	//     ("<span/>", "<div/>"): browsers ignore the slash. Void elements,
	//     names with a prefix ("<o:p/>") and elements in svg and math are
	//     not reported;
	//   - "<![CDATA[", which browsers read as a comment.
	// Unclosed or misnested formatting tags are not reported.
	WarnBrokenHTML WarningKind = "broken-html"
)

// Warning is a non-fatal parse diagnostic.
type Warning struct {
	Kind   WarningKind
	Origin Origin
	Span   Span
	// Message tells the author what is wrong and what to do. It is set for
	// WarnUncompiledElement and the other warnings of the opaque-content
	// checks, and empty for the older kinds. The wording is not part of the
	// contract.
	Message string
}

// ErrorKind classifies parse errors.
type ErrorKind string

const (
	ErrUnexpectedElement  ErrorKind = "unexpected-element"
	ErrUnexpectedToken    ErrorKind = "unexpected-token"
	ErrMissingAttribute   ErrorKind = "missing-attribute" // Attribute is set
	ErrInvalidAttribute   ErrorKind = "invalid-attribute"
	ErrInvalidFormat      ErrorKind = "invalid-format"
	ErrUnexpectedEOF      ErrorKind = "unexpected-eof"      // span = start tag of the open element
	ErrSizeLimit          ErrorKind = "size-limit"          // input larger than 4GiB (span = start of the file), or includes over ParseOptions.MaxIncludeBytes (span = the mj-include tag)
	ErrSyntax             ErrorKind = "syntax"              // tokenizer-level malformed markup; span = where the tokenizer failed
	ErrNoRootElement      ErrorKind = "no-root-element"     // root origin; span = end of the input
	ErrIncludeLoad        ErrorKind = "include-load"        // Err is or wraps *LoaderError; span = include tag
	ErrUnsupportedInclude ErrorKind = "unsupported-include" // IncludeType is "html" or "css-inline"
	ErrUncompiledElement  ErrorKind = "uncompiled-element"  // Strict only; span = "<name" of the mj-* tag in opaque content; see WarnUncompiledElement
	ErrBrokenHTML         ErrorKind = "broken-html"         // Strict only; see WarnBrokenHTML
	ErrDepthLimit         ErrorKind = "depth-limit"         // span = start tag of the element, or the mj-include tag that goes too deep (origin = the including file)
	// ErrInternal: a bug in mgml made the parser panic. Err wraps
	// ErrPanic and holds the panic value. Not produced by mrml.
	ErrInternal ErrorKind = "internal"
)

// ParseError is the error returned by parsing. Its message wording is not
// part of the contract; Kind, Origin, Span, Attribute, IncludeType,
// Expected, Found and (for ErrIncludeLoad) the wrapped *LoaderError are.
type ParseError struct {
	Kind        ErrorKind
	Origin      Origin
	Span        *Span  // set for every kind except ErrInternal; see LineCol
	Attribute   string // ErrMissingAttribute: the missing attribute name
	IncludeType string // ErrUnsupportedInclude: "html" or "css-inline"
	// Expected and Found are set for an ErrUnexpectedToken at a close tag
	// that does not close the innermost open element (Span is the close
	// tag): Expected is the name of that open element and Found the name
	// in the close tag, each as written, prefix included ("o:p"). Both are
	// empty for every other error.
	Expected, Found string
	// Message tells the author what is wrong and what to do. Set for the
	// errors of Strict mode; empty for the others. The wording is not part
	// of the contract.
	Message string
	Err     error // underlying cause, if any
}

func (e *ParseError) Error() string {
	var b strings.Builder
	b.WriteString("mgml: ")
	b.WriteString(string(e.Kind))
	switch {
	case e.Attribute != "":
		fmt.Fprintf(&b, " %q", e.Attribute)
	case e.IncludeType != "":
		fmt.Fprintf(&b, " %q", e.IncludeType)
	}
	b.WriteString(" in ")
	b.WriteString(e.Origin.String())
	if e.Span != nil {
		b.WriteString(" at ")
		b.WriteString(e.Span.String())
	}
	if e.Found != "" {
		fmt.Fprintf(&b, ": </%s> does not close <%s>", e.Found, e.Expected)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if e.Err != nil {
		b.WriteString(": ")
		// A wrapped LoaderError (or sentinel) has its own "mgml: " prefix.
		b.WriteString(strings.TrimPrefix(e.Err.Error(), "mgml: "))
	}
	return b.String()
}

func (e *ParseError) Unwrap() error { return e.Err }

// ErrInlineCSS is wrapped by the error Document.Render returns when the CSS
// of an inline mj-style could not be applied to the rendered HTML (for
// example, the HTML is over the inliner's 16 MiB input limit or nested
// deeper than 1,024 elements). The other errors of Render do not wrap it:
// ErrOutputTooLarge (returned as it is) and the error after a panic in
// mgml (which wraps ErrPanic). A panic inside the CSS inliner itself is
// caught there and wraps ErrInlineCSS.
var ErrInlineCSS = errors.New("mgml: CSS inlining failed")

// ErrOutputTooLarge is returned by Document.Render when the HTML is larger
// than RenderOptions.MaxOutputBytes.
var ErrOutputTooLarge = errors.New("mgml: size-limit: output larger than RenderOptions.MaxOutputBytes")

// ErrPanic is wrapped by the error that Parse, FromJSON or Document.Render
// returns when a bug in mgml makes it panic. The message holds the panic
// value. Parse returns it in a *ParseError of kind ErrInternal.
var ErrPanic = errors.New("mgml: internal error")

// ErrInvalidJSON is wrapped by every error returned when building a document
// from its JSON form fails.
var ErrInvalidJSON = errors.New("mgml: invalid JSON document")
