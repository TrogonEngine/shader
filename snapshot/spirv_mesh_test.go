package snapshot_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/internal/testtools"
	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/spirv"
)

// meshSource uses what the corpus does not: an input struct that already
// holds both invocation built-ins, a payload array written by every
// invocation, clip distances, locations of several types, and a mesh output
// larger than the workgroup.
const meshSource = `
enable wgpu_mesh_shader;
enable clip_distances;

struct Payload { count: u32, items: array<u32, 32>, shade: vec3<f32>, }
struct V {
	@builtin(position) @invariant position: vec4<f32>,
	@builtin(clip_distances) clip: array<f32, 2>,
	@location(0) uv: vec2<f32>,
	@location(1) @interpolate(flat, either) id: vec2<u32>,
}
struct P {
	@builtin(triangle_indices) indices: vec3<u32>,
	@builtin(cull_primitive) cull: bool,
	@per_primitive @location(2) color: vec3<f32>,
}
struct Out {
	@builtin(vertices) vertices: array<V, 64>,
	@builtin(primitives) primitives: array<P, 124>,
	@builtin(vertex_count) vertex_count: u32,
	@builtin(primitive_count) primitive_count: u32,
}
struct In {
	@builtin(local_invocation_id) id: vec3<u32>,
	@builtin(local_invocation_index) index: u32,
	@builtin(workgroup_id) group: vec3<u32>,
}
var<task_payload> payload: Payload;
var<workgroup> out: Out;
var<workgroup> total: atomic<u32>;
@group(0) @binding(0) var<storage, read> data: array<vec4<f32>>;

@task @payload(payload) @workgroup_size(32)
fn cull(in: In) -> @builtin(mesh_task_size) vec3<u32> {
	if data[in.index].w > 0.0 {
		let at = atomicAdd(&total, 1u);
		payload.items[at] = in.index;
	}
	workgroupBarrier();
	payload.count = atomicLoad(&total);
	return vec3(payload.count, 1u, 1u);
}

@mesh(out) @payload(payload) @workgroup_size(32)
fn shape(in: In) {
	out.vertex_count = 64u;
	out.primitive_count = 124u;
	for (var i = in.index; i < 64u; i += 32u) {
		out.vertices[i].position = data[payload.items[in.group.x] + i];
		out.vertices[i].clip[1] = 1.0;
		out.vertices[i].uv = vec2(f32(i));
		out.vertices[i].id = vec2(i);
	}
	for (var i = in.index; i < 124u; i += 32u) {
		out.primitives[i].indices = vec3(i, i + 1u, i + 2u) % 64u;
		out.primitives[i].cull = i > 100u;
		out.primitives[i].color = payload.shade;
	}
}

struct F { @per_primitive @location(2) color: vec3<f32>, }
@fragment fn paint(v: V, p: F) -> @location(0) vec4<f32> {
	return vec4(p.color * v.uv.x, f32(v.id.x));
}
`

// TestSpirvMeshStages checks the task and mesh stages under every option that
// changes them, whole and one entry point at a time, with the validator's
// Vulkan rules.
func TestSpirvMeshStages(t *testing.T) {
	module, err := parseWGSL(meshSource)
	if err != nil {
		t.Fatal(err)
	}
	spirvVal := testtools.Look(t, "spirv-val", testtools.InstallSPIRVTools)
	unchecked := backend.BoundsCheckPolicies{Index: backend.BoundsCheckUnchecked, Buffer: backend.BoundsCheckUnchecked}
	for _, options := range []struct {
		name string
		set  spirv.Options
	}{
		{"default", spirv.Options{}},
		{"native zeroing", spirv.Options{ZeroInitializeWorkgroupMemory: backend.ZeroInitWorkgroupNative}},
		{"no zeroing", spirv.Options{ZeroInitializeWorkgroupMemory: backend.ZeroInitWorkgroupNone}},
		{"limits", spirv.Options{TaskDispatchLimits: &spirv.TaskDispatchLimits{MaxPerDimension: 256, MaxTotal: 1024}}},
		{"flipped", spirv.Options{AdjustCoordinateSpace: true, ForcePointSize: true, Debug: true}},
		{"unchecked", spirv.Options{BoundsCheckPolicies: unchecked}},
	} {
		for _, target := range []struct {
			version spirv.Version
			env     string
		}{{spirv.Version1_4, "vulkan1.2"}, {spirv.Version1_5, "vulkan1.2"}, {spirv.Version1_6, "vulkan1.3"}} {
			opts := options.set
			opts.Version = target.version
			name := fmt.Sprintf("%s at %d.%d", options.name, target.version.Major, target.version.Minor)
			for i := -1; i < len(module.EntryPoints); i++ {
				part := "every stage"
				opts.EntryPoint = nil
				if i >= 0 {
					ep := &module.EntryPoints[i]
					part = ep.Name
					opts.EntryPoint = &backend.EntryPointSelector{Stage: ep.Stage, Name: ep.Name}
				}
				bin, err := spirvBinary(module, opts)
				if err != nil {
					t.Errorf("%s, %s: %v", name, part, err)
					continue
				}
				if msg := runSpirvVal(t, spirvVal, target.env, bin); msg != "" {
					t.Errorf("%s, %s: %s", name, part, msg)
				}
			}
		}
	}
}

// TestSpirvMeshNeedsVersion checks that a version too old for the extension is
// refused by name, and only for the entry points that need it.
func TestSpirvMeshNeedsVersion(t *testing.T) {
	module, err := parseWGSL(meshSource + "@compute @workgroup_size(1) fn other() {}\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, ep := range []struct {
		stage   ir.ShaderStage
		name    string
		refused bool
	}{{ir.StageTask, "cull", true}, {ir.StageMesh, "shape", true}, {ir.StageFragment, "paint", true}, {ir.StageCompute, "other", false}} {
		_, err := spirvBinary(module, spirv.Options{Version: spirv.Version1_3,
			EntryPoint: &backend.EntryPointSelector{Stage: ep.stage, Name: ep.name}})
		var version *backend.VersionError
		if errors.As(err, &version) != ep.refused || (ep.refused && !strings.Contains(err.Error(), "mesh")) {
			t.Errorf("%s at SPIR-V 1.3: %v", ep.name, err)
		}
	}
}
