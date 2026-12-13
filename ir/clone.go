// Copyright 2025 The GoGPU Authors
// SPDX-License-Identifier: MIT

package ir

//go:generate go run ./internal/clonegen

// Clone returns a deep copy of the module: no slice, map or pointer in the
// result is shared with m, so the copy can be changed freely without
// affecting m. It returns nil for a nil module.
//
// Backends that rewrite a module before emitting it (override processing,
// inlining, the DXIL passes) work on a clone, so a caller can compile one
// module many times, for different pipelines or backends.
//
// Matches Rust naga's #[derive(Clone)] on Module, which
// back::pipeline_constants::process_overrides clones before changing it.
// Like the derive, the copy follows the module's types: clone_gen.go is
// generated from them by ir/internal/clonegen (go generate ./ir), and
// TestGeneratedCloneIsUpToDate fails when a new IR field or kind was added
// without regenerating it. Parts that hold no references (handles, enums,
// most expression kinds) are copied by assignment or shared, since a value
// boxed in an interface cannot be changed in place.
func (m *Module) Clone() *Module {
	if m == nil {
		return nil
	}
	c := *m
	fixModule(&c)
	return &c
}
