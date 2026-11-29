package acceptance

import (
	"fmt"

	"github.com/starrhorne/mgml/acceptance/internal/corpus"
)

// Exports for the external test package (selftest_test.go).

// OpResult is the recorded outcome of one op.
type OpResult struct {
	Name   string
	Failed bool
	Msgs   []string
}

type recorder struct {
	failed bool
	msgs   []string
}

func (r *recorder) Helper() {}
func (r *recorder) Errorf(format string, args ...any) {
	r.failed = true
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}
func (r *recorder) Logf(format string, args ...any) {}

// RunCaseOps runs every op of a case against c with a recording reporter.
func RunCaseOps(c Compiler, cs *corpus.Case) []OpResult {
	var out []OpResult
	for _, o := range buildOps(c, cs) {
		r := &recorder{}
		runOp(r, o)
		out = append(out, OpResult{Name: o.name, Failed: r.failed, Msgs: r.msgs})
	}
	return out
}
