package glsl_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/glsl"
	"github.com/trogonengine/shader/wgsl"
)

// glslBenchShaders are real corpus shaders: two from Rust naga's snapshot
// inputs that are heavy on binary expressions and vector types, and gg's
// production shaders.
var glslBenchShaders = []string{
	"../snapshot/testdata/rust/in/wgsl/operators.wgsl",
	"../snapshot/testdata/rust/in/wgsl/abstract-types-var.wgsl",
	"../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders/sdf_render.wgsl",
	"../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders/fine.wgsl",
	"../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders/flatten.wgsl",
}

// BenchmarkCompileCorpus measures Compile alone (IR to GLSL) on real
// shaders, for GLSL 4.50 and ES 3.10; each shader is parsed once outside the
// timed loop and every entry point is written in each iteration.
func BenchmarkCompileCorpus(b *testing.B) {
	versions := []struct {
		name string
		v    glsl.Version
	}{
		{"450", glsl.Version450},
		{"es310", glsl.VersionES310},
	}
	for _, path := range glslBenchShaders {
		src, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		module, _, err := wgsl.Parse(string(src), wgsl.ParseOptions{})
		if err != nil {
			b.Fatalf("%s: %v", path, err)
		}
		name := filepath.Base(path)
		name = name[:len(name)-len(".wgsl")]
		for _, ver := range versions {
			b.Run(name+"/"+ver.name, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(src)))
				var out string
				for i := 0; i < b.N; i++ {
					for _, ep := range module.EntryPoints {
						out, _, err = glsl.Compile(module, glsl.Options{
							LangVersion: ver.v,
							EntryPoint:  &backend.EntryPointSelector{Stage: ep.Stage, Name: ep.Name},
						})
						if err != nil {
							b.Fatal(err)
						}
					}
				}
				runtime.KeepAlive(out)
			})
		}
	}
}
