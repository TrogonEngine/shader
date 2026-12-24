package msl_test

import (
	"strings"
	"testing"

	"github.com/trogonengine/shader/msl"
	"github.com/trogonengine/shader/wgsl"
)

const rayQueryShader = `
enable wgpu_ray_query;
@group(0) @binding(0) var scene: acceleration_structure;
@group(0) @binding(1) var<storage, read_write> hits: array<f32>;
fn naga_query_init_tracker_for_q() -> f32 { return 2.0; }
@compute @workgroup_size(1)
fn main() {
  var q: ray_query;
  rayQueryInitialize(&q, scene, RayDesc(0u, 255u, 0.0, 9.0, vec3(0.0), vec3(0.0, 0.0, 1.0)));
  while (rayQueryProceed(&q)) {
    let c = rayQueryGetCandidateIntersection(&q);
    if (c.kind == RAY_QUERY_INTERSECTION_TRIANGLE) { rayQueryConfirmIntersection(&q); }
    if (c.kind == RAY_QUERY_INTERSECTION_AABB) { rayQueryGenerateIntersection(&q, 3.0); }
    if (c.t > 5.0) { rayQueryTerminate(&q); }
  }
  hits[0] = rayQueryGetCommittedIntersection(&q).t + naga_query_init_tracker_for_q();
}`

// TestRayQuery checks that every operation of a query reaches Metal's
// intersection_query: the loop has to advance it, and a candidate must be
// committed or it is not a hit. The output for upstream's shaders is compared
// with upstream's by snapshot.TestRustReference.
func TestRayQuery(t *testing.T) {
	module, _, err := wgsl.Parse(rayQueryShader, wgsl.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, skip := range []bool{false, true} {
		out, _, err := msl.Compile(module, msl.Options{LangVersion: msl.Version2_4, SkipRayQueryInitTracking: skip})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"metal::raytracing::intersection_query<metal::raytracing::instancing, metal::raytracing::triangle_data> q = {};",
			"q.reset(ray,scene, desc.cull_mask, params);",
			" = q.next();",
			"q.commit_triangle_intersection();",
			"q.commit_bounding_box_intersection(t);",
			"q.abort();",
			"ray_query_get_intersection_false(q",
			"ray_query_get_intersection_true(q",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("skip %v: no %q in\n%s", skip, want, out)
			}
		}
		if got := strings.Contains(out, "naga_query_init_tracker_for_q = 1;"); got == skip {
			t.Errorf("skip %v: tracks initialization: %v", skip, got)
		}
		// The shader's own function keeps clear of the tracker's name.
		if !strings.Contains(out, "float naga_query_init_tracker_for_q_(") {
			t.Errorf("skip %v: the shader's function takes the tracker's name:\n%s", skip, out)
		}
	}
	if _, _, err := msl.Compile(module, msl.Options{LangVersion: msl.Version{Major: 2, Minor: 3}}); err == nil {
		t.Error("MSL 2.3 took a ray query")
	}
}
