package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const casesDir = "../../acceptance/testdata/cases"

func runCLI(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func golden(t *testing.T, caseID, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(casesDir, caseID, "golden", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRenderMatchesGolden(t *testing.T) {
	input := filepath.Join(casesDir, "sample/basic/input.mjml")
	want := golden(t, "sample/basic", "render.default.html")

	code, out, errOut := runCLI(t, "", "render", input)
	if code != 0 || out != want {
		t.Fatalf("render file: code %d, stderr %q, output matches golden: %v", code, errOut, out == want)
	}

	src, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	code, out, _ = runCLI(t, string(src), "render")
	if code != 0 || out != want {
		t.Fatalf("render stdin: code %d, output matches golden: %v", code, out == want)
	}
}

func TestJSONPrintAndFromJSON(t *testing.T) {
	const id = "sample/basic"
	input := filepath.Join(casesDir, id, "input.mjml")

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"json", input}, golden(t, id, "ast.json")},
		{[]string{"print", input}, golden(t, id, "print.dense.mjml")},
		{[]string{"print", "--pretty", input}, golden(t, id, "print.pretty.mjml")},
	} {
		code, out, errOut := runCLI(t, "", tc.args...)
		if code != 0 || out != tc.want {
			t.Errorf("%v: code %d, stderr %q, output matches golden: %v", tc.args, code, errOut, out == tc.want)
		}
	}

	ast := golden(t, id, "ast.json")
	want := golden(t, id, "render.default.html")
	for _, args := range [][]string{{"from-json"}, {"render", "--from-json"}} {
		code, out, errOut := runCLI(t, ast, args...)
		if code != 0 || out != want {
			t.Errorf("%v: code %d, stderr %q, output matches golden: %v", args, code, errOut, out == want)
		}
	}
	if code, _, _ := runCLI(t, "{", "from-json"); code != 1 {
		t.Errorf("invalid JSON: code %d, want 1", code)
	}
}

func TestValidateWarningsAndErrors(t *testing.T) {
	input := filepath.Join(casesDir, "warnings/duplicate-attribute-mj-text/input.mjml")
	code, out, errOut := runCLI(t, "", "validate", input)
	if code != 0 || out != "" {
		t.Fatalf("validate: code %d, stdout %q", code, out)
	}
	if want := "mgml: warning: duplicate-attribute in root template at 5:34\n"; errOut != want {
		t.Fatalf("validate stderr = %q, want %q", errOut, want)
	}

	code, _, errOut = runCLI(t, "<mjml><mj-body>", "validate")
	if code != 1 || !strings.Contains(errOut, "unexpected-eof") {
		t.Fatalf("broken template: code %d, stderr %q", code, errOut)
	}
}

func TestIncludes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("part.mjml", `<mj-section><mj-column><mj-text>from include</mj-text></mj-column></mj-section>`)
	tmpl := `<mjml><mj-body><mj-include path="part.mjml" /></mj-body></mjml>`
	write("main.mjml", tmpl)

	// Relative to the input file's directory.
	code, out, errOut := runCLI(t, "", "render", filepath.Join(dir, "main.mjml"))
	if code != 0 || !strings.Contains(out, "from include") {
		t.Fatalf("include from file dir: code %d, stderr %q", code, errOut)
	}
	// From stdin with an explicit root.
	code, out, errOut = runCLI(t, tmpl, "render", "--include-root", dir)
	if code != 0 || !strings.Contains(out, "from include") {
		t.Fatalf("include with --include-root: code %d, stderr %q", code, errOut)
	}
	// A missing include is an error.
	code, _, errOut = runCLI(t, `<mjml><mj-body><mj-include path="nope.mjml" /></mj-body></mjml>`, "render", "--include-root", dir)
	if code != 1 || !strings.Contains(errOut, "include-load") {
		t.Fatalf("missing include: code %d, stderr %q", code, errOut)
	}
}

func TestRenderFlags(t *testing.T) {
	tmpl := `<mjml><mj-body><mj-section><mj-column><!-- note --><mj-text font-family="Inter, Lato">x</mj-text></mj-column></mj-section></mj-body></mjml>`

	_, out, _ := runCLI(t, tmpl, "render")
	if !strings.Contains(out, "<!-- note -->") || !strings.Contains(out, "family=Lato") {
		t.Fatalf("default render lacks the comment or the Lato font")
	}
	_, out, _ = runCLI(t, tmpl, "render", "--disable-comments", "--font", "Inter=https://f/inter.css")
	if strings.Contains(out, "<!-- note -->") {
		t.Errorf("--disable-comments kept the comment")
	}
	if !strings.Contains(out, "https://f/inter.css") || !strings.Contains(out, "family=Lato") {
		t.Errorf("--font did not add Inter on top of the defaults")
	}
	_, out, _ = runCLI(t, tmpl, "render", "--no-default-fonts", "--font", "Inter=https://f/inter.css")
	if !strings.Contains(out, "https://f/inter.css") || strings.Contains(out, "family=Lato") {
		t.Errorf("--no-default-fonts kept the default fonts")
	}

	social := `<mjml><mj-body><mj-section><mj-column><mj-social><mj-social-element name="github" /></mj-social></mj-column></mj-section></mj-body></mjml>`
	_, out, _ = runCLI(t, social, "render", "--social-icon-origin", "https://icons.example/")
	if !strings.Contains(out, "https://icons.example/github.png") {
		t.Errorf("--social-icon-origin not used")
	}
}

func TestOutputFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.html")
	input := filepath.Join(casesDir, "sample/basic/input.mjml")
	code, out, errOut := runCLI(t, "", "render", "-o", path, input)
	if code != 0 || out != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != golden(t, "sample/basic", "render.default.html") {
		t.Fatalf("output file does not match the golden (err %v)", err)
	}
}

func TestUsage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{nil, 2},
		{[]string{"help"}, 0},
		{[]string{"bogus"}, 2},
		{[]string{"render", "a", "b"}, 2},
		{[]string{"render", "--nope"}, 2},
		{[]string{"render", "--font", "noequals"}, 2},
		{[]string{"render", "-h"}, 0},
		{[]string{"render", "/does/not/exist.mjml"}, 1},
	} {
		if code, _, _ := runCLI(t, "", tc.args...); code != tc.code {
			t.Errorf("%v: code %d, want %d", tc.args, code, tc.code)
		}
	}
}

func TestRenderInlineStyle(t *testing.T) {
	tmpl := `<mjml><mj-head><mj-style inline="inline">.x { color: green; } @media (max-width: 480px) { .x { color: red; } }</mj-style>` +
		`<mj-style>.n { color: blue; }</mj-style></mj-head>` +
		`<mj-body><mj-section><mj-column><mj-text><p class="x">a</p><p class="n">b</p></mj-text></mj-column></mj-section></mj-body></mjml>`
	path := filepath.Join(t.TempDir(), "inline.mjml")
	if err := os.WriteFile(path, []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, "", "render", path)
	if code != 0 || errOut != "" {
		t.Fatalf("render: code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		`<p class="x" style="color: green;">a</p>`,
		`<p class="n">b</p>`,
		`<style type="text/css">.n { color: blue; }</style>`,
		`@media (max-width: 480px)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("render output lacks %q", want)
		}
	}
	// No warning for the inline style.
	if code, _, errOut := runCLI(t, tmpl, "validate"); code != 0 || errOut != "" {
		t.Errorf("validate: code %d, stderr %q", code, errOut)
	}
	// The JSON form keeps the inline attribute, so it renders the same.
	_, js, _ := runCLI(t, tmpl, "json")
	if code, out2, errOut := runCLI(t, js, "from-json"); code != 0 || out2 != out {
		t.Errorf("from-json: code %d, stderr %q, same output: %v", code, errOut, out2 == out)
	}
	// An inlining failure (the inliner's 16 MiB input limit) is exit code 1.
	big := `<mjml><mj-head><mj-style inline="inline">p { color: green; }</mj-style></mj-head><mj-body><mj-raw>` +
		strings.Repeat("a", 17<<20) + `</mj-raw></mj-body></mjml>`
	code, out, errOut = runCLI(t, big, "render")
	if code != 1 || out != "" || !strings.Contains(errOut, "CSS inlining failed") {
		t.Errorf("too large: code %d, %d bytes out, stderr %.200q", code, len(out), errOut)
	}
}

// TestPositions checks that errors and warnings give line:column, in the
// root template or in the include they are in.
func TestPositions(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("bad.mjml", "<mj-section>\n  <mj-column>\n    <section><b>é</i></section>\n  </mj-column>\n</mj-section>")
	write("warn.mjml", "<mj-section>\n  <mj-column>\n    <mj-text color=\"red\" color=\"blue\">x</mj-text>\n  </mj-column>\n</mj-section>")
	body := func(s string) string { return "<mjml>\n  <mj-body>\n" + s + "\n  </mj-body>\n</mjml>" }
	for _, tc := range []struct {
		name, src, want string
		code            int
	}{
		{"eof", "<mjml>\n  <mj-body>", "mgml: unexpected-eof in root template at 2:3\n", 1},
		{"wrong close tag", body("    <section>\t<b>x</i></section>"),
			"mgml: unexpected-token in root template at 3:19: </i> does not close <b>\n", 1},
		{"missing attribute", body("    <mj-include />"),
			"mgml: missing-attribute \"path\" in root template at 3:5\n", 1},
		// Column 18 (byte 19 of the line): the é before </i> is one column.
		{"error in an include", body(`    <mj-include path="bad.mjml" />`),
			"mgml: unexpected-token in include \"bad.mjml\" at 3:18: </i> does not close <b>\n", 1},
		{"warning in an include", body(`    <mj-include path="warn.mjml" />`),
			"mgml: warning: duplicate-attribute in include \"warn.mjml\" at 3:26\n", 0},
		{"include not found", body(`    <mj-include path="nope.mjml" />`),
			"mgml: include-load in root template at 3:5: cannot load include \"nope.mjml\": not-found: ", 1},
	} {
		code, _, errOut := runCLI(t, tc.src, "validate", "--include-root", dir)
		// The last message ends with the loader's cause, which names the
		// temporary directory.
		if code != tc.code || !strings.HasPrefix(errOut, tc.want) || !strings.HasSuffix(tc.want, ": ") && errOut != tc.want {
			t.Errorf("%s: code %d, stderr %q; want code %d, %q", tc.name, code, errOut, tc.code, tc.want)
		}
	}
}

func TestStrictFlag(t *testing.T) {
	tmpl := "<mjml>\n<mj-body>\n<mj-text>a <mj-buton>b</mj-buton></mj-text>\n</mj-body>\n</mjml>"
	// Without the flag: a warning with its message, exit 0.
	for _, cmd := range []string{"validate", "render"} {
		code, _, errOut := runCLI(t, tmpl, cmd)
		want := "mgml: warning: uncompiled-element in root template at 3:12: <mj-buton> inside <mj-text> is copied to the email as written; MJML elements are not allowed in HTML content\n"
		if code != 0 || errOut != want {
			t.Errorf("%s: code %d, stderr %q", cmd, code, errOut)
		}
		// With the flag: an error, exit 1, no output.
		code, out, errOut := runCLI(t, tmpl, cmd, "--strict")
		want = "mgml: uncompiled-element in root template at 3:12: <mj-buton> inside <mj-text> is copied to the email as written; MJML elements are not allowed in HTML content\n"
		if code != 1 || out != "" || errOut != want {
			t.Errorf("%s --strict: code %d, stdout %q, stderr %q", cmd, code, out, errOut)
		}
	}
	// A clean template renders the same with and without the flag.
	clean := "<mjml><mj-body><mj-text>a</mj-text></mj-body></mjml>"
	_, a, _ := runCLI(t, clean, "render")
	code, b, errOut := runCLI(t, clean, "render", "--strict")
	if code != 0 || a != b || errOut != "" {
		t.Errorf("clean: code %d, same output %v, stderr %q", code, a == b, errOut)
	}
	// The flag is only for render and validate.
	if code, _, _ := runCLI(t, clean, "print", "--strict"); code != 2 {
		t.Errorf("print --strict: code %d, want 2", code)
	}
}
