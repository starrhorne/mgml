package jsonx

import (
	"strings"
	"testing"
)

func TestParseErrors(t *testing.T) {
	bad := []string{"", " ", "{", `{"a":1,}`, `[1,]`, `'a'`, `{} x`, "\"\x01\"", `"\ud800"`, `"\udc00x"`, `1e999`, `01`, `[1 2]`}
	for _, s := range bad {
		if _, err := Parse([]byte(s)); err == nil {
			t.Errorf("Parse(%q) succeeded", s)
		}
	}
	good := []string{`{"a":[1,2.5e3,null,true,false,"x"]}`, ` "😀" `, `-0`}
	for _, s := range good {
		if _, err := Parse([]byte(s)); err != nil {
			t.Errorf("Parse(%q): %v", s, err)
		}
	}
}

func TestDepth(t *testing.T) {
	ok := strings.Repeat("[", 127) + strings.Repeat("]", 127)
	if _, err := Parse([]byte(ok)); err != nil {
		t.Errorf("127 levels: %v", err)
	}
	bad := strings.Repeat("[", 128) + strings.Repeat("]", 128)
	if _, err := Parse([]byte(bad)); err == nil {
		t.Error("128 levels accepted")
	}
}

func TestDuplicates(t *testing.T) {
	v, err := Parse([]byte(`{"a":1,"a":2}`))
	if err != nil || len(v.Obj) != 2 {
		t.Fatalf("%v %v", v, err)
	}
}

func TestAppendString(t *testing.T) {
	got := string(AppendString(nil, "a\"\\\b\t\n\f\r\x01</>é "))
	want := `"a\"\\\b\t\n\f\r\u0001</>é` + " " + `"`
	if got != want {
		t.Errorf("got %s want %s", got, want)
	}
}
