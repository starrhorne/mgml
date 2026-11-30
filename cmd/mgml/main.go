// Command mgml compiles MJML templates to HTML.
//
// Usage:
//
//	mgml <command> [flags] [file]
//
// Commands:
//
//	render     compile MJML to HTML (the default output)
//	validate   parse only; print warnings and errors (--strict: the
//	           checks on mj-raw, mj-text and the other ending tags, and an
//	           unknown mj-* element, are errors, not warnings)
//	json       print the JSON AST
//	print      print the template as MJML (dense; --pretty to indent)
//	from-json  same as "render --from-json"
//
// The input is the named file, or standard input when no file (or "-") is
// given. Warnings go to standard error. Positions in errors and warnings are
// line:column (1-based; the column counts characters) in the root template
// or in the include named. The exit status is 0 on success, 1 when the
// template has errors and 2 on a usage error.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/starrhorne/mgml"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = `usage: mgml <command> [flags] [file]

commands:
  render     compile MJML to HTML
  validate   parse only; print warnings and errors
  json       print the JSON AST
  print      print the template as MJML (dense; --pretty to indent)
  from-json  same as "render --from-json"

Run "mgml <command> -h" for the flags of a command.
`

// fontFlags collects repeated --font Name=URL values in order.
type fontFlags []string

func (f *fontFlags) String() string { return strings.Join(*f, ",") }

func (f *fontFlags) Set(v string) error {
	name, url, ok := strings.Cut(v, "=")
	if !ok || name == "" || url == "" {
		return errors.New(`want Name=URL`)
	}
	*f = append(*f, v)
	return nil
}

type config struct {
	fromJSON         bool
	includeRoot      string
	output           string
	disableComments  bool
	socialIconOrigin string
	fonts            fontFlags
	noDefaultFonts   bool
	pretty           bool
	strict           bool
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		if len(args) == 0 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		fmt.Fprint(stdout, usage)
		return 0
	}
	cmd, args := args[0], args[1:]
	var cfg config
	if cmd == "from-json" {
		cmd, cfg.fromJSON = "render", true
	}
	switch cmd {
	case "render", "validate", "json", "print":
	default:
		fmt.Fprintf(stderr, "mgml: unknown command %q\n\n%s", cmd, usage)
		return 2
	}

	fs := flag.NewFlagSet("mgml "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&cfg.fromJSON, "from-json", cfg.fromJSON, "read the input as a JSON AST instead of MJML")
	fs.StringVar(&cfg.includeRoot, "include-root", "", "directory for mj-include paths (default: the input file's directory, or the working directory for stdin)")
	if cmd != "validate" {
		fs.StringVar(&cfg.output, "o", "", "write the output to this file instead of standard output")
	}
	if cmd == "render" || cmd == "validate" {
		fs.BoolVar(&cfg.strict, "strict", false, "make these errors, not warnings: an mj-* tag or broken HTML in mj-raw, mj-text and the other ending tags, and an unknown mj-* element")
	}
	if cmd == "render" {
		fs.BoolVar(&cfg.disableComments, "disable-comments", false, "drop comments from the HTML (not those inside mj-raw, mj-text and the other ending tags)")
		fs.StringVar(&cfg.socialIconOrigin, "social-icon-origin", "", "base URL of the built-in social icons")
		fs.Var(&cfg.fonts, "font", "add or override a font as Name=URL (repeatable)")
		fs.BoolVar(&cfg.noDefaultFonts, "no-default-fonts", false, "start from an empty font map instead of the default fonts")
	}
	if cmd == "print" {
		fs.BoolVar(&cfg.pretty, "pretty", false, "indent the output")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "mgml: give at most one input file")
		return 2
	}
	path := fs.Arg(0)

	src, err := readInput(path, stdin)
	if err != nil {
		fmt.Fprintln(stderr, "mgml:", err)
		return 1
	}
	doc, err := load(src, path, &cfg, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	var out string
	switch cmd {
	case "validate":
		return 0
	case "render":
		html, err := doc.Render(renderOptions(&cfg))
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		out = html
	case "json":
		b, err := doc.JSON()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		out = string(b)
	case "print":
		if cfg.pretty {
			out = doc.PrintPretty()
		} else {
			out = doc.PrintDense()
		}
	}
	if err := writeOutput(cfg.output, out, stdout); err != nil {
		fmt.Fprintln(stderr, "mgml:", err)
		return 1
	}
	return 0
}

func readInput(path string, stdin io.Reader) ([]byte, error) {
	if path == "" || path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

// load parses src as MJML (printing warnings to stderr) or as a JSON AST.
func load(src []byte, path string, cfg *config, stderr io.Writer) (*mgml.Document, error) {
	if cfg.fromJSON {
		return mgml.FromJSON(src)
	}
	root := cfg.includeRoot
	if root == "" {
		root = "."
		if path != "" && path != "-" {
			root = filepath.Dir(path)
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	srcs := &sources{root: string(src), includes: map[string]string{}}
	loader := recordingLoader{mgml.NewLocalLoader(root), srcs}
	doc, warnings, err := mgml.Parse(string(src), mgml.ParseOptions{IncludeLoader: loader, Strict: cfg.strict})
	if err != nil {
		var pe *mgml.ParseError
		if errors.As(err, &pe) {
			return nil, errors.New(srcs.describe(pe))
		}
		return nil, err
	}
	for _, w := range warnings {
		msg := ""
		if w.Message != "" {
			msg = ": " + w.Message
		}
		fmt.Fprintf(stderr, "mgml: warning: %s in %s%s%s\n", w.Kind, w.Origin, srcs.at(w.Origin, &w.Span), msg)
	}
	return doc, nil
}

// sources holds the text of the root template and of each include loaded,
// to give positions as line:column.
type sources struct {
	root     string
	includes map[string]string // by mj-include path, as written
}

// recordingLoader records in s what its loader returns.
type recordingLoader struct {
	mgml.IncludeLoader
	s *sources
}

func (l recordingLoader) Resolve(path string) (string, error) {
	content, err := l.IncludeLoader.Resolve(path)
	if err == nil {
		l.s.includes[path] = content
	}
	return content, err
}

// at is " at line:col" for the start of span in the text of origin, or ""
// when there is no span or the text is unknown (an include that was never
// loaded, which no error or warning refers to).
func (s *sources) at(origin mgml.Origin, span *mgml.Span) string {
	if span == nil {
		return ""
	}
	text, ok := s.root, true
	if origin.Include {
		text, ok = s.includes[origin.Path]
	}
	if !ok {
		return ""
	}
	line, col := mgml.LineCol(text, span.Start)
	return fmt.Sprintf(" at %d:%d", line, col)
}

// describe is the message of a parse error, as ParseError.Error but with
// the position as line:column.
func (s *sources) describe(e *mgml.ParseError) string {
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
	b.WriteString(s.at(e.Origin, e.Span))
	if e.Found != "" {
		fmt.Fprintf(&b, ": </%s> does not close <%s>", e.Found, e.Expected)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if e.Err != nil {
		b.WriteString(": ")
		b.WriteString(strings.TrimPrefix(e.Err.Error(), "mgml: "))
	}
	return b.String()
}

func renderOptions(cfg *config) mgml.RenderOptions {
	opts := mgml.RenderOptions{
		DisableComments:  cfg.disableComments,
		SocialIconOrigin: cfg.socialIconOrigin,
	}
	if len(cfg.fonts) > 0 || cfg.noDefaultFonts {
		fonts := map[string]string{}
		if !cfg.noDefaultFonts {
			fonts = mgml.DefaultFonts()
		}
		for _, f := range cfg.fonts {
			name, url, _ := strings.Cut(f, "=")
			fonts[name] = url
		}
		opts.Fonts = fonts
	}
	return opts
}

func writeOutput(path, out string, stdout io.Writer) error {
	if path == "" || path == "-" {
		_, err := io.WriteString(stdout, out)
		return err
	}
	return os.WriteFile(path, []byte(out), 0o644)
}
