// SPDX-License-Identifier: MIT

package irutil

import (
	"slices"

	"github.com/trogonengine/shader/ir"
)

// NonUniform reports whether the value of an expression may differ between the
// invocations of one draw or dispatch. A backend must mark such an index into
// a binding array: without the mark many GPUs read the texture of the first
// invocation for all of them.
//
// It follows expressions only, not control flow or calls, so it answers true
// for everything it cannot prove: a needless mark costs little, a missing one
// draws the wrong texture. Rust naga's analyzer
// (Uniformity::non_uniform_result) is more exact.
func NonUniform(module *ir.Module, fn *ir.Function, handle ir.ExpressionHandle) bool {
	return nonUniform(module, fn, handle, 0)
}

func nonUniform(module *ir.Module, fn *ir.Function, handle ir.ExpressionHandle, depth int) bool {
	if depth > 20 {
		return true // Too deep to follow
	}
	if int(handle) >= len(fn.Expressions) {
		return false
	}

	expr := fn.Expressions[handle]
	switch e := expr.Kind.(type) {
	case ir.Literal, ir.ExprConstant, ir.ExprOverride, ir.ExprZeroValue:
		return false
	case ir.ExprSplat:
		return nonUniform(module, fn, e.Value, depth+1)
	case ir.ExprFunctionArgument:
		return nonUniformArgument(fn, e.Index)
	case ir.ExprGlobalVariable:
		return nonUniformGlobal(module, e.Variable)
	case ir.ExprLocalVariable:
		return true // Local variables are non-uniform (could have been written with non-uniform data)
	case ir.ExprLoad:
		return nonUniform(module, fn, e.Pointer, depth+1)
	case ir.ExprAccess:
		return anyNonUniform(module, fn, depth, e.Base, e.Index)
	case ir.ExprAccessIndex:
		return nonUniform(module, fn, e.Base, depth+1)
	case ir.ExprUnary:
		return nonUniform(module, fn, e.Expr, depth+1)
	case ir.ExprBinary:
		return anyNonUniform(module, fn, depth, e.Left, e.Right)
	case ir.ExprSelect:
		return anyNonUniform(module, fn, depth, e.Condition, e.Accept, e.Reject)
	case ir.ExprAs:
		return nonUniform(module, fn, e.Expr, depth+1)
	case ir.ExprCompose:
		return anyNonUniform(module, fn, depth, e.Components...)
	case ir.ExprSwizzle:
		return nonUniform(module, fn, e.Vector, depth+1)
	default:
		return true // Conservative: unknown expressions are non-uniform
	}
}

// anyNonUniform reports whether one of the parts of an expression at depth is
// not uniform.
func anyNonUniform(module *ir.Module, fn *ir.Function, depth int, parts ...ir.ExpressionHandle) bool {
	return slices.ContainsFunc(parts, func(part ir.ExpressionHandle) bool {
		return nonUniform(module, fn, part, depth+1)
	})
}

// nonUniformArgument: arguments may differ, such as the inputs of a fragment,
// unless they are built-ins with one value per workgroup.
func nonUniformArgument(fn *ir.Function, index uint32) bool {
	if int(index) >= len(fn.Arguments) || fn.Arguments[index].Binding == nil {
		return true
	}
	bb, ok := (*fn.Arguments[index].Binding).(ir.BuiltinBinding)
	return !ok || bb.Builtin != ir.BuiltinWorkGroupID && bb.Builtin != ir.BuiltinNumWorkGroups
}

func nonUniformGlobal(module *ir.Module, variable ir.GlobalVariableHandle) bool {
	if int(variable) >= len(module.GlobalVariables) {
		return false
	}
	switch gv := &module.GlobalVariables[variable]; gv.Space {
	case ir.SpaceUniform, ir.SpaceHandle:
		return false
	case ir.SpaceWorkGroup:
		return false // One value for the group
	case ir.SpaceStorage:
		return gv.Access.Contains(ir.StorageAccessStore) // Another invocation may write it
	default:
		return true // Private and function memory
	}
}
