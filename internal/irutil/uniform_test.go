// SPDX-License-Identifier: MIT

package irutil_test

import (
	"testing"

	"github.com/trogonengine/shader/internal/irutil"
	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/wgsl"
)

// TestNonUniformBindingArrayIndex checks the index of each binding array access
// in shaders that reach it in the ways a material shader does.
func TestNonUniformBindingArrayIndex(t *testing.T) {
	const head = `
enable wgpu_binding_array;
struct U { i: u32 }
@group(0) @binding(0) var maps: binding_array<texture_2d<f32>, 8>;
@group(0) @binding(1) var<uniform> u: U;
@group(0) @binding(2) var<storage, read> table: array<u32>;
@group(0) @binding(3) var<storage, read_write> scratch: array<u32>;
var<private> current: u32;
fn next(i: u32) -> u32 { return i + 1u; }
`
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"constant", "return textureLoad(maps[3], vec2(0), 0);", false},
		{"uniform", "return textureLoad(maps[u.i + 1u], vec2(0), 0);", false},
		{"table of uniform", "return textureLoad(maps[table[u.i]], vec2(0), 0);", false},
		{"input", "return textureLoad(maps[slot], vec2(0), 0);", true},
		{"table of input", "return textureLoad(maps[table[slot]], vec2(0), 0);", true},
		{"local variable", "var i = 0u; i = slot; return textureLoad(maps[i], vec2(0), 0);", true},
		{"private variable", "current = slot; return textureLoad(maps[current], vec2(0), 0);", true},
		{"call", "return textureLoad(maps[next(slot)], vec2(0), 0);", true},
		{"math", "return textureLoad(maps[min(slot, 7u)], vec2(0), 0);", true},
		{"written buffer", "return textureLoad(maps[scratch[0]], vec2(0), 0);", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := head + "@fragment fn main(@location(0) @interpolate(flat) slot: u32) -> @location(0) vec4<f32> {" + tc.body + "}"
			m, _, err := wgsl.Parse(src, wgsl.ParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			fn := &m.EntryPoints[0].Function
			found := false
			for _, e := range fn.Expressions {
				var base, index ir.ExpressionHandle
				switch k := e.Kind.(type) {
				case ir.ExprAccess:
					base, index = k.Base, k.Index
				case ir.ExprAccessIndex:
					g, ok := fn.Expressions[k.Base].Kind.(ir.ExprGlobalVariable)
					if ok && m.GlobalVariables[g.Variable].Name == "maps" {
						found = true // a constant index is uniform by construction
					}
					continue
				default:
					continue
				}
				g, ok := fn.Expressions[base].Kind.(ir.ExprGlobalVariable)
				if !ok || m.GlobalVariables[g.Variable].Name != "maps" {
					continue
				}
				found = true
				if got := irutil.NonUniform(m, fn, index); got != tc.want {
					t.Errorf("NonUniform = %t, want %t", got, tc.want)
				}
			}
			if !found {
				t.Fatal("no access to the binding array")
			}
		})
	}
}
