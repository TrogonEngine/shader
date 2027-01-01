package dxil

import "testing"

// A vector local that is stored to once is resolved without memory, unless a
// load runs before the store. That load reads zero. It took the stored value
// instead, and where the stored value itself read the local (`v += p`) the
// emitter recursed until the stack overflowed, which ends the process.
func TestSingleStoreLocalReadBeforeStore(t *testing.T) {
	const prelude = `
struct Out { v: i32, seed: i32 }
@group(0) @binding(0) var<storage, read_write> out: Out;
var<private> g: vec2<i32>;
@compute @workgroup_size(1) fn main() {
`
	const seed = "load(c4)[0]"
	for _, tt := range []struct{ name, body, want string }{
		{"compound assignment", `var v: vec2<i32>; v += vec2<i32>(out.seed, 1); let b = v; out.v = b.x;`, "(" + seed + " op0 c0)"},
		{"private compound assignment", `g += vec2<i32>(out.seed, 1); let b = g; out.v = b.x;`, "(" + seed + " op0 c0)"},
		{"read before", `var v: vec2<i32>; let a = v; v = vec2<i32>(out.seed, 1); let b = v; out.v = a.x + b.y;`, "(c1 op0 c0)"},
		{"read after", `var v: vec2<i32>; v = vec2<i32>(out.seed, 1); let b = v; out.v = b.x;`, seed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mod, fn := emitMainModule(t, prelude+tt.body+"\n}\n")
			if got := straightLineStores(t, mod, fn)[0]; got != tt.want {
				t.Errorf("out.v = %s, want %s", got, tt.want)
			}
		})
	}
}
