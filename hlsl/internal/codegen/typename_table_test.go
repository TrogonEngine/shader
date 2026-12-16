package codegen

import (
	"fmt"
	"testing"

	"github.com/trogonengine/shader/ir"
)

// TestTypeNameTables checks that the precomputed vector and matrix names are
// the formatted ones, including for scalars and sizes outside the tables.
func TestTypeNameTables(t *testing.T) {
	clamp := func(s ir.VectorSize) ir.VectorSize {
		if s < 2 || s > 4 {
			return 4
		}
		return s
	}
	var w Writer
	for k := 0; k <= numScalarKinds+1; k++ {
		for width := 0; width <= 9; width++ {
			s := ir.ScalarType{Kind: ir.ScalarKind(k), Width: uint8(width)}
			for size := ir.VectorSize(0); size <= 5; size++ {
				v := ir.VectorType{Size: size, Scalar: s}
				if got, want := vectorTypeToHLSL(v), fmt.Sprintf("%s%d", scalarTypeToHLSL(s), clamp(size)); got != want {
					t.Errorf("vectorTypeToHLSL(%+v) = %q, want %q", v, got, want)
				}
				if got, want := w.vectorTypeName(s, uint8(size)), fmt.Sprintf("%s%d", scalarTypeHLSL(s), size); got != want {
					t.Errorf("vectorTypeName(%+v, %d) = %q, want %q", s, size, got, want)
				}
				for rows := ir.VectorSize(0); rows <= 5; rows++ {
					m := ir.MatrixType{Columns: size, Rows: rows, Scalar: s}
					want := fmt.Sprintf("%s%dx%d", scalarTypeToHLSL(s), clamp(size), clamp(rows))
					if got := matrixTypeToHLSL(m); got != want {
						t.Errorf("matrixTypeToHLSL(%+v) = %q, want %q", m, got, want)
					}
				}
			}
		}
	}
}

// TestBakedName checks the _eN names of baked expressions.
func TestBakedName(t *testing.T) {
	for _, h := range []ir.ExpressionHandle{0, 7, 42, 4294967295} {
		if got, want := bakedName(h), fmt.Sprintf("_e%d", h); got != want {
			t.Errorf("bakedName(%d) = %q, want %q", h, got, want)
		}
	}
}

// TestWriterStringNewline checks that String ends the output with exactly
// one newline.
func TestWriterStringNewline(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"", "\n"},
		{"\n", "\n"},
		{"\n\n", "\n"},
		{"a", "a\n"},
		{"a\n", "a\n"},
		{"a\n\n\n", "a\n"},
		{"a\nb\n\n", "a\nb\n"},
	} {
		var w Writer
		w.Out.WriteString(tt.in)
		if got := w.String(); got != tt.want {
			t.Errorf("String() of %q = %q, want %q", tt.in, got, tt.want)
		}
	}
}
