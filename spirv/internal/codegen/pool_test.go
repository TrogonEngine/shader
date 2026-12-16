package codegen

import (
	"bytes"
	"sync"
	"testing"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/wgsl"
)

// poolCase is one module and the options to write it with.
type poolCase struct {
	name    string
	module  *ir.Module
	options Options
}

func poolCases(t *testing.T) []poolCase {
	t.Helper()
	var cases []poolCase
	add := func(name string, m *ir.Module) {
		cases = append(cases,
			poolCase{name, m, DefaultOptions()},
			poolCase{name + "/debug", m, Options{Version: Version1_3, Debug: true}},
			poolCase{name + "/zero", m, Options{}},
		)
		for _, ep := range m.EntryPoints {
			opts := DefaultOptions()
			opts.EntryPoint = &backend.EntryPointSelector{Stage: ep.Stage, Name: ep.Name}
			cases = append(cases, poolCase{name + "/" + ep.Name, m, opts})
		}
	}
	add("vertex", buildVertexModule())
	add("fragment", buildFragModule())
	for _, bc := range spirvBenchShaders {
		m, _, err := wgsl.Parse(bc.source, wgsl.ParseOptions{})
		if err != nil {
			t.Fatalf("%s: %v", bc.name, err)
		}
		add(bc.name, m)
	}
	return cases
}

// TestCompileMatchesNewBackend checks that Compile, which takes its Backend
// from a pool, writes what a new Backend writes, whatever the pooled Backend
// wrote before, and that the binary it returns shares no memory with it.
func TestCompileMatchesNewBackend(t *testing.T) {
	cases := poolCases(t)
	want := make([][]byte, len(cases))
	for i, c := range cases {
		out, err := NewBackend(c.options).Compile(c.module)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		want[i] = out
	}
	var kept [][]byte
	for round := 0; round < 3; round++ {
		for i := range cases {
			// Walk the cases in a different order each round.
			j := i
			if round == 1 {
				j = len(cases) - 1 - i
			}
			c := cases[j]
			got, err := Compile(c.module, c.options)
			if err != nil {
				t.Fatalf("round %d %s: %v", round, c.name, err)
			}
			if !bytes.Equal(got, want[j]) {
				t.Fatalf("round %d %s: pooled output differs from a new Backend's", round, c.name)
			}
			kept = append(kept, got)
		}
	}
	// Later compiles must not have written over earlier results.
	n := 0
	for round := 0; round < 3; round++ {
		for i := range cases {
			j := i
			if round == 1 {
				j = len(cases) - 1 - i
			}
			if !bytes.Equal(kept[n], want[j]) {
				t.Fatalf("round %d %s: result changed after later compiles", round, cases[j].name)
			}
			n++
		}
	}
}

// TestCompileConcurrent writes modules from many goroutines at once; run
// with -race it checks that no two compiles share a pooled Backend.
func TestCompileConcurrent(t *testing.T) {
	cases := poolCases(t)
	want := make([][]byte, len(cases))
	for i, c := range cases {
		out, err := NewBackend(c.options).Compile(c.module)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		want[i] = out
	}
	var wg sync.WaitGroup
	errs := make(chan string, 8*len(cases))
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for k := range cases {
				i := (k + g) % len(cases)
				got, err := Compile(cases[i].module, cases[i].options)
				if err != nil || !bytes.Equal(got, want[i]) {
					errs <- cases[i].name
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for name := range errs {
		t.Errorf("%s: concurrent pooled output differs", name)
	}
}

// TestReleaseDropsModule checks that a Backend back in the pool holds no
// module, options or typing of the last compile.
func TestReleaseDropsModule(t *testing.T) {
	b := NewBackend(Options{Version: Version1_3, Debug: true})
	if _, err := b.Compile(buildVertexModule()); err != nil {
		t.Fatal(err)
	}
	b.release()
	if b.module != nil || b.typifiers != nil || b.globalExprFn != nil || b.globalTypes != nil || b.filter != nil {
		t.Error("release kept the module or its typing")
	}
	if b.options.Debug || b.options.Version != (Version{}) {
		t.Error("release kept the options")
	}
	if len(b.typeIDs) != 0 || len(b.globalExprs) != 0 {
		t.Error("release kept per-module caches")
	}
}
