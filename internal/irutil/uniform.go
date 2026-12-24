// SPDX-License-Identifier: MIT

package irutil

import "github.com/trogonengine/shader/ir"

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
	case ir.Literal:
		return false // Constants are uniform
	case ir.ExprConstant:
		return false // Constants are uniform
	case ir.ExprOverride:
		return false // Overrides are uniform
	case ir.ExprZeroValue:
		return false // Zero values are uniform
	case ir.ExprSplat:
		return nonUniform(module, fn, e.Value, depth+1)
	case ir.ExprFunctionArgument:
		// Function arguments are non-uniform unless they're specific per-workgroup builtins
		if int(e.Index) < len(fn.Arguments) {
			arg := &fn.Arguments[e.Index]
			if arg.Binding != nil {
				if bb, ok := (*arg.Binding).(ir.BuiltinBinding); ok {
					switch bb.Builtin {
					case ir.BuiltinWorkGroupID, ir.BuiltinNumWorkGroups:
						return false
					}
				}
			}
		}
		return true // Most function arguments are non-uniform (fragment inputs, etc.)
	case ir.ExprGlobalVariable:
		if int(e.Variable) < len(module.GlobalVariables) {
			gv := &module.GlobalVariables[e.Variable]
			switch gv.Space {
			case ir.SpaceUniform:
				return false // Uniform data
			case ir.SpaceWorkGroup:
				return false // Workgroup memory is per-group (uniform within group)
			case ir.SpaceHandle:
				return false // Handle space (textures/samplers) is uniform
			case ir.SpaceStorage:
				if !gv.Access.Contains(ir.StorageAccessStore) {
					return false // Read-only storage is uniform
				}
				return true // Read-write storage is non-uniform
			default:
				return true // Private, Function are non-uniform
			}
		}
		return false
	case ir.ExprLocalVariable:
		return true // Local variables are non-uniform (could have been written with non-uniform data)
	case ir.ExprLoad:
		return nonUniform(module, fn, e.Pointer, depth+1)
	case ir.ExprAccess:
		// Non-uniform if either base or index is non-uniform
		return nonUniform(module, fn, e.Base, depth+1) || nonUniform(module, fn, e.Index, depth+1)
	case ir.ExprAccessIndex:
		return nonUniform(module, fn, e.Base, depth+1)
	case ir.ExprUnary:
		return nonUniform(module, fn, e.Expr, depth+1)
	case ir.ExprBinary:
		return nonUniform(module, fn, e.Left, depth+1) || nonUniform(module, fn, e.Right, depth+1)
	case ir.ExprSelect:
		return nonUniform(module, fn, e.Condition, depth+1) ||
			nonUniform(module, fn, e.Accept, depth+1) ||
			nonUniform(module, fn, e.Reject, depth+1)
	case ir.ExprAs:
		return nonUniform(module, fn, e.Expr, depth+1)
	case ir.ExprCompose:
		for _, comp := range e.Components {
			if nonUniform(module, fn, comp, depth+1) {
				return true
			}
		}
		return false
	case ir.ExprSwizzle:
		return nonUniform(module, fn, e.Vector, depth+1)
	default:
		return true // Conservative: unknown expressions are non-uniform
	}
}
