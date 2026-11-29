package acceptance_test

import (
	"testing"

	"github.com/starrhorne/mgml/acceptance"
	"github.com/starrhorne/mgml/acceptance/fake"
)

// TestAcceptance runs the whole corpus against the golden-backed fake. It
// proves the harness and the goldens agree; the real port runs the same
// suite with acceptance.Run(t, itsAdapter).
func TestAcceptance(t *testing.T) {
	c, err := fake.New(acceptance.DefaultCasesDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.Problems() {
		t.Logf("%v", p) // the affected cases fail in their own subtests
	}
	acceptance.Run(t, c)
}
