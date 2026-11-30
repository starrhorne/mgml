package mgml_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/starrhorne/mgml"
)

type panicLoader struct{}

func (panicLoader) Resolve(string) (string, error) { panic("loader bug") }

func TestParseRecoversPanic(t *testing.T) {
	src := `<mjml><mj-body><mj-include path="a" /></mj-body></mjml>`
	d, ws, err := mgml.Parse(src, mgml.ParseOptions{IncludeLoader: panicLoader{}})
	var pe *mgml.ParseError
	if !errors.As(err, &pe) || pe.Kind != mgml.ErrInternal {
		t.Fatalf("got %v, want a ParseError of kind %s", err, mgml.ErrInternal)
	}
	if !errors.Is(err, mgml.ErrPanic) || !strings.Contains(err.Error(), "loader bug") {
		t.Errorf("error %q must wrap ErrPanic and hold the panic value", err)
	}
	if d != nil || ws != nil {
		t.Error("a recovered Parse must return no document and no warnings")
	}
}

func TestRenderRecoversPanic(t *testing.T) {
	// The zero Document has no root, so rendering it panics inside mgml.
	html, err := new(mgml.Document).Render(mgml.RenderOptions{})
	if !errors.Is(err, mgml.ErrPanic) {
		t.Fatalf("got %v, want an error that wraps ErrPanic", err)
	}
	if html != "" {
		t.Errorf("got html %q, want none", html)
	}
}
