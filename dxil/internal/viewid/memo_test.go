package viewid

import (
	"reflect"
	"testing"

	"github.com/trogonengine/shader/ir"
)

// A Memo answers the second question about the same signature from the first,
// and a question about another signature by a new analysis.
func TestMemo(t *testing.T) {
	mod := makeBasicMod()
	value := ir.ExpressionHandle(0)
	ep := &ir.EntryPoint{Stage: ir.StageFragment, Function: ir.Function{
		Arguments:   []ir.FunctionArgument{{Name: "c", Type: 2, Binding: scalarBinding(0)}},
		Result:      &ir.FunctionResult{Type: 2, Binding: scalarBinding(0)},
		Expressions: []ir.Expression{{Kind: ir.ExprFunctionArgument{Index: 0}}},
		Body:        ir.Block{{Kind: ir.StmtReturn{Value: &value}}},
	}}
	types := typesOf(t, mod, ep)
	row := func(r uint32) []SigElement { return []SigElement{{NumChannels: 4, VectorRow: r}} }

	var memo Memo
	first := memo.Analyze(mod, ep, types, row(0), row(0))
	if again := memo.Analyze(mod, ep, types, row(0), row(0)); again != first {
		t.Error("the same signature was analyzed twice")
	}
	other := memo.Analyze(mod, ep, types, row(1), row(0))
	if want := Analyze(mod, ep, types, row(1), row(0)); !reflect.DeepEqual(other, want) {
		t.Errorf("another signature: got %+v, want %+v", other, want)
	}
	if reflect.DeepEqual(first, other) {
		t.Error("the two signatures give the same result, so the test shows nothing")
	}
}
