package dxil

import (
	"slices"
	"testing"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/dxil/internal/module"
)

const rayQueryBindings = `
enable wgpu_ray_query;
@group(0) @binding(0) var scene: acceleration_structure;
@group(0) @binding(1) var<storage, read_write> out: array<f32>;
`

func rayQueryOptions() Options {
	opts := DefaultOptions()
	opts.ShaderModel = backend.ShaderModel{Major: 6, Minor: 5}
	return opts
}

// rayCall is one call of a rayQuery operation with its constant operands; an
// operand that is not a constant is -1.
type rayCall struct {
	block int
	op    int64
	args  []int64
}

// rayCalls lists the dx.op calls whose opcode is in [178, 215], the ones of
// ray queries (DXIL specification, "Opcodes").
func rayCalls(mod *module.Module, fn *module.Function) []rayCall {
	constants := map[int]int64{}
	for _, c := range mod.Constants {
		if c.ConstType.Kind == module.TypeInteger && !c.IsUndef && !c.IsAggregate {
			constants[c.ValueID] = c.IntValue
		}
	}
	var calls []rayCall
	for b, bb := range fn.BasicBlocks {
		for _, in := range bb.Instructions {
			if in.Kind != module.InstrCall || len(in.Operands) == 0 {
				continue
			}
			call := rayCall{block: b}
			for _, id := range in.Operands {
				v, ok := constants[id]
				if !ok {
					v = -1
				}
				call.args = append(call.args, v)
			}
			if call.op = call.args[0]; call.op >= 178 && call.op <= 215 {
				calls = append(calls, call)
			}
		}
	}
	return calls
}

// TestRayQueryHandle checks that a query has one handle, allocated in the
// entry block. A handle made where the query is first used does not dominate
// a use after the branch, which DXC's validator refuses.
func TestRayQueryHandle(t *testing.T) {
	const src = rayQueryBindings + `
@compute @workgroup_size(1)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
  var q: ray_query;
  if (id.x > 3u) {
    rayQueryInitialize(&q, scene, RayDesc(0u, 255u, 0.0, 9.0, vec3(0.0), vec3(0.0, 0.0, 1.0)));
  } else {
    rayQueryInitialize(&q, scene, RayDesc(0u, 255u, 0.0, 9.0, vec3(0.0), vec3(1.0, 0.0, 0.0)));
  }
  while (rayQueryProceed(&q)) {}
  out[0] = rayQueryGetCommittedIntersection(&q).t;
}`
	mod, fn := emitMainModuleOpts(t, src, rayQueryOptions())
	allocations := 0
	for _, c := range rayCalls(mod, fn) {
		if c.op == 178 {
			allocations++
			if c.block != 0 {
				t.Errorf("a handle is allocated in block %d", c.block)
			}
		}
	}
	if allocations != 1 {
		t.Errorf("%d handles for one query", allocations)
	}
	compileRayQuery(t, src)
}

// TestRayQueryMembers checks which state each member of an intersection reads,
// and that the committed state is read only after a hit.
func TestRayQueryMembers(t *testing.T) {
	for _, tt := range []struct {
		member string // an expression of r
		ops    []int64
	}{
		{"r.t", []int64{200}},
		{"f32(r.instance_custom_data)", []int64{208}},
		{"f32(r.instance_index)", []int64{207}},
		{"f32(r.sbt_record_offset)", []int64{215}},
		{"f32(r.geometry_index)", []int64{209}},
		{"f32(r.primitive_index)", []int64{210}},
		{"r.barycentrics.y", []int64{194, 194}},
		{"f32(r.front_face)", []int64{192}},
		{"r.object_to_world[3].x", slices.Repeat([]int64{188}, 12)},
		{"r.world_to_object[3].x", slices.Repeat([]int64{189}, 12)},
	} {
		src := rayQueryBindings + `
@compute @workgroup_size(1)
fn main() {
  var q: ray_query;
  rayQueryInitialize(&q, scene, RayDesc(0u, 255u, 0.0, 9.0, vec3(0.0), vec3(0.0, 0.0, 1.0)));
  while (rayQueryProceed(&q)) {}
  let r = rayQueryGetCommittedIntersection(&q);
  out[0] = ` + tt.member + `;
}`
		mod, fn := emitMainModuleOpts(t, src, rayQueryOptions())
		status := -1
		var ops []int64
		elements := map[[2]int64]bool{}
		for _, c := range rayCalls(mod, fn) {
			switch {
			case c.op == 184:
				status = c.block
			case c.op > 184:
				ops = append(ops, c.op)
				if c.block == status {
					t.Errorf("%s: read in the block that asks for a hit", tt.member)
				}
				if c.op == 188 || c.op == 189 {
					elements[[2]int64{c.args[2], c.args[3]}] = true
				}
			}
		}
		if !slices.Equal(ops, tt.ops) {
			t.Errorf("%s: operations %v, want %v", tt.member, ops, tt.ops)
		}
		if len(ops) == 12 {
			for row := range int64(3) {
				for col := range int64(4) {
					if !elements[[2]int64{row, col}] {
						t.Errorf("%s: element row %d, column %d is not read", tt.member, row, col)
					}
				}
			}
		}
		compileRayQuery(t, src)
	}
}

// TestRayQueryCandidateKind checks the mapping of D3D's candidate types, 0
// for a triangle and 1 for a box, to WGSL's 1 and 3.
func TestRayQueryCandidateKind(t *testing.T) {
	const src = rayQueryBindings + `
@compute @workgroup_size(1)
fn main() {
  var q: ray_query;
  rayQueryInitialize(&q, scene, RayDesc(0u, 255u, 0.0, 9.0, vec3(0.0), vec3(0.0, 0.0, 1.0)));
  while (rayQueryProceed(&q)) {
    out[0] = f32(rayQueryGetCandidateIntersection(&q).kind);
  }
}`
	mod, fn := emitMainModuleOpts(t, src, rayQueryOptions())
	found := false
	for _, bb := range fn.BasicBlocks {
		for _, in := range bb.Instructions {
			if in.Kind == module.InstrSelect && slices.Equal(intConstants(mod, in.Operands), []int64{1, 3}) {
				found = true
			}
		}
	}
	if !found {
		t.Error("no select of 1 or 3 for the candidate's kind")
	}
	compileRayQuery(t, src)
}

// TestRayQuerySceneArgument passes the scene to a helper, which D3D has to
// see as the global: a copy of a resource in memory is not valid DXIL.
func TestRayQuerySceneArgument(t *testing.T) {
	const src = rayQueryBindings + `
fn trace(s: acceleration_structure) -> f32 {
  var q: ray_query;
  rayQueryInitialize(&q, s, RayDesc(0u, 255u, 0.0, 9.0, vec3(0.0), vec3(0.0, 0.0, 1.0)));
  while (rayQueryProceed(&q)) {}
  return rayQueryGetCommittedIntersection(&q).t;
}
@compute @workgroup_size(1)
fn main() { out[0] = trace(scene); }`
	_, fn := emitMainModuleOpts(t, src, rayQueryOptions())
	for _, bb := range fn.BasicBlocks {
		for _, in := range bb.Instructions {
			if in.Kind == module.InstrAlloca && in.ResultType.PointerElem.Kind == module.TypeStruct {
				t.Error("the scene is copied to a variable")
			}
		}
	}
	compileRayQuery(t, src)
}

// compileRayQuery compiles src and checks the bitcode.
func compileRayQuery(t *testing.T, src string) {
	t.Helper()
	blob, _, err := Compile(lowerSource(t, src), rayQueryOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(blob, ValidateBitcode); err != nil {
		t.Error(err)
	}
}
