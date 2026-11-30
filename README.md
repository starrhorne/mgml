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
the flags of a command.
