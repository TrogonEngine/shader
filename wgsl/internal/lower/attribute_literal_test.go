package lower

import (
	"testing"

	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/wgsl/internal/parser"
)

// TestPlainAttributeLiteral checks that the fast path of attributeU32 takes
// only literals whose value the module const context gives the same, and
// leaves the rest (errors included) to it.
func TestPlainAttributeLiteral(t *testing.T) {
	tests := []struct {
		text string
		ok   bool
	}{
		{"0", true}, {"1", true}, {"7u", true}, {"15i", true}, {"0u", true}, {"0i", true},
		{"2147483647", true}, {"2147483647i", true}, {"4294967295u", true},
		{"2147483648", false}, {"4294967295", false}, {"2147483648i", false},
		{"4294967296u", false}, {"99999999999999999999u", false},
		{"00", false}, {"01u", false}, {"0x10", false}, {"0x10u", false},
		{"1li", false}, {"1lu", false}, {"u", false}, {"", false},
	}
	for _, tt := range tests {
		lit := &parser.Literal{Kind: parser.TokenIntLiteral, Value: tt.text}
		got, ok := plainAttributeLiteral(lit)
		if ok != tt.ok {
			t.Errorf("plainAttributeLiteral(%q) ok = %v, want %v", tt.text, ok, tt.ok)
			continue
		}
		if !ok {
			continue
		}
		l := &Lowerer{module: &ir.Module{}}
		want, err := l.moduleConstU32(lit)
		if err != nil || got != want {
			t.Errorf("plainAttributeLiteral(%q) = %d, module const context gives %d, %v", tt.text, got, want, err)
		}
	}
	if _, ok := plainAttributeLiteral(&parser.Literal{Kind: parser.TokenFloatLiteral, Value: "1"}); ok {
		t.Error("plainAttributeLiteral took a float literal")
	}
	if _, ok := plainAttributeLiteral(&parser.Ident{Name: "c"}); ok {
		t.Error("plainAttributeLiteral took an identifier")
	}
}
