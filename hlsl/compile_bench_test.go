package hlsl_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/hlsl"
	"github.com/trogonengine/shader/wgsl"
)

// hlslBenchShaders are real corpus shaders: two from Rust naga's snapshot
// inputs that are heavy on vector and matrix types, and gg's production
// shaders.
var hlslBenchShaders = []string{
	"../snapshot/testdata/rust/in/wgsl/operators.wgsl",
	"../snapshot/testdata/rust/in/wgsl/abstract-types-var.wgsl",
	"../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders/sdf_render.wgsl",
	"../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders/fine.wgsl",
	"../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders/flatten.wgsl",
}

// BenchmarkCompileCorpus measures Compile alone (IR to HLSL) on real shaders;
// each is parsed once outside the timed loop.
func BenchmarkCompileCorpus(b *testing.B) {
	for _, path := range hlslBenchShaders {
		src, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		module, _, err := wgsl.Parse(string(src), wgsl.ParseOptions{})
		if err != nil {
			b.Fatalf("%s: %v", path, err)
		}
		name := filepath.Base(path)
		b.Run(name[:len(name)-len(".wgsl")], func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(src)))
			var out string
			for i := 0; i < b.N; i++ {
				out, _, err = hlsl.Compile(module, hlsl.Options{ShaderModel: backend.ShaderModel{Major: 6, Minor: 6}})
				if err != nil {
					b.Fatal(err)
				}
			}
			runtime.KeepAlive(out)
		})
	}
}
