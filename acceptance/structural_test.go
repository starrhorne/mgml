package acceptance

import (
	"strings"
	"testing"
)

const structBase = `<!doctype html><html><head><style type="text/css">
.a { color:red; }
.b { color:blue; }
</style></head><body><!--[if mso | IE]><table role="presentation"><tr><td><![endif]--><div class="x y" style="color:red;margin:0 auto" id="m">Hello  world</div><!--[if !mso]><!--><p>v</p><!--<![endif]--><!-- note --><br /></body></html>`

func TestStructuralEqual(t *testing.T) {
	equal := map[string]string{
		"identical":           structBase,
		"attribute reorder":   strings.Replace(structBase, `class="x y" style="color:red;margin:0 auto" id="m"`, `id="m" style="color:red;margin:0 auto" class="x y"`, 1),
		"class reorder":       strings.Replace(structBase, `class="x y"`, `class="y  x"`, 1),
		"style spacing":       strings.Replace(structBase, `style="color:red;margin:0 auto"`, `style="color: red; margin: 0 auto;"`, 1),
		"text whitespace run": strings.Replace(structBase, "Hello  world", "Hello \n\t world", 1),
		"css whitespace":      strings.Replace(structBase, ".a { color:red; }\n", ".a  {\n  color:red;  }\n", 1),
		"single quotes":       strings.Replace(structBase, `id="m"`, `id='m'`, 1),
	}
	for name, got := range equal {
		if err := structuralEqual(structBase, got); err != nil {
			t.Errorf("%s: want equal, got %v", name, err)
		}
	}
	unequal := map[string]string{
		"css rule reorder":         strings.Replace(structBase, ".a { color:red; }\n.b { color:blue; }", ".b { color:blue; }\n.a { color:red; }", 1),
		"style declaration order":  strings.Replace(structBase, `style="color:red;margin:0 auto"`, `style="margin:0 auto;color:red"`, 1),
		"whitespace removed":       strings.Replace(structBase, "Hello  world", "Helloworld", 1),
		"whitespace added":         strings.Replace(structBase, "<br />", " <br />", 1),
		"attribute value":          strings.Replace(structBase, `id="m"`, `id="n"`, 1),
		"attribute missing":        strings.Replace(structBase, ` id="m"`, ``, 1),
		"attribute extra":          strings.Replace(structBase, ` id="m"`, ` id="m" dir="ltr"`, 1),
		"condition changed":        strings.Replace(structBase, "[if mso | IE]", "[if mso]", 1),
		"revealed form changed":    strings.Replace(structBase, "<!--[if !mso]><!-->", "<!--[if !mso]>", 1),
		"comment changed":          strings.Replace(structBase, "<!-- note -->", "<!-- other -->", 1),
		"element order":            strings.Replace(structBase, "<!-- note --><br />", "<br /><!-- note -->", 1),
		"tag name":                 strings.Replace(structBase, "<p>v</p>", "<span>v</span>", 1),
		"self closing":             strings.Replace(structBase, "<br />", "<br>", 1),
		"class token changed":      strings.Replace(structBase, `class="x y"`, `class="x z"`, 1),
		"truncated":                structBase[:len(structBase)-7],
		"style declaration value":  strings.Replace(structBase, `color:red;margin`, `color:green;margin`, 1),
		"doctype":                  strings.Replace(structBase, "<!doctype html>", "<!DOCTYPE html>", 1),
		"text changed":             strings.Replace(structBase, "Hello", "Hallo", 1),
		"css declaration changed":  strings.Replace(structBase, "color:blue", "color:navy", 1),
		"unterminated output":      structBase + "<!--",
		"extra trailing text node": structBase + "\n",
	}
	for name, got := range unequal {
		if got == structBase {
			t.Fatalf("%s: test mutation did not apply", name)
		}
		if err := structuralEqual(structBase, got); err == nil {
			t.Errorf("%s: want a difference, got equal", name)
		}
	}
}

func TestDescribeMismatch(t *testing.T) {
	if msg := describeMismatch([]byte("abc"), []byte("abc")); msg != "" {
		t.Errorf("equal inputs: got %q", msg)
	}
	msg := describeMismatch([]byte("line1\nabcdef"), []byte("line1\nabXdef"))
	for _, s := range []string{"want 12, got 12", "byte 8", "line 2, column 3", `"cdef"`, `"Xdef"`} {
		if !strings.Contains(msg, s) {
			t.Errorf("report %q lacks %q", msg, s)
		}
	}
	if msg := describeMismatch([]byte("abc"), []byte("abc ")); !strings.Contains(msg, "byte 3") {
		t.Errorf("suffix difference: %q", msg)
	}
}
