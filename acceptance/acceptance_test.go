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
	// Corpus load problems fail in their own "load" subtests (see Run).
	// Cases the fake could not index (e.g. two cases with the same input
	// and loader but disagreeing expectations) fail here; they are also
	// reported per case by TestCorpusIntegrity.
	for _, p := range c.Skipped() {
		t.Errorf("%v", p)
	}
	acceptance.Run(t, c)
}
