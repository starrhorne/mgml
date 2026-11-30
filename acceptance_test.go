package mgml_test

import (
	"fmt"
	"testing"

	"github.com/starrhorne/mgml"
	"github.com/starrhorne/mgml/acceptance"
)

type adapter struct{}

func recoverTo(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("PANIC: %v", r)
	}
}

func (adapter) Parse(src string, o mgml.ParseOptions) (doc acceptance.Document, w []mgml.Warning, err error) {
	defer recoverTo(&err)
	d, w, err := mgml.Parse(src, o)
	if err != nil {
		return nil, nil, err
	}
	return safeDoc{d}, w, nil
}

func (adapter) FromJSON(data []byte) (doc acceptance.Document, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: PANIC: %v", mgml.ErrInvalidJSON, r)
		}
	}()
	d, err := mgml.FromJSON(data)
	if err != nil {
		return nil, err
	}
	return safeDoc{d}, nil
}

func (adapter) MemoryLoader(m map[string]string) mgml.IncludeLoader { return mgml.NewMemoryLoader(m) }
func (adapter) LocalLoader(root string) mgml.IncludeLoader          { return mgml.NewLocalLoader(root) }
func (adapter) MultiLoader(r []mgml.LoaderRoute) mgml.IncludeLoader {
	return mgml.NewMultiLoader(r)
}

// safeDoc recovers panics so one bug does not kill the run.
type safeDoc struct{ d *mgml.Document }

func panicString(s *string) {
	if r := recover(); r != nil {
		*s = fmt.Sprintf("PANIC: %v", r)
	}
}

func (s safeDoc) Render(o mgml.RenderOptions) (out string, err error) {
	defer recoverTo(&err)
	return s.d.Render(o)
}

func (s safeDoc) Title() (out string, ok bool) {
	defer panicString(&out)
	return s.d.Title()
}

func (s safeDoc) Preview() (out string, ok bool) {
	defer panicString(&out)
	return s.d.Preview()
}

func (s safeDoc) JSON() (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out = []byte(fmt.Sprintf("PANIC: %v", r))
		}
	}()
	return s.d.JSON()
}

func (s safeDoc) PrintDense() (out string) {
	defer panicString(&out)
	return s.d.PrintDense()
}

func (s safeDoc) PrintPretty() (out string) {
	defer panicString(&out)
	return s.d.PrintPretty()
}

func TestAcceptance(t *testing.T) { acceptance.Run(t, adapter{}) }
