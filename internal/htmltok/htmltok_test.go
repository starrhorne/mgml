package htmltok

import (
	"fmt"
	"strings"
	"testing"
)

func tokens(src string) (string, error) {
	t := New(src)
	var out []string
	for {
		tok, ok, err := t.Next()
		if err != nil {
			return strings.Join(out, " "), err
		}
		if !ok {
			return strings.Join(out, " "), nil
		}
		out = append(out, fmt.Sprintf("%s[%d,%d]", tok.Kind, tok.Span.Start, tok.Span.End))
	}
}

func TestBasic(t *testing.T) {
	got, err := tokens(`<mjml a="1" b><x:y/>hi<!--c--></mjml>`)
	if err != nil {
		t.Fatal(err)
	}
	want := "ElementStart[0,5] Attribute[6,11] Attribute[12,13] ElementEndOpen[13,14] ElementStart[14,18] ElementEndEmpty[18,20] Text[20,22] Comment[22,30] ElementClose[30,37]"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestConditional(t *testing.T) {
	got, err := tokens(`<a><!--[if mso]><![endif]--><!--[if !mso]><!--><!--<![endif]--></a>`)
	if err != nil {
		t.Fatal(err)
	}
	want := "ElementStart[0,2] ElementEndOpen[2,3] CondCommentStart[3,16] CondCommentEnd[16,28] CondCommentStart[28,47] CondCommentEnd[47,63] ElementClose[63,67]"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{"<mjml ", "<mjml a=", `<a b="1"c="2">`, "<a>x</a>y", "<a><!-- a -- b --></a>", "<a><!-- a ---></a>", "< a>", "<a>\x01</a>", "<a>]]></a>", "<a><!--[if x</a>", "<a>x</a><b/>"} {
		if _, err := tokens(src); err == nil {
			t.Errorf("%q: no error", src)
		}
	}
	for _, src := range []string{"<mjml", "<mjml a", "<a><br></a>x"} {
		if _, err := tokens(src); err != nil {
			t.Errorf("%q: %v", src, err)
		}
	}
}

func TestBOMAndDecl(t *testing.T) {
	got, _ := tokens("\xEF\xBB\xBF<a/>")
	if got != "ElementStart[3,5] ElementEndEmpty[5,7]" {
		t.Error(got)
	}
	got, err := tokens(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<!DOCTYPE html><a/>")
	if err != nil || !strings.HasPrefix(got, "Declaration[0,38] Doctype[39,54]") {
		t.Error(got, err)
	}
	got, err = tokens(`<a><![CDATA[x < y]]><?php echo 1; ?></a>`)
	if err != nil || got != "ElementStart[0,2] ElementEndOpen[2,3] Cdata[3,20] ProcessingInstruction[20,36] ElementClose[36,40]" {
		t.Error(got, err)
	}
}

func TestFragment(t *testing.T) {
	tz := NewFragment("<a></br>x</a>y", 8)
	var kinds []string
	for {
		tok, ok, err := tz.Next()
		if err != nil || !ok {
			break
		}
		kinds = append(kinds, tok.Kind.String())
	}
	if strings.Join(kinds, " ") != "Text ElementClose Text" {
		t.Error(kinds)
	}
}
