// Copyright 2026 The GoGPU Authors
// SPDX-License-Identifier: MIT

package emit

import (
	"github.com/trogonengine/shader/dxil/internal/module"
	"github.com/trogonengine/shader/internal/irutil"
	"github.com/trogonengine/shader/internal/unsupported"
	"github.com/trogonengine/shader/ir"
)

// isRayQuery reports whether a local variable is a ray_query.
func (e *Emitter) isRayQuery(ty ir.TypeHandle) bool {
	if int(ty) >= len(e.ir.Types) {
		return false
	}
	_, ok := e.ir.Types[ty].Inner.(ir.RayQueryType)
	return ok
}

// allocateRayQuery gives a ray_query variable its handle with
// dx.op.allocateRayQuery(i32 178, i32 constRayFlags), whose result is the i32
// handle every other rayQuery operation takes. preAllocateLocalVars calls it
// for each variable before the function's body, so the call dominates uses in
// any branch or loop.
func (e *Emitter) allocateRayQuery(variable uint32) int {
	if id, ok := e.localVarPtrs[variable]; ok {
		return id
	}
	id := e.addCallInstr(e.getRayQueryAllocFunc(), e.mod.GetIntType(32),
		[]int{e.getIntConstID(int64(OpAllocateRayQuery)), e.getIntConstID(0)})
	e.localVarPtrs[variable] = id
	return id
}

// getRayQueryHandle returns the handle of the ray_query variable that a query
// operand names. Two expressions can name one variable.
func (e *Emitter) getRayQueryHandle(fn *ir.Function, query ir.ExpressionHandle) (int, error) {
	if int(query) < len(fn.Expressions) {
		if lv, ok := fn.Expressions[query].Kind.(ir.ExprLocalVariable); ok {
			return e.allocateRayQuery(uint32(lv.Variable)), nil
		}
	}
	return 0, unsupported.Errorf("dxil: a ray query that is not a variable of the entry point")
}

// The members of WGSL's RayIntersection, in order.
const (
	rayKind = iota
	rayT
	rayCustomData
	rayInstanceIndex
	raySBTOffset
	rayGeometryIndex
	rayPrimitiveIndex
	rayBarycentrics
	rayFrontFace
	rayObjectToWorld
	rayWorldToObject
	rayMemberCount
)

// rayMemberComponents is the number of scalars each member flattens to.
var rayMemberComponents = [rayMemberCount]int{1, 1, 1, 1, 1, 1, 1, 2, 1, 12, 12}

// WGSL's RAY_QUERY_INTERSECTION_* values.
const (
	rayHitTriangle = 1
	rayHitAABB     = 3
)

// rayMemberOps holds the opcode that reads each member, for the committed and
// for the candidate intersection. The kind has its own mapping.
type rayMemberOps [rayMemberCount]DXILOpcode

var committedRayOps = rayMemberOps{
	rayKind:           OpRayQueryCommittedStatus,
	rayT:              OpRayQueryCommittedRayT,
	rayCustomData:     OpRayQueryCommittedInstanceID,
	rayInstanceIndex:  OpRayQueryCommittedInstanceIndex,
	raySBTOffset:      OpRayQueryCommittedInstanceContributionToHitGroupIndex,
	rayGeometryIndex:  OpRayQueryCommittedGeometryIndex,
	rayPrimitiveIndex: OpRayQueryCommittedPrimitiveIndex,
	rayBarycentrics:   OpRayQueryCommittedTriangleBarycentrics,
	rayFrontFace:      OpRayQueryCommittedTriangleFrontFace,
	rayObjectToWorld:  OpRayQueryCommittedObjectToWorld3x4,
	rayWorldToObject:  OpRayQueryCommittedWorldToObject3x4,
}

var candidateRayOps = rayMemberOps{
	rayKind:           OpRayQueryCandidateType,
	rayT:              OpRayQueryCandidateTriangleRayT,
	rayCustomData:     OpRayQueryCandidateInstanceID,
	rayInstanceIndex:  OpRayQueryCandidateInstanceIndex,
	raySBTOffset:      OpRayQueryCandidateInstanceContributionToHitGroupIndex,
	rayGeometryIndex:  OpRayQueryCandidateGeometryIndex,
	rayPrimitiveIndex: OpRayQueryCandidatePrimitiveIndex,
	rayBarycentrics:   OpRayQueryCandidateTriangleBarycentrics,
	rayFrontFace:      OpRayQueryCandidateTriangleFrontFace,
	rayObjectToWorld:  OpRayQueryCandidateObjectToWorld3x4,
	rayWorldToObject:  OpRayQueryCandidateWorldToObject3x4,
}

// usedRayMembers returns the members of the intersection that fn reads. Any
// use other than a member access reads all of them.
func usedRayMembers(fn *ir.Function, intersection ir.ExpressionHandle) (used [rayMemberCount]bool) {
	all := func() {
		for i := range used {
			used[i] = true
		}
	}
	for i := range fn.Expressions {
		if ai, ok := fn.Expressions[i].Kind.(ir.ExprAccessIndex); ok && ai.Base == intersection {
			if ai.Index < rayMemberCount {
				used[ai.Index] = true
			}
			continue
		}
		irutil.ExprHandles(fn.Expressions[i].Kind, func(h ir.ExpressionHandle) {
			if h == intersection {
				all()
			}
		})
	}
	irutil.BlockExprHandles(fn.Body, func(h ir.ExpressionHandle) {
		if h == intersection {
			all()
		}
	})
	return used
}

// emitRayQueryGetIntersection builds WGSL's RayIntersection from the
// rayQuery_* state operations, as one value per scalar.
//
// What the committed operations return is undefined when the query committed
// nothing, and a driver may follow the missing instance to its matrices, so
// they are read in a branch, and the members are zero without a hit, as in
// the HLSL and SPIR-V output.
func (e *Emitter) emitRayQueryGetIntersection(fn *ir.Function, handle ir.ExpressionHandle, gi ir.ExprRayQueryGetIntersection) (int, error) {
	query, err := e.getRayQueryHandle(fn, gi.Query)
	if err != nil {
		return 0, err
	}
	used := usedRayMembers(fn, handle)
	var comps []int
	if gi.Committed {
		comps = e.emitCommittedIntersection(query, used)
	} else {
		comps = e.emitCandidateIntersection(query, used)
	}
	e.pendingComponents = comps
	return comps[0], nil
}

func (e *Emitter) emitCommittedIntersection(query int, used [rayMemberCount]bool) []int {
	i32 := e.mod.GetIntType(32)
	// COMMITTED_NOTHING, _TRIANGLE_HIT and _PROCEDURAL_PRIMITIVE_HIT are
	// WGSL's NONE, TRIANGLE and GENERATED.
	kind := e.emitRayState(e.getRayQueryScalarI32Func(committedRayOps[rayKind]), i32, committedRayOps[rayKind], query)
	hit := e.addCmpInstr(ICmpNE, kind, e.getIntConstID(0))

	from := bbIndexOf(e.mainFn, e.currentBB)
	hitBB := e.mainFn.AddBasicBlock("ray.hit")
	hitIndex := len(e.mainFn.BasicBlocks) - 1
	mergeBB := e.mainFn.AddBasicBlock("ray.merge")
	mergeIndex := len(e.mainFn.BasicBlocks) - 1
	e.currentBB.AddInstruction(module.NewBrCondInstr(hitIndex, mergeIndex, hit))

	e.currentBB = hitBB
	triangle := e.addCmpInstr(ICmpEQ, kind, e.getIntConstID(rayHitTriangle))
	values, types := e.emitRayMembers(query, &committedRayOps, used, triangle, false)
	e.currentBB.AddInstruction(module.NewBrInstr(mergeIndex))

	e.currentBB = mergeBB
	comps := make([]int, len(values))
	comps[0] = kind
	for i := 1; i < len(values); i++ {
		zero := e.zeroRayScalar(types[i])
		if values[i] == zero {
			comps[i] = zero
			continue
		}
		phi := module.NewPhiInstr(types[i], []module.PhiIncoming{
			{ValueID: values[i], BBIndex: hitIndex}, {ValueID: zero, BBIndex: from},
		})
		phi.ValueID = e.allocValue()
		e.currentBB.AddInstruction(phi)
		comps[i] = phi.ValueID
	}
	return comps
}

func (e *Emitter) emitCandidateIntersection(query int, used [rayMemberCount]bool) []int {
	i32 := e.mod.GetIntType(32)
	op := candidateRayOps[rayKind]
	// CANDIDATE_NON_OPAQUE_TRIANGLE is 0, _PROCEDURAL_PRIMITIVE 1.
	kind := e.emitRayState(e.getRayQueryScalarI32Func(op), i32, op, query)
	triangle := e.addCmpInstr(ICmpEQ, kind, e.getIntConstID(0))
	comps, _ := e.emitRayMembers(query, &candidateRayOps, used, triangle, true)
	comps[0] = e.emitSelect3(i32, triangle, e.getIntConstID(rayHitTriangle), e.getIntConstID(rayHitAABB))
	return comps
}

// emitRayMembers reads the used members of an intersection but its kind, and
// gives the others a zero. The barycentrics and the facing belong to a
// triangle, and so does a candidate's distance.
func (e *Emitter) emitRayMembers(query int, ops *rayMemberOps, used [rayMemberCount]bool, triangle int, candidate bool) (values []int, types []*module.Type) {
	i32, f32, i1 := e.mod.GetIntType(32), e.mod.GetFloatType(32), e.mod.GetIntType(1)
	for m := range ops {
		ty := i32
		switch m {
		case rayT, rayBarycentrics, rayObjectToWorld, rayWorldToObject:
			ty = f32
		case rayFrontFace:
			ty = i1
		}
		zero := e.zeroRayScalar(ty)
		for c := range rayMemberComponents[m] {
			value := zero
			if used[m] && m != rayKind {
				value = e.emitRayMember(query, ops[m], m, c, ty)
				if m == rayBarycentrics || m == rayFrontFace || candidate && m == rayT {
					value = e.emitSelect3(ty, triangle, value, zero)
				}
			}
			values, types = append(values, value), append(types, ty)
		}
	}
	return values, types
}

// emitRayMember reads one scalar of a member.
func (e *Emitter) emitRayMember(query int, op DXILOpcode, member, component int, ty *module.Type) int {
	switch member {
	case rayBarycentrics:
		return e.emitRayState(e.getRayQueryCompF32Func(op), ty, op, query, e.getI8ConstID(int64(component)))
	case rayObjectToWorld, rayWorldToObject:
		// DXIL's matrix has three rows and four columns. WGSL's mat4x3 has
		// four columns of three rows, and is flattened column by column.
		return e.emitRayState(e.getRayQueryMatrixFunc(op), ty, op, query,
			e.getIntConstID(int64(component%3)), e.getI8ConstID(int64(component/3)))
	case rayT:
		return e.emitRayState(e.getRayQueryScalarF32Func(op), ty, op, query)
	case rayFrontFace:
		return e.emitRayState(e.getRayQueryBoolFunc(op), ty, op, query)
	default:
		return e.emitRayState(e.getRayQueryScalarI32Func(op), ty, op, query)
	}
}

func (e *Emitter) emitRayState(op *module.Function, ty *module.Type, code DXILOpcode, query int, args ...int) int {
	return e.addCallInstr(op, ty, append([]int{e.getIntConstID(int64(code)), query}, args...))
}

func (e *Emitter) zeroRayScalar(ty *module.Type) int {
	switch ty {
	case e.mod.GetFloatType(32):
		return e.getFloatConstID(0)
	case e.mod.GetIntType(1):
		return e.getI1ConstID(0)
	default:
		return e.getIntConstID(0)
	}
}

// getAccelerationStructType is the type DXC gives an acceleration structure's
// global symbol.
func (e *Emitter) getAccelerationStructType() *module.Type {
	return e.mod.GetStructType("struct.RaytracingAccelerationStructure", []*module.Type{e.mod.GetIntType(32)})
}
