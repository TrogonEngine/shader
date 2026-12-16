// Copyright 2025 The GoGPU Authors
// SPDX-License-Identifier: MIT

package ir_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/wgsl"
)

// corpusModules lowers every WGSL shader under the repository's test data
// that parses, keyed by path.
func corpusModules(tb testing.TB) map[string]*ir.Module {
	tb.Helper()
	out := map[string]*ir.Module{}
	for _, root := range []string{"../testdata", "../snapshot/testdata"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".wgsl") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			m, _, perr := wgsl.Parse(string(src), wgsl.ParseOptions{})
			if perr == nil {
				out[path] = m
			}
			return nil
		})
		if err != nil {
			tb.Fatal(err)
		}
	}
	if len(out) < 100 {
		tb.Fatalf("only %d corpus shaders parsed", len(out))
	}
	return out
}

// TestCloneImplementationsAgree checks, on every corpus shader, that the
// generated Clone and the earlier reflection Clone give modules equal to the source, that none of them shares memory
// with the source, and that every interface in the IR holds its kind by
// value in the corpus.
func TestCloneImplementationsAgree(t *testing.T) {
	impls := map[string]func(*ir.Module) *ir.Module{
		"generated": (*ir.Module).Clone,
		"reflect":   ir.CloneReflect,
	}
	for path, src := range corpusModules(t) {
		srcRefs := collectRefs(reflect.ValueOf(src).Elem(), map[uintptr]string{}, "Module", t, path)
		for name, clone := range impls {
			c := clone(src)
			if !reflect.DeepEqual(c, src) {
				t.Errorf("%s: %s clone differs from the source", path, name)
				continue
			}
			cRefs := collectRefs(reflect.ValueOf(c).Elem(), map[uintptr]string{}, "Module", t, path)
			for addr, where := range cRefs {
				if srcWhere, ok := srcRefs[addr]; ok {
					t.Errorf("%s: %s clone shares %s with the source's %s", path, name, where, srcWhere)
					break
				}
			}
		}
	}
}

// collectRefs records the address of every pointer target, non-empty slice
// backing array and map reachable from v, with a path for messages.
func collectRefs(v reflect.Value, seen map[uintptr]string, path string, t *testing.T, file string) map[uintptr]string {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return seen
		}
		if v.Elem().Type().Size() > 0 {
			seen[v.Pointer()] = path
		}
		collectRefs(v.Elem(), seen, path, t, file)
	case reflect.Slice:
		if v.IsNil() || v.Cap() == 0 {
			return seen
		}
		seen[uintptr(unsafe.Pointer(v.Pointer()))] = path
		for i := range v.Len() {
			collectRefs(v.Index(i), seen, path+"[]", t, file)
		}
	case reflect.Map:
		if v.IsNil() {
			return seen
		}
		seen[v.Pointer()] = path
		for it := v.MapRange(); it.Next(); {
			collectRefs(it.Value(), seen, path+"{}", t, file)
		}
	case reflect.Interface:
		if v.IsNil() {
			return seen
		}
		if v.Elem().Kind() == reflect.Pointer {
			t.Errorf("%s: %s holds a pointer kind %s; the IR stores kinds by value", file, path, v.Elem().Type())
		}
		collectRefs(v.Elem(), seen, path+"."+v.Elem().Type().Name(), t, file)
	case reflect.Struct:
		for i := range v.NumField() {
			collectRefs(v.Field(i), seen, path+"."+v.Type().Field(i).Name, t, file)
		}
	case reflect.Array:
		for i := range v.Len() {
			collectRefs(v.Index(i), seen, path+"[]", t, file)
		}
	}
	return seen
}

// TestGeneratedClonePanicsOnUnknownKind shows what a kind added to the IR
// without regenerating clone_gen.go does at run time: Clone refuses it
// instead of sharing it. TestGeneratedCloneIsUpToDate (in
// ir/internal/clonegen) catches the same omission before it ships.
func TestGeneratedClonePanicsOnUnknownKind(t *testing.T) {
	m := &ir.Module{GlobalExpressions: []ir.Expression{{Kind: struct{ ir.ExpressionKind }{}}}}
	defer func() {
		if recover() == nil {
			t.Error("Clone accepted an expression kind it does not list")
		}
	}()
	_ = m.Clone()
}

var cloneBenchShaders = []string{
	"../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders/flatten.wgsl",
	"../snapshot/testdata/rust/in/wgsl/boids.wgsl",
	"../snapshot/testdata/rust/in/wgsl/overrides.wgsl",
	"../snapshot/testdata/rust/in/wgsl/shadow.wgsl",
}

// BenchmarkCloneImpl compares the three Clone implementations; run with
// -bench CloneImpl -count N and alternate rounds for a fair comparison.
func BenchmarkCloneImpl(b *testing.B) {
	for _, path := range cloneBenchShaders {
		src, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		m, _, err := wgsl.Parse(string(src), wgsl.ParseOptions{})
		if err != nil {
			b.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(path), ".wgsl")
		for _, impl := range []struct {
			name  string
			clone func(*ir.Module) *ir.Module
		}{
			{"reflect", ir.CloneReflect},
			{"generated", (*ir.Module).Clone},
		} {
			b.Run(name+"/"+impl.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					_ = impl.clone(m)
				}
			})
		}
	}
}

// A caller building an IR by hand can store a pointer in a kind interface
// even when the parser always stores a value.
func TestClonePointerKinds(t *testing.T) {
	depth := &ir.EarlyDepthAllow{}
	inner := &ir.StructType{Members: []ir.StructMember{{Name: "original"}}}
	var typedNil *ir.ScalarType
	m := &ir.Module{
		EntryPoints: []ir.EntryPoint{{EarlyDepthTest: depth}},
		Types:       []ir.Type{{Inner: inner}, {Inner: typedNil}},
	}
	c := m.Clone()
	if !reflect.DeepEqual(c, m) {
		t.Fatal("clone changed pointer-backed kinds or typed nil")
	}
	if c.EntryPoints[0].EarlyDepthTest == depth {
		t.Fatal("early depth test aliases original")
	}
	copyInner, ok := c.Types[0].Inner.(*ir.StructType)
	if !ok || copyInner == inner {
		t.Fatal("struct kind was not copied")
	}
	copyInner.Members[0].Name = "changed"
	if inner.Members[0].Name != "original" {
		t.Fatal("struct member aliases original")
	}
}
