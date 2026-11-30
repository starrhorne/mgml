// Command mgml compiles MJML templates to HTML.
//
// Usage:
//
//	mgml <command> [flags] [file]
//
// Commands:
//
//	render     compile MJML to HTML (the default output)
//	validate   parse only; print warnings and errors
//	json       print the JSON AST
//	print      print the template as MJML (dense; --pretty to indent)
//	from-json  same as "render --from-json"
//
// The input is the named file, or standard input when no file (or "-") is
// given. Warnings go to standard error. The exit status is 0 on success, 1
// when the template has errors and 2 on a usage error.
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
	if cmd == "render" {
		fs.BoolVar(&cfg.disableComments, "disable-comments", false, "drop comments from the HTML (not those inside mj-raw)")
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
	doc, warnings, err := mgml.Parse(string(src), mgml.ParseOptions{IncludeLoader: mgml.NewLocalLoader(root)})
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		fmt.Fprintf(stderr, "mgml: warning: %s in %s at %s\n", w.Kind, w.Origin, w.Span)
	}
	return doc, nil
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
