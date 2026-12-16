package codegen

import (
	"testing"

	"github.com/trogonengine/shader/ir"
)

// TestTypeNameTables checks that the precomputed vector and matrix names are
// the formatted ones, including for scalars and sizes outside the tables.
func TestTypeNameTables(t *testing.T) {
	for k := 0; k <= numScalarKinds+1; k++ {
		for width := 0; width <= 9; width++ {
			s := ir.ScalarType{Kind: ir.ScalarKind(k), Width: uint8(width)}
			for size := ir.VectorSize(0); size <= 5; size++ {
				v := ir.VectorType{Size: size, Scalar: s}
				if got, want := vectorTypeName(v), formatVectorTypeName(v); got != want {
					t.Errorf("vectorTypeName(%+v) = %q, want %q", v, got, want)
				}
				for rows := ir.VectorSize(0); rows <= 5; rows++ {
					m := ir.MatrixType{Columns: size, Rows: rows, Scalar: s}
					if got, want := matrixTypeName(m), formatMatrixTypeName(m); got != want {
						t.Errorf("matrixTypeName(%+v) = %q, want %q", m, got, want)
					}
				}
			}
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
