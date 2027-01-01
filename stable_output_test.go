package naga

import (
	"strings"
	"testing"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/dxil"
	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/msl"
	"github.com/trogonengine/shader/spirv"
	"github.com/trogonengine/shader/valid"
)

// The SPIR-V reader gives a module the same types in the same order each
// time, also when a struct has several atomic members.
func TestSPIRVAtomicMembersStable(t *testing.T) {
	bin, err := spirvBinary(lowerShader(t, `
struct Counters { a: atomic<u32>, b: atomic<i32>, c: array<atomic<u32>, 4>, d: array<atomic<i32>, 8>, }
@group(0) @binding(0) var<storage, read_write> n: Counters;
@compute @workgroup_size(1) fn main() {
    atomicAdd(&n.a, 1u);
    atomicAdd(&n.b, 1);
    atomicAdd(&n.c[1], 1u);
    atomicAdd(&n.d[1], 1);
}`), spirv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	first := ""
	for range 30 {
		m, _, err := spirv.Parse(bin, spirv.ParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		out, _, err := msl.Compile(m, msl.DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		if first == "" {
			first = out
		} else if out != first {
			t.Fatalf("the output changes between runs:\n%s\n%s", first, out)
		}
	}
}

// Only a storage buffer can hold an array without a length.
func TestRuntimeArrayOutsideStorage(t *testing.T) {
	const body = `
@compute @workgroup_size(4) fn main(@builtin(local_invocation_index) i: u32) { `
	for name, tc := range map[string]struct {
		source string
		valid  bool
	}{
		"workgroup":        {`var<workgroup> v: array<vec4<u32>>;` + body + `v[i] = vec4<u32>(i); }`, false},
		"workgroup struct": {`struct S { n: u32, a: array<u32>, } var<workgroup> v: S;` + body + `v.a[i] = i; }`, false},
		"private":          {`var<private> v: array<u32>;` + body + `v[i] = i; }`, false},
		"storage":          {`@group(0) @binding(0) var<storage, read_write> v: array<u32>;` + body + `v[i] = i; }`, true},
	} {
		t.Run(name, func(t *testing.T) {
			m := lowerShader(t, tc.source)
			_, err := valid.Validate(m, valid.Options{})
			if tc.valid != (err == nil) {
				t.Errorf("Validate: %v", err)
			}
			if !strings.HasPrefix(name, "workgroup") {
				return
			}
			opts := dxil.DefaultOptions()
			opts.EntryPoint = &backend.EntryPointSelector{Name: "main", Stage: ir.StageCompute}
			for _, zero := range []backend.ZeroInitializeWorkgroupMemoryMode{backend.ZeroInitWorkgroupPolyfill, backend.ZeroInitWorkgroupNone} {
				opts.ZeroInitializeWorkgroupMemory = zero
				if _, _, err := dxil.Compile(m, opts); err == nil || !strings.Contains(err.Error(), "runtime-sized array") {
					t.Errorf("dxil.Compile: %v", err)
				}
			}
		})
	}
}
