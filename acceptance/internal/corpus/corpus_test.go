package corpus

import (
	"strings"
	"testing"
)

func TestManifestValidation(t *testing.T) {
	valid := []struct {
		json      string
		jsonInput bool
	}{
		{`{}`, false},
		{`{"description":"d","renders":[{"name":"a"},{"name":"b-2","options":{"disable_comments":true,"fonts":{}}}]}`, false},
		{`{"loader":{"type":"multi","routes":[{"prefix":"","loader":{"type":"noop"}},{"prefix":"f","loader":{"type":"local","root":"files/x"}}]}}`, false},
		{`{"loader":{"type":"custom","files":{"a":"b"},"files_from":{}}}`, false},
		{`{"expect":"error","error":{"kind":"include-load","origin":{"include":false},"span":[1,2],"path":"p","reason":"not-found"}}`, false},
		{`{"expect":"error","error":{"kind":"unexpected-element","origin":{"include":true,"path":"a.mjml"},"span_unchecked":"nested include"}}`, false},
		{`{"expect":"error","error":{"kind":"depth-limit","origin":{"include":false}}}`, false},
		{`{"expect":"error","error":{"kind":"invalid-json"}}`, true},
		{`{"compare":{"mode":"structural","reason":"why"}}`, false},
		{`{"expect":"render-error"}`, false},
		{`{"expect":"render-error","renders":[{"name":"default"},{"name":"nocomments","options":{"disable_comments":true}}]}`, false},
		{`{"expect":"render-error"}`, true},
	}
	for _, v := range valid {
		m, err := DecodeManifest([]byte(v.json))
		if err != nil {
			t.Errorf("%s: decode: %v", v.json, err)
			continue
		}
		if probs := m.Validate(v.jsonInput); len(probs) > 0 {
			t.Errorf("%s: unexpected problems %v", v.json, probs)
		}
	}

	invalid := []struct {
		json      string
		jsonInput bool
		want      string
	}{
		{`{"bogus":1}`, false, "unknown field"},
		{`{"loader":{"type":"local","root":"x","files":{}}}`, false, `"files" is not allowed`},
		{`{} {}`, false, "trailing data"},
		{`null`, false, "JSON object"},
		{`{"expect":"maybe"}`, false, "expect"},
		{`{"expect":"error"}`, false, "error: required"},
		{`{"expect":"render-error","error":{"kind":"syntax","origin":{"include":false}}}`, false, "only allowed when expect"},
		{`{"expect":"render-error","compare":{"mode":"exact"}}`, false, "compare: not allowed"},
		{`{"error":{"kind":"syntax","origin":{"include":false}}}`, false, "only allowed when expect"},
		{`{"renders":[]}`, false, "must not be empty"},
		{`{"renders":[{"name":"A"}]}`, false, "must match"},
		{`{"renders":[{"name":"a"},{"name":"a"}]}`, false, "duplicate"},
		{`{"renders":[{"name":"a","options":{"social_icon_origin":""}}]}`, false, "social_icon_origin"},
		{`{"renders":[{"name":"a","options":{"bogus":1}}]}`, false, "unknown field"},
		{`{"compare":{"mode":"structural"}}`, false, "reason"},
		{`{"compare":{"mode":"fuzzy"}}`, false, "compare.mode"},
		{`{"loader":{"type":"local"}}`, false, "requires \"root\""},
		{`{"loader":{"type":"local","root":"../x"}}`, false, "relative path"},
		{`{"loader":{"type":"memory","files_from":{"a":"/abs"}}}`, false, "relative path"},
		{`{"loader":{"type":"memory","files":{"a":"x"},"files_from":{"a":"f"}}}`, false, "both"},
		{`{"loader":{"type":"http"}}`, false, "unknown loader type"},
		{`{"loader":{"type":"multi","routes":[{"loader":{"type":"noop"}}]}}`, false, "prefix"},
		{`{"loader":{"type":"noop"}}`, true, "not allowed for input.json"},
		{`{"expect":"error","error":{"kind":"syntax"}}`, false, "origin: required"},
		{`{"expect":"error","error":{"kind":"syntax","origin":{"include":false},"span":[1,2]}}`, false, "has no position"},
		{`{"expect":"error","error":{"kind":"unexpected-token","origin":{"include":false},"span":[1,2],"span_unchecked":"x"}}`, false, "not both"},
		{`{"expect":"error","error":{"kind":"unexpected-token","origin":{"include":false},"span":[3,2]}}`, false, "start 3 > end 2"},
		{`{"expect":"error","error":{"kind":"unexpected-token","origin":{"include":true}}}`, false, "origin.path"},
		{`{"expect":"error","error":{"kind":"missing-attribute","origin":{"include":false}}}`, false, "attribute: required"},
		{`{"expect":"error","error":{"kind":"unexpected-token","origin":{"include":false},"attribute":"x"}}`, false, "attribute: only allowed"},
		{`{"expect":"error","error":{"kind":"unsupported-include","origin":{"include":false},"include_type":"css"}}`, false, "include_type"},
		{`{"expect":"error","error":{"kind":"include-load","origin":{"include":false},"path":"p","reason":"gone"}}`, false, "error.reason"},
		{`{"expect":"error","error":{"kind":"invalid-json"}}`, false, "unknown kind"},
		{`{"expect":"error","error":{"kind":"syntax","origin":{"include":false}}}`, true, "invalid-json"},
		{`{"expect":"error","error":{"kind":"no-root-element","origin":{"include":true,"path":"a"}}}`, false, "always at the root"},
		{`{"expect":"error","renders":[{"name":"a"}],"error":{"kind":"syntax","origin":{"include":false}}}`, false, "renders: not allowed"},
	}
	for _, v := range invalid {
		m, err := DecodeManifest([]byte(v.json))
		var msg string
		if err != nil {
			msg = err.Error()
		} else {
			msg = strings.Join(m.Validate(v.jsonInput), "; ")
		}
		if !strings.Contains(msg, v.want) {
			t.Errorf("%s: problems %q do not mention %q", v.json, msg, v.want)
		}
	}
}

func TestDigests(t *testing.T) {
	a := DigestMap(map[string]string{"a": "bc"})
	b := DigestMap(map[string]string{"ab": "c"})
	if a == b {
		t.Error("map digest must not be ambiguous")
	}
	if DigestMulti([]RouteDigest{{"x", DigestNoop}, {"", a}}) == DigestMulti([]RouteDigest{{"", a}, {"x", DigestNoop}}) {
		t.Error("multi digest must depend on route order")
	}
	if d, err := DigestLocal(t.TempDir() + "/missing"); err != nil || d != DigestLocalMissing {
		t.Errorf("missing root: %q, %v", d, err)
	}
	if _, err := MapLoader(nil).Resolve("x"); err == nil {
		t.Error("MapLoader miss must fail")
	}
}
