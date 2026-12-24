package codegen

import (
	"fmt"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/internal/unsupported"
	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/spirv/internal/spvenums"
)

// Task and mesh entry points (SPV_EXT_mesh_shader).
//
// The WGSL of a mesh shader writes its vertices and primitives to an ordinary
// workgroup variable, which every invocation may read and write in any order.
// SPIR-V has no such thing: its outputs are write-only arrays that may be
// written only after OpSetMeshOutputsEXT, and no more than the counts it gave.
// So, as Rust naga does (back/spv/mesh_shader.rs), the shader's own body is
// written as a function of its own, and the entry point the driver sees calls
// it, waits for the whole workgroup, and then copies the results out. Each
// invocation copies the elements whose index is its own modulo the workgroup
// size, so that the copy is spread over the workgroup.
//
// A task entry point is wrapped the same way, because WGSL returns the size of
// the mesh dispatch and SPIR-V takes it in the instruction that ends the stage.

// TaskDispatchLimits is the largest mesh dispatch a task shader may ask for.
type TaskDispatchLimits struct {
	MaxPerDimension uint32
	MaxTotal        uint32
}

// isMeshStage reports whether stage is one of the two this file writes.
func isMeshStage(stage ir.ShaderStage) bool {
	return stage == ir.StageTask || stage == ir.StageMesh
}

// useMeshShading declares what every use of the extension needs.
func (b *Backend) useMeshShading() {
	b.requireVersion(Version1_4, "a mesh shader")
	b.addCapability(spvenums.CapabilityMeshShadingEXT)
	b.addExtension("SPV_EXT_mesh_shader")
}

// entryGlobals returns the globals entry point epIdx uses: those its functions
// name, and the task payload and mesh output it declares in its attributes,
// which the stage uses even when the body does not.
func (b *Backend) entryGlobals(epIdx int) []ir.GlobalVariableHandle {
	ep := &b.module.EntryPoints[epIdx]
	if !isMeshStage(ep.Stage) {
		return b.collectUsedGlobalVars(&ep.Function)
	}
	seen := make(map[ir.GlobalVariableHandle]bool)
	b.collectGlobalVarsFromFunction(&ep.Function, seen, make(map[ir.FunctionHandle]bool))
	if ep.TaskPayload != nil {
		seen[*ep.TaskPayload] = true
	}
	if ep.MeshInfo != nil {
		seen[ep.MeshInfo.OutputVariable] = true
	}
	result := make([]ir.GlobalVariableHandle, 0, len(seen))
	for h := range b.module.GlobalVariables {
		if seen[ir.GlobalVariableHandle(h)] {
			result = append(result, ir.GlobalVariableHandle(h))
		}
	}
	return result
}

// entryBuiltinInput returns the Input variable that already holds builtin in
// entry point epIdx, or 0. An entry point may not have two variables for the
// same built-in (VUID-StandaloneSpirv-OpEntryPoint-09658).
func (b *Backend) entryBuiltinInput(epIdx int, builtin ir.BuiltinValue) uint32 {
	is := func(binding *ir.Binding) bool {
		if binding == nil {
			return false
		}
		bb, ok := (*binding).(ir.BuiltinBinding)
		return ok && bb.Builtin == builtin
	}
	inputs := b.entryInputVars[epIdx]
	for i, arg := range b.module.EntryPoints[epIdx].Function.Arguments {
		if i >= len(inputs) || inputs[i] == nil {
			continue
		}
		if is(arg.Binding) {
			return inputs[i].singleVarID
		}
		if st, ok := b.module.Types[arg.Type].Inner.(ir.StructType); ok && inputs[i].isStruct {
			for j, m := range st.Members {
				if is(m.Binding) {
					return inputs[i].memberVarIDs[j]
				}
			}
		}
	}
	return 0
}

// meshOutput is one Output array of a mesh entry point: the members of the
// vertex or primitive struct it holds, in order. block is set for the array of
// structs built-ins travel in; an array without it holds one member's values.
type meshOutput struct {
	varID   uint32
	block   bool
	members []uint32
}

// meshOutputs declares the Output arrays of one of the two structs, each with
// count elements.
func (b *Backend) meshOutputs(epIdx int, handle ir.TypeHandle, count uint32, perPrimitive bool) ([]meshOutput, error) {
	st, ok := b.module.Types[handle].Inner.(ir.StructType)
	if !ok {
		return nil, fmt.Errorf("spirv: a mesh shader's output element is %T, want a struct", b.module.Types[handle].Inner)
	}
	name := b.module.EntryPoints[epIdx].Name
	countID, err := b.emitU32Constant(count)
	if err != nil {
		return nil, err
	}
	declare := func(elementID uint32) uint32 {
		pointer := b.emitPointerType(spvenums.StorageClassOutput, b.builder.AddTypeArray(elementID, countID))
		id := b.builder.AddVariable(pointer, spvenums.StorageClassOutput)
		b.meshInterface[epIdx] = append(b.meshInterface[epIdx], id)
		return id
	}

	// The position, the clip distances and the per-primitive built-ins are
	// members of a Block; the indices and the locations are arrays of their
	// own.
	var out []meshOutput
	var block meshOutput
	var blockTypes []uint32
	var blockBuiltins []spvenums.BuiltIn
	var invariant []bool
	for i, m := range st.Members {
		if m.Binding == nil {
			continue
		}
		typeID, err := b.emitTypeWithoutLayout(m.Type)
		if err != nil {
			return nil, err
		}
		switch binding := (*m.Binding).(type) {
		case ir.BuiltinBinding:
			switch binding.Builtin {
			case ir.BuiltinTriangleIndices, ir.BuiltinLineIndices, ir.BuiltinPointIndex:
				id := declare(typeID)
				b.builder.AddDecorate(id, spvenums.DecorationBuiltIn, uint32(meshIndexBuiltin(binding.Builtin)))
				out = append(out, meshOutput{varID: id, members: []uint32{uint32(i)}})
			default:
				builtin := builtinToSPIRV(binding.Builtin, spvenums.StorageClassOutput)
				if builtin == builtInUnmapped {
					return nil, unsupported.Errorf("spirv: entry point %q: built-in %s is not supported as a mesh output", name, binding.Builtin)
				}
				// The mesh capability allows PrimitiveId and CullPrimitiveEXT.
				if !perPrimitive {
					b.addBuiltinCapabilities(binding.Builtin)
				}
				block.members = append(block.members, uint32(i))
				blockTypes = append(blockTypes, typeID)
				blockBuiltins = append(blockBuiltins, builtin)
				invariant = append(invariant, binding.Invariant)
			}
		case ir.LocationBinding:
			if b.needsF16Polyfill(m.Type) {
				if typeID, err = b.getF16PolyfillTypeID(m.Type); err != nil {
					return nil, err
				}
			}
			id := declare(typeID)
			b.builder.AddDecorate(id, spvenums.DecorationLocation, binding.Location)
			b.addInterpolationDecorations(id, binding, ir.StageMesh, spvenums.StorageClassOutput)
			if perPrimitive && !binding.PerPrimitive {
				b.builder.AddDecorate(id, spvenums.DecorationPerPrimitiveEXT)
			}
			out = append(out, meshOutput{varID: id, members: []uint32{uint32(i)}})
		}
	}
	if len(blockTypes) > 0 {
		structID := b.builder.AddTypeStruct(blockTypes...)
		b.builder.AddDecorate(structID, spvenums.DecorationBlock)
		for i, builtin := range blockBuiltins {
			b.builder.AddMemberDecorate(structID, uint32(i), spvenums.DecorationBuiltIn, uint32(builtin))
			if perPrimitive {
				b.builder.AddMemberDecorate(structID, uint32(i), spvenums.DecorationPerPrimitiveEXT)
			}
			if invariant[i] {
				b.builder.AddMemberDecorate(structID, uint32(i), spvenums.DecorationInvariant)
			}
		}
		block.varID, block.block = declare(structID), true
		out = append(out, block)
	}
	return out, nil
}

func meshIndexBuiltin(builtin ir.BuiltinValue) spvenums.BuiltIn {
	switch builtin {
	case ir.BuiltinTriangleIndices:
		return spvenums.BuiltInPrimitiveTriangleIndicesEXT
	case ir.BuiltinLineIndices:
		return spvenums.BuiltInPrimitiveLineIndicesEXT
	default:
		return spvenums.BuiltInPrimitivePointIndicesEXT
	}
}

// meshWrapper writes one entry point around the function that holds its body.
type meshWrapper struct {
	*Backend
	fn     FunctionBuilder
	block  Block
	u32    uint32
	bool   uint32
	umin   uint32
	umax   uint32
	output uint32 // the shader's mesh output variable
}

// emitMeshWrapper writes the entry point the driver runs for entry point
// epIdx, whose own body is function body (of result type resultID), and makes
// it the entry point's function.
func (b *Backend) emitMeshWrapper(epIdx int, body, resultID uint32) error {
	b.useMeshShading()
	w := &meshWrapper{Backend: b, umin: uint32(spvenums.GlslStd450UMin), umax: uint32(spvenums.GlslStd450UMax)}
	var err error
	if w.u32, err = b.emitScalarType(ir.ScalarType{Kind: ir.ScalarUint, Width: 4}); err != nil {
		return err
	}
	if w.bool, err = b.emitScalarType(ir.ScalarType{Kind: ir.ScalarBool, Width: 1}); err != nil {
		return err
	}
	void := b.getVoidType()
	id := b.builder.AllocID()
	b.entryPointFuncIDs[epIdx] = id
	w.fn.Signature = Instruction{Opcode: spvenums.OpFunction, Words: []uint32{
		void, id, uint32(spvenums.FunctionControlNone), b.getFuncType(void, nil)}}
	w.open(b.builder.AllocID())
	defer func() { b.builder.funcSink = nil }()

	result := b.builder.AllocID()
	b.builder.funcAppend(Instruction{Opcode: spvenums.OpFunctionCall, Words: []uint32{resultID, result, body}})
	// The results are read by other invocations than those that wrote them.
	scope, err := b.emitU32Constant(uint32(spvenums.ScopeWorkgroup))
	if err != nil {
		return err
	}
	semantics, err := b.emitU32Constant(0x108) // WorkgroupMemory | AcquireRelease
	if err != nil {
		return err
	}
	b.builder.funcAppend(Instruction{Opcode: spvenums.OpControlBarrier, Words: []uint32{scope, scope, semantics}})

	if b.module.EntryPoints[epIdx].Stage == ir.StageTask {
		err = w.task(epIdx, result, resultID)
	} else {
		err = w.mesh(epIdx)
	}
	if err != nil {
		return err
	}
	b.builder.functions = append(b.builder.functions, w.fn.ToInstructions()...)
	return nil
}

// open starts a block; close ends it with a terminator.
func (w *meshWrapper) open(label uint32) {
	w.block = NewBlock(label)
	w.builder.funcSink = &w.block.Body
}

func (w *meshWrapper) close(op spvenums.Op, words ...uint32) {
	w.fn.Consume(w.block, Instruction{Opcode: op, Words: words})
	w.builder.funcSink = nil
}

func (w *meshWrapper) binary(op spvenums.Op, typeID, left, right uint32) uint32 {
	return w.builder.AddBinaryOp(op, typeID, left, right)
}

func (w *meshWrapper) constant(v uint32) uint32 {
	return w.builder.AddConstant(w.u32, v)
}

// task ends a task entry point: size, the value the shader returned, is the
// mesh dispatch. One the device cannot run is replaced by an empty one, as
// WebGPU does with an indirect dispatch past the limits.
func (w *meshWrapper) task(epIdx int, size, sizeTypeID uint32) error {
	var xyz [3]uint32
	for i := range xyz {
		xyz[i] = w.builder.AddCompositeExtract(w.u32, size, uint32(i))
	}
	if limits := w.options.TaskDispatchLimits; limits != nil {
		dim, total := w.constant(limits.MaxPerDimension), w.constant(limits.MaxTotal)
		over := uint32(0)
		add := func(cond uint32) {
			if over == 0 {
				over = cond
			} else {
				over = w.binary(spvenums.OpLogicalOr, w.bool, over, cond)
			}
		}
		for _, v := range xyz {
			add(w.binary(spvenums.OpUGreaterThan, w.bool, v, dim))
		}
		// The product, compared without overflowing: xy > total/z. With z at
		// zero nothing runs, whatever the others are.
		one, zero := w.constant(1), w.constant(0)
		pair := w.builder.AddTypeStruct(w.u32, w.u32)
		wide := w.binary(spvenums.OpUMulExtended, pair, xyz[0], xyz[1])
		add(w.binary(spvenums.OpINotEqual, w.bool, w.builder.AddCompositeExtract(w.u32, wide, 1), zero))
		z := w.builder.AddExtInst(w.u32, w.glslExtID, w.umax, xyz[2], one)
		most := w.binary(spvenums.OpUDiv, w.u32, total, z)
		add(w.binary(spvenums.OpUGreaterThan, w.bool, w.builder.AddCompositeExtract(w.u32, wide, 0), most))
		for i, v := range xyz {
			xyz[i] = w.builder.AddSelect(w.u32, over, zero, v)
		}
	}
	words := xyz[:]
	if payload := w.module.EntryPoints[epIdx].TaskPayload; payload != nil {
		words = append(words, w.globalIDs[*payload])
	}
	w.close(spvenums.OpEmitMeshTasksEXT, words...)
	return nil
}

// mesh ends a mesh entry point: it sets the counts and copies the vertices
// and primitives.
func (w *meshWrapper) mesh(epIdx int) error {
	info := w.module.EntryPoints[epIdx].MeshInfo
	if info == nil {
		return fmt.Errorf("spirv: mesh entry point %q names no output variable", w.module.EntryPoints[epIdx].Name)
	}
	w.output = w.globalIDs[info.OutputVariable]
	st, ok := w.module.Types[w.module.GlobalVariables[info.OutputVariable].Type].Inner.(ir.StructType)
	if !ok {
		return fmt.Errorf("spirv: mesh entry point %q: the output variable is no struct", w.module.EntryPoints[epIdx].Name)
	}
	member := map[ir.BuiltinValue]uint32{}
	for i, m := range st.Members {
		if m.Binding != nil {
			if bb, ok := (*m.Binding).(ir.BuiltinBinding); ok {
				member[bb.Builtin] = uint32(i)
			}
		}
	}

	index := w.entryBuiltinInput(epIdx, ir.BuiltinLocalInvocationIndex)
	if index == 0 {
		index = w.builder.AddVariable(w.emitPointerType(spvenums.StorageClassInput, w.u32), spvenums.StorageClassInput)
		w.builder.AddDecorate(index, spvenums.DecorationBuiltIn, uint32(spvenums.BuiltInLocalInvocationIndex))
		w.meshInterface[epIdx] = append(w.meshInterface[epIdx], index)
	}
	first := w.builder.AddLoad(w.u32, index)

	pointer := w.emitPointerType(spvenums.StorageClassWorkgroup, w.u32)
	count := func(builtin ir.BuiltinValue, most uint32) uint32 {
		v := w.builder.AddLoad(w.u32, w.builder.AddAccessChain(pointer, w.output, w.constant(member[builtin])))
		return w.builder.AddExtInst(w.u32, w.glslExtID, w.umin, v, w.constant(most))
	}
	vertices := count(ir.BuiltinVertexCount, info.MaxVertices)
	primitives := count(ir.BuiltinPrimitiveCount, info.MaxPrimitives)
	// An index past the vertices is undefined behavior in the driver, so it is
	// held to the last one, like every other index; without any vertex there is
	// nothing to hold it to, and no primitive either.
	last := uint32(0)
	if w.options.BoundsCheckPolicies.Index != backend.BoundsCheckUnchecked {
		zero, one := w.constant(0), w.constant(1)
		none := w.binary(spvenums.OpIEqual, w.bool, vertices, zero)
		primitives = w.builder.AddSelect(w.u32, none, zero, primitives)
		last = w.binary(spvenums.OpISub, w.u32, w.builder.AddExtInst(w.u32, w.glslExtID, w.umax, vertices, one), one)
	}
	w.builder.funcAppend(Instruction{Opcode: spvenums.OpSetMeshOutputsEXT, Words: []uint32{vertices, primitives}})

	size := w.module.EntryPoints[epIdx].Workgroup
	stride := w.constant(size[0] * size[1] * size[2])
	for _, part := range []struct {
		member       uint32
		element      ir.TypeHandle
		count, most  uint32
		perPrimitive bool
	}{
		{member[ir.BuiltinVertices], info.VertexOutputType, vertices, info.MaxVertices, false},
		{member[ir.BuiltinPrimitives], info.PrimitiveOutputType, primitives, info.MaxPrimitives, true},
	} {
		outputs, err := w.meshOutputs(epIdx, part.element, part.most, part.perPrimitive)
		if err != nil {
			return err
		}
		if err := w.copyLoop(first, stride, part.count, func(i uint32) error {
			return w.copyElement(outputs, part.element, part.member, i, last)
		}); err != nil {
			return err
		}
	}
	w.close(spvenums.OpReturn)
	return nil
}

// copyLoop runs body for i = first; i < count; i += stride.
func (w *meshWrapper) copyLoop(first, stride, count uint32, body func(i uint32) error) error {
	counter := w.builder.AllocID()
	w.fn.Variables = append(w.fn.Variables, Instruction{Opcode: spvenums.OpVariable, Words: []uint32{
		w.emitPointerType(spvenums.StorageClassFunction, w.u32), counter, uint32(spvenums.StorageClassFunction)}})
	header, check, inside, next, merge := w.builder.AllocID(), w.builder.AllocID(), w.builder.AllocID(), w.builder.AllocID(), w.builder.AllocID()
	w.builder.AddStore(counter, first)
	w.close(spvenums.OpBranch, header)

	w.open(header)
	w.builder.AddLoopMerge(merge, next, spvenums.LoopControlNone)
	w.close(spvenums.OpBranch, check)

	w.open(check)
	i := w.builder.AddLoad(w.u32, counter)
	w.close(spvenums.OpBranchConditional, w.binary(spvenums.OpULessThan, w.bool, i, count), inside, merge)

	w.open(inside)
	if err := body(i); err != nil {
		return err
	}
	w.close(spvenums.OpBranch, next)

	w.open(next)
	w.builder.AddStore(counter, w.binary(spvenums.OpIAdd, w.u32, i, stride))
	w.close(spvenums.OpBranch, header)

	w.open(merge)
	return nil
}

// copyElement copies element i of the array in member array of the shader's
// output variable to outputs.
func (w *meshWrapper) copyElement(outputs []meshOutput, element ir.TypeHandle, array, i, last uint32) error {
	st := w.module.Types[element].Inner.(ir.StructType)
	for _, out := range outputs {
		for slot, m := range out.members {
			handle := st.Members[m].Type
			typeID, err := w.emitTypeWithoutLayout(handle)
			if err != nil {
				return err
			}
			from := w.builder.AddAccessChain(w.emitPointerType(spvenums.StorageClassWorkgroup, typeID), w.output,
				w.constant(array), i, w.constant(m))
			value := w.builder.AddLoad(typeID, from)
			binding := *st.Members[m].Binding
			if bb, ok := binding.(ir.BuiltinBinding); ok {
				switch bb.Builtin {
				case ir.BuiltinTriangleIndices, ir.BuiltinLineIndices, ir.BuiltinPointIndex:
					if last != 0 {
						value = w.clampIndices(value, typeID, last, handle)
					}
				case ir.BuiltinPosition:
					if w.options.AdjustCoordinateSpace {
						if value, err = w.flipY(value, typeID); err != nil {
							return err
						}
					}
				}
			} else if w.needsF16Polyfill(handle) {
				if typeID, err = w.getF16PolyfillTypeID(handle); err != nil {
					return err
				}
				value = w.builder.AddUnaryOp(spvenums.OpFConvert, typeID, value)
			}
			at := []uint32{i}
			if out.block {
				at = append(at, w.constant(uint32(slot)))
			}
			w.builder.AddStore(w.builder.AddAccessChain(w.emitPointerType(spvenums.StorageClassOutput, typeID), out.varID, at...), value)
		}
	}
	return nil
}

func (w *meshWrapper) clampIndices(value, typeID, last uint32, handle ir.TypeHandle) uint32 {
	most := last
	if v, ok := w.module.Types[handle].Inner.(ir.VectorType); ok {
		parts := make([]uint32, v.Size)
		for i := range parts {
			parts[i] = last
		}
		most = w.builder.AddCompositeConstruct(typeID, parts...)
	}
	return w.builder.AddExtInst(typeID, w.glslExtID, w.umin, value, most)
}

func (w *meshWrapper) flipY(value, typeID uint32) (uint32, error) {
	f32, err := w.emitScalarType(ir.ScalarType{Kind: ir.ScalarFloat, Width: 4})
	if err != nil {
		return 0, err
	}
	y := w.builder.AddUnaryOp(spvenums.OpFNegate, f32, w.builder.AddCompositeExtract(f32, value, 1))
	id := w.builder.AllocID()
	w.builder.funcAppend(Instruction{Opcode: spvenums.OpCompositeInsert, Words: []uint32{typeID, id, y, value, 1}})
	return id, nil
}

// addMeshEntryModes adds the execution modes of a task or mesh entry point.
func (b *Backend) addMeshEntryModes(funcID uint32, ep *ir.EntryPoint) {
	b.builder.AddExecutionMode(funcID, spvenums.ExecutionModeLocalSize, ep.Workgroup[0], ep.Workgroup[1], ep.Workgroup[2])
	if ep.Stage != ir.StageMesh {
		return
	}
	switch ep.MeshInfo.Topology {
	case ir.MeshTopologyPoints:
		b.builder.AddExecutionMode(funcID, spvenums.ExecutionModeOutputPoints)
	case ir.MeshTopologyLines:
		b.builder.AddExecutionMode(funcID, spvenums.ExecutionModeOutputLinesEXT)
	default:
		b.builder.AddExecutionMode(funcID, spvenums.ExecutionModeOutputTrianglesEXT)
	}
	b.builder.AddExecutionMode(funcID, spvenums.ExecutionModeOutputVertices, ep.MeshInfo.MaxVertices)
	b.builder.AddExecutionMode(funcID, spvenums.ExecutionModeOutputPrimitivesEXT, ep.MeshInfo.MaxPrimitives)
}
