# mgml

> [!WARNING]
> **Use at your own risk.** mgml is an automated port, made for my own
> personal use. The API is not guaranteed to be stable and can change at any
> time without notice. There is no support.

mgml is a Go port of [mrml](https://github.com/jdrouet/mrml), the Rust
implementation of the [MJML](https://mjml.io) email templating language. It
compiles MJML templates to HTML.

CSS from `<mj-style inline="inline">` is inlined with
[go-juicer](https://github.com/customerio/go-juicer).

## Install

Library:

```bash
go get github.com/starrhorne/mgml
```

Command-line tool:

```bash
go install github.com/starrhorne/mgml/cmd/mgml@latest
```

## Library usage

```go
package main

import (
	"fmt"
	"log"

	"github.com/starrhorne/mgml"
)

func main() {
	src := `<mjml>
  <mj-body>
    <mj-section>
      <mj-column>
        <mj-text>Hello, world!</mj-text>
      </mj-column>
    </mj-section>
  </mj-body>
</mjml>`

	doc, warnings, err := mgml.Parse(src, mgml.ParseOptions{
		// Optional: resolve mj-include paths from a directory.
		IncludeLoader: mgml.NewLocalLoader("./templates"),
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, w := range warnings {
		log.Println("warning:", w)
	}

	html, err := doc.Render(mgml.RenderOptions{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(html)
}
```

Other include loaders: `NewMemoryLoader` (a map of path to content) and
`NewMultiLoader` (routes by path prefix).

A `Document` also has `Title`, `Preview`, `JSON`, `PrintDense` and
`PrintPretty`. `FromJSON` builds a `Document` from the mrml JSON AST.

## Behaviour notes

- The content of the ending tags `<mj-raw>` (in `mj-body` and in
  `mj-head`), `<mj-text>`, `<mj-button>`, `<mj-table>`,
  `<mj-navbar-link>`, `<mj-social-element>` and `<mj-accordion-text>` is
  copied to the output as it is, as in mjml. It ends at the first
  `</mj-text` (the element's own name, in lowercase) that is not followed
  by a name character; without one the parse fails with `unexpected-eof`.
  So the HTML in it is not checked or repaired: misnested tags
  (`<b><i>x</b></i>`) and an Outlook ghost table opened in one element and
  closed in a later one are accepted; its whitespace stays (content that
  is only whitespace counts as empty, except in `mj-raw`); and a
  self-closing slash stays or is absent as in the source (`<br/>` stays
  `<br/>`, `<br>` stays `<br>`). A self-closing non-void tag such as
  `<div />` or `<span />` also stays as written, and HTML5 browsers read it
  as a start tag: write `<div></div>`. `mj-*` tags inside are text too
  (`<mj-include>` there is not loaded). Self-closing MJML components
  (`<mj-image ... />`, `<mj-spacer />`) are not affected. The text is not
  changed, but `Parse` checks it and warns about author errors (next
  point).
- **Author checks on that content.** `Parse` returns these warnings
  (`Warning.Message` says what is wrong and what to do; the span starts at
  the `<`):
  - `uncompiled-element`: a tag whose name starts with `mj-` (any case),
    such as `<mj-buton>` or an `<mj-include>` (not loaded there). Text in a
    plain comment, in an attribute value or in `<style>` and `<script>` is
    not checked; the markup in an Outlook conditional comment
    (`<!--[if mso]>…<![endif]-->`) is.
  - `broken-html`, with the reason in the message: a `<!--` that is not
    closed (it hides the rest of the email); an Outlook conditional comment
    without its end, or an end without its start, in the same element; a
    ghost table opened or closed in a conditional comment and not matched in
    the same element; a `<` before a letter, `/` or `!` that does not start
    a complete tag (`a < b`, `<3` and `&lt;b` are fine); a self-closing tag
    for a non-void element (`<span/>`, `<div/>`: browsers ignore the
    slash); and `<![CDATA[`. `mj-raw` is not checked for conditional
    comments, as a ghost table may be split over two `mj-raw`. Unclosed or
    misnested formatting tags (`<b>`, `<a>`, `<td>`) are not reported.
  - `ParseOptions.Strict` returns the first of these findings as a
    `*ParseError` (`ErrUncompiledElement` or `ErrBrokenHTML`, with `Message`)
    instead, and an unknown `mj-*` element in a container (for example
    `<mj-buton>` in a column) as an `ErrUnexpectedElement` error instead of
    a warning. The output of a template with no finding is the same.
- `RenderOptions.DisableComments` does not remove the comments inside
  these ending tags: they are part of the content, which is copied as it
  is. (In a document built by `FromJSON`, a `comment` child is still
  removed.)
- HTML elsewhere (directly in `mj-body`, a section or a column) is parsed:
  it must be balanced, and each close tag must name its element (ASCII
  case is ignored: `</P>` closes `<p>`). A close tag that does not gives an
  `unexpected-token` error at the close tag, with `ParseError.Expected`
  (the open element) and `ParseError.Found` (the close tag's name) set:
  `</b> does not close <i>`.
- Limits, with the default when the option is zero:
  `ParseOptions.MaxElementDepth` (64), `MaxIncludeDepth` (8),
  `MaxIncludeBytes` (8 MiB, each include load counted) and
  `RenderOptions.MaxOutputBytes` (32 MiB). `MaxElementDepth` is at most
  `MaxElementDepthCap` (1000) and `MaxIncludeDepth` at most
  `MaxIncludeDepthCap` (100); a larger value uses the cap. Parsing,
  rendering and printing recurse once per level, and the caps keep that
  far below Go's goroutine stack limit, whose overflow kills the program.
- Each `ParseError` has a byte `Span` in the file named by its `Origin`;
  `mgml.LineCol` converts it to a line and column. An error or warning
  about an element starts at its `<`.

## Command-line usage

```bash
mgml render template.mjml -o out.html
```

```text
usage: mgml <command> [flags] [file]

commands:
  render     compile MJML to HTML
  validate   parse only; print warnings and errors
  json       print the JSON AST
  print      print the template as MJML (dense; --pretty to indent)
  from-json  same as "render --from-json"
```

With no file (or `-`), mgml reads standard input. Run `mgml <command> -h` for
the flags of a command. `render` and `validate` take `--strict`: the author
checks above, and an unknown `mj-*` element, are then errors (exit status 1)
and not warnings. Errors and warnings go to standard error, with the
position as line:column in the root template or in the include named:
`mgml: unexpected-token in include "part.mjml" at 3:18: </i> does not close <b>`.
