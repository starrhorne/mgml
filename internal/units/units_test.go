package units

import "testing"

func TestParseF32(t *testing.T) {
	ok := map[string]float32{"5.": 5, ".5": 0.5, "+1": 1, "-2.5e1": -25, "10": 10, "1E2": 100}
	for s, want := range ok {
		got, k := ParseF32(s)
		if !k || got != want {
			t.Errorf("ParseF32(%q) = %v,%v want %v", s, got, k, want)
		}
	}
	for _, s := range []string{"", " 10", "1_0", "0x10", ".", "e5", "1e", "abc", "10 "} {
		if _, k := ParseF32(s); k {
			t.Errorf("ParseF32(%q) accepted", s)
		}
	}
	for _, s := range []string{"inf", "-Infinity", "NaN"} {
		if _, k := ParseF32(s); !k {
			t.Errorf("ParseF32(%q) rejected", s)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := map[float32]string{600: "600", 100.0 / 3: "33.333332", 0.1: "0.1", 1e21: "1000000000000000000000"}
	for v, want := range cases {
		if got := FormatF32(v); got != want {
			t.Errorf("FormatF32(%v) = %q want %q", v, got, want)
		}
	}
}

func TestPixelSpacing(t *testing.T) {
	if _, ok := ParsePixel("0.0"); ok {
		t.Error("0.0 must fail")
	}
	if p, ok := ParsePixel("0"); !ok || p != 0 {
		t.Error("0 must parse")
	}
	if p, ok := ParsePixel("10px"); !ok || p != 10 {
		t.Error("10px")
	}
	if s, ok := ParseSpacing("1px 2px 3px"); !ok || s != (Spacing{1, 2, 3, 2}) {
		t.Errorf("spacing %v", s)
	}
	if _, ok := ParseSpacing("1px  2px"); ok {
		t.Error("double space must fail")
	}
	if s, _ := ParseSize("200"); s.String() != "200" || s.Kind != SizeRaw {
		t.Error("raw")
	}
}
