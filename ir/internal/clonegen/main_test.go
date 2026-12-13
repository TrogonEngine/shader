// Copyright 2025 The GoGPU Authors
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"testing"
)

// TestGeneratedCloneIsUpToDate fails when the IR has a type, field or kind
// that ir/clone_gen.go does not copy, for example a new expression or
// statement kind: run go generate ./ir.
func TestGeneratedCloneIsUpToDate(t *testing.T) {
	want, err := Generate("../..")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../clone_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("ir/clone_gen.go is out of date with the IR types; run go generate ./ir")
	}
}
