package codegen

import (
	"fmt"
	"strings"

	"github.com/trogonengine/shader/internal/unsupported"
	"github.com/trogonengine/shader/ir"
)

// Ray queries are written with metal::raytracing::intersection_query, whose
// next, commit and abort are WGSL's proceed, confirm or generate and
// terminate (Metal Shading Language Specification, 6.18.6). The output is Rust
// naga's (back/msl/ray.rs), to the byte: nobody without a Mac can compile it,
// and upstream's tests do.

const (
	rayNamespace = Namespace + "raytracing"
	rayQueryType = rayNamespace + "::intersection_query<" + rayNamespace + "::instancing, " + rayNamespace + "::triangle_data>"

	// rayIntersectionHelper is followed by true for the committed
	// intersection and by false for the candidate.
	rayIntersectionHelper = "ray_query_get_intersection_"
	rayTrackerPrefix      = "naga_query_init_tracker_for_"
	rayMaxPrefix          = "naga_query_tmax_tracker_for_"
)

// WGSL's RAY_FLAG_* values that MSL has a parameter for in this output.
const (
	rayFlagForceOpaque         = 0x01
	rayFlagForceNoOpaque       = 0x02
	rayFlagTerminateOnFirstHit = 0x04
	rayFlagCullOpaque          = 0x40
	rayFlagCullNoOpaque        = 0x80
)

// What a query's tracker variable says about it (Rust naga's RayQueryPoint).
const (
	rayPointInitialized = 1 << iota
	rayPointProceeded
	rayPointFinished
)

// rayFlagsSet writes the test that expr has all of flags.
func rayFlagsSet(expr string, flags uint32) string {
	return fmt.Sprintf("((%s & %d) == %d)", expr, flags, flags)
}

// rayTraversing is the test that a query is on a candidate: proceed was
// called, and has not returned false.
func rayTraversing(tracker string) string {
	return rayFlagsSet(tracker, rayPointProceeded) + " && !" + rayFlagsSet(tracker, rayPointFinished)
}

// isRayQueryType reports whether ty is ray_query.
func (w *Writer) isRayQueryType(ty ir.TypeHandle) bool {
	if int(ty) >= len(w.module.Types) {
		return false
	}
	_, ok := w.module.Types[ty].Inner.(ir.RayQueryType)
	return ok
}

// writeRayTrackers declares the variables that follow a ray_query variable,
// unless Options.SkipRayQueryInitTracking.
func (w *Writer) writeRayTrackers(name string) {
	if w.options.SkipRayQueryInitTracking {
		return
	}
	w.WriteLine("uint %s%s = 0u;", rayTrackerPrefix, name)
	w.WriteLine("float %s%s = 0.0;", rayMaxPrefix, name)
}

// rayQueryName is the name of the variable a query operand refers to. MSL has
// nowhere else to put a query, and a function that takes a pointer to one
// would need its trackers too.
func (w *Writer) rayQueryName(query ir.ExpressionHandle) (string, error) {
	if w.currentFunction != nil && int(query) < len(w.currentFunction.Expressions) {
		if lv, ok := w.currentFunction.Expressions[query].Kind.(ir.ExprLocalVariable); ok {
			if name, ok := w.localNames[uint32(lv.Variable)]; ok {
				return name, nil
			}
		}
	}
	return "", unsupported.Errorf("a ray query that is not a local variable")
}

// writeRayQuery writes a ray query statement. Without trackers a misused
// query is undefined behavior; with them it does nothing.
func (w *Writer) writeRayQuery(rayQuery ir.StmtRayQuery) error {
	name, err := w.rayQueryName(rayQuery.Query)
	if err != nil {
		return err
	}
	tracker := rayTrackerPrefix + name
	track := !w.options.SkipRayQueryInitTracking

	switch f := rayQuery.Fun.(type) {
	case ir.RayQueryInitialize:
		return w.writeRayQueryInit(name, f)

	case ir.RayQueryProceed:
		result := fmt.Sprintf("_e%d", f.Result)
		w.namedExpressions[f.Result] = result
		w.WriteLine("bool %s = false;", result)
		if !track {
			w.WriteLine("%s = %s.next();", result, name)
			return nil
		}
		w.WriteLine("if (%s && !%s) {", rayFlagsSet(tracker, rayPointInitialized), rayFlagsSet(tracker, rayPointFinished))
		w.PushIndent()
		w.WriteLine("%s = %s.next();", result, name)
		w.WriteLine("%s = %s | (%s ? %d: %d);", tracker, tracker, result, rayPointProceeded, rayPointProceeded|rayPointFinished)
		w.PopIndent()
		w.WriteLine("}")

	case ir.RayQueryGenerateIntersection:
		return w.writeRayQueryGenerate(name, f)

	case ir.RayQueryConfirmIntersection:
		if !track {
			w.WriteLine("%s.commit_triangle_intersection();", name)
			return nil
		}
		w.WriteLine("if (%s) {", rayTraversing(tracker))
		w.WriteLine("    if (%s.get_candidate_intersection_type() == %s::intersection_type::triangle) {", name, rayNamespace)
		w.WriteLine("%s.commit_triangle_intersection();", name)
		w.WriteLine("    }")
		w.WriteLine("}")

	case ir.RayQueryTerminate:
		if !track {
			w.WriteLine("%s.abort();", name)
			return nil
		}
		w.WriteLine("if (%s) {", rayTraversing(tracker))
		w.WriteLine("    %s.abort();", name)
		w.WriteLine("}")

	default:
		return unsupported.Errorf("unsupported ray query function: %T", rayQuery.Fun)
	}
	return nil
}

// writeRayQueryGenerate commits a hit inside a bounding box.
func (w *Writer) writeRayQueryGenerate(name string, f ir.RayQueryGenerateIntersection) error {
	track := !w.options.SkipRayQueryInitTracking
	if track {
		w.WriteLine("if (%s){", rayTraversing(rayTrackerPrefix+name))
	} else {
		w.WriteLine("{")
	}
	w.PushIndent()
	w.WriteIndent()
	w.write("float t = ")
	if err := w.writeExpression(f.HitT); err != nil {
		return err
	}
	w.write(";\n")
	if track {
		w.WriteLine("float current_max_t = %s%s;", rayMaxPrefix, name)
		w.WriteLine("if (%s.get_committed_intersection_type() != %s::intersection_type::none) {", name, rayNamespace)
		w.WriteLine("    current_max_t = %s.get_committed_distance();", name)
		w.WriteLine("}")
		w.WriteLine("if (%s.get_candidate_intersection_type() == %s::intersection_type::bounding_box && (%s.get_ray_min_distance() <= t) && (t <= current_max_t)) {",
			name, rayNamespace, name)
		w.WriteLine("    %s.commit_bounding_box_intersection(t);", name)
		w.WriteLine("}")
	} else {
		w.WriteLine("%s.commit_bounding_box_intersection(t);", name)
	}
	w.PopIndent()
	w.WriteLine("}")
	return nil
}

// writeRayQueryInit resets a query to a new ray. The block keeps its names
// apart from the shader's.
func (w *Writer) writeRayQueryInit(name string, f ir.RayQueryInitialize) error {
	res := w.exprType(f.Descriptor)
	if res.Handle == nil {
		return fmt.Errorf("ray query: the ray has no RayDesc type")
	}
	descType := w.getTypeName(*res.Handle)
	if err := w.bakeRayDesc(f.Descriptor, descType); err != nil {
		return err
	}
	track := !w.options.SkipRayQueryInitTracking

	w.WriteLine("{")
	w.PushIndent()
	w.WriteIndent()
	w.write("%s desc = ", descType)
	if err := w.writeExpression(f.Descriptor); err != nil {
		return err
	}
	w.write(";\n")

	w.WriteLine("%s::intersection_params params;", rayNamespace)
	w.WriteLine("%s::opacity_cull_mode cull_mode = ", rayNamespace)
	w.WriteLine("    (desc.flags & %d) != 0 ? %s::opacity_cull_mode::opaque : (", rayFlagCullOpaque, rayNamespace)
	w.WriteLine("        (desc.flags & %d) != 0 ? %s::opacity_cull_mode::non_opaque : %s::opacity_cull_mode::none",
		rayFlagCullNoOpaque, rayNamespace, rayNamespace)
	w.WriteLine("    );")
	w.WriteLine("params.set_opacity_cull_mode(cull_mode);")
	if track {
		// Metal refuses culling one opacity and forcing one together.
		w.WriteLine("bool force_opacity = cull_mode == %s::opacity_cull_mode::none;", rayNamespace)
		w.WriteLine("if (force_opacity) {")
		w.PushIndent()
	}
	w.WriteLine("params.force_opacity(")
	w.WriteLine("    (desc.flags & %d) != 0 ? %s::forced_opacity::opaque : (", rayFlagForceOpaque, rayNamespace)
	w.WriteLine("        (desc.flags & %d) != 0 ? %s::forced_opacity::non_opaque : %s::forced_opacity::none",
		rayFlagForceNoOpaque, rayNamespace, rayNamespace)
	w.WriteLine("    )")
	w.WriteLine(");")
	if track {
		w.PopIndent()
		w.WriteLine("}")
	}
	w.WriteLine("params.accept_any_intersection((desc.flags & %d) != 0);", rayFlagTerminateOnFirstHit)
	w.WriteLine("%s::ray ray = %s::ray(desc.origin, desc.dir, desc.tmin, desc.tmax);", rayNamespace, rayNamespace)
	if track {
		w.writeRayValidity()
		w.WriteLine("if (!(invalid_dir || invalid_t || invalid_nan_infs)) {")
		w.PushIndent()
	}
	w.WriteIndent()
	w.write("%s.reset(ray,", name)
	if err := w.writeExpression(f.AccelerationStructure); err != nil {
		return err
	}
	w.write(", desc.cull_mask, params);\n")
	if track {
		w.WriteLine("%s%s = %d;", rayTrackerPrefix, name, rayPointInitialized)
		w.WriteLine("%s%s = desc.tmax;", rayMaxPrefix, name)
		w.PopIndent()
		w.WriteLine("}")
	}
	w.PopIndent()
	w.WriteLine("}")
	return nil
}

// writeRayValidity computes what makes a ray invalid: a value that is not
// finite (tmax can be infinite), an empty or negative range, or no direction.
func (w *Writer) writeRayValidity() {
	const exponent = 0x7f800000
	w.WriteIndent()
	w.write("bool invalid_nan_infs = ")
	for _, field := range []string{"origin.x", "origin.y", "origin.z", "dir.x", "dir.y", "dir.z", "tmin"} {
		w.write("%s || ", rayFlagsSet("as_type<uint>(desc."+field+")", exponent))
	}
	w.write("(%s && ((as_type<uint>(desc.tmax) & 0x7fffff) != 0));\n", rayFlagsSet("as_type<uint>(desc.tmax)", exponent))
	w.WriteLine("bool invalid_t = (desc.tmin > desc.tmax) || (desc.tmin < 0.0);")
	w.WriteLine("bool invalid_dir = %sall(%sabs(desc.dir) == 0.0);", Namespace, Namespace)
}

// bakeRayDesc puts the ray of an initialize statement in a variable of its
// own when no Emit statement has.
func (w *Writer) bakeRayDesc(desc ir.ExpressionHandle, typeName string) error {
	if _, ok := w.namedExpressions[desc]; ok {
		return nil
	}
	name := fmt.Sprintf("_e%d", desc)
	w.WriteIndent()
	w.write("%s %s = ", typeName, name)
	if err := w.writeExpressionInline(desc); err != nil {
		return err
	}
	w.write(";\n")
	w.namedExpressions[desc] = name
	return nil
}

// writeRayQueryGetIntersection calls the helper that reads an intersection.
func (w *Writer) writeRayQueryGetIntersection(e ir.ExprRayQueryGetIntersection) error {
	name, err := w.rayQueryName(e.Query)
	if err != nil {
		return err
	}
	w.write("%s%t(%s", rayIntersectionHelper, e.Committed, name)
	if !w.options.SkipRayQueryInitTracking {
		w.write(", %s%s", rayTrackerPrefix, name)
	}
	w.write(")")
	return nil
}

// newRayIntersectionHelpers returns which helpers code calls that no function
// before it did: the one for the candidate, then the one for the committed
// intersection.
func (w *Writer) newRayIntersectionHelpers(code string) []bool {
	if w.module.SpecialTypes.RayIntersection == nil {
		return nil
	}
	var helpers []bool
	for i, committed := range []bool{false, true} {
		if !w.rayIntersectionWritten[i] && strings.Contains(code, fmt.Sprintf("%s%t(", rayIntersectionHelper, committed)) {
			w.rayIntersectionWritten[i] = true
			helpers = append(helpers, committed)
		}
	}
	return helpers
}

// writeRayIntersectionHelper writes the function that reads the committed or
// the candidate intersection of a query. Most of Metal's getters are undefined
// unless there is a hit of the right kind, so each is behind its test, and
// the members are zero without one. MSL has no getter for the shader table
// offset.
func (w *Writer) writeRayIntersectionHelper(committed bool) {
	which := "candidate"
	if committed {
		which = "committed"
	}
	track := !w.options.SkipRayQueryInitTracking
	typeName := w.getTypeName(*w.module.SpecialTypes.RayIntersection)

	w.WriteLine("%s %s%t(%s intersector", typeName, rayIntersectionHelper, committed, rayQueryType)
	if track {
		w.WriteLine(", uint intersector_tracker")
	}
	w.WriteLine(") {")
	w.PushIndent()
	w.WriteLine("%s intersection = %s {};", typeName, typeName)
	if track {
		valid := rayTraversing("intersector_tracker")
		if committed {
			valid = rayFlagsSet("intersector_tracker", rayPointFinished)
		}
		w.WriteLine("if (%s) {", valid)
		w.PushIndent()
	}
	w.WriteLine("%s::intersection_type ty = intersector.get_%s_intersection_type();", rayNamespace, which)
	w.WriteLine("if (ty == %s::intersection_type::triangle) {", rayNamespace)
	w.WriteLine("    intersection.kind = 1;")
	if !committed {
		w.WriteLine("    intersection.t = intersector.get_candidate_triangle_distance();")
	}
	w.WriteLine("    intersection.barycentrics = intersector.get_%s_triangle_barycentric_coord();", which)
	w.WriteLine("    intersection.front_face = intersector.is_%s_triangle_front_facing();", which)
	w.WriteLine("} else if (ty == %s::intersection_type::bounding_box) {", rayNamespace)
	if committed {
		w.WriteLine("    intersection.kind = 2;")
	} else {
		w.WriteLine("    intersection.kind = 3;")
	}
	w.WriteLine("}")
	w.WriteLine("if (ty != %s::intersection_type::none) {", rayNamespace)
	if committed {
		w.WriteLine("    intersection.t = intersector.get_committed_distance();")
	}
	for _, member := range [][2]string{
		{"instance_custom_data", "user_instance_id"},
		{"instance_index", "instance_id"},
		{"geometry_index", "geometry_id"},
		{"primitive_index", "primitive_id"},
		{"object_to_world", "object_to_world_transform"},
		{"world_to_object", "world_to_object_transform"},
	} {
		w.WriteLine("    intersection.%s = intersector.get_%s_%s();", member[0], which, member[1])
	}
	w.WriteLine("}")
	if track {
		w.PopIndent()
		w.WriteLine("}")
	}
	w.WriteLine("return intersection;")
	w.PopIndent()
	w.WriteLine("}")
}
