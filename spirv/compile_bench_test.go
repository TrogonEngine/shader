package spirv_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/trogonengine/shader/spirv"
	"github.com/trogonengine/shader/wgsl"
)

// benchShaders are gg's production shaders, smallest to largest.
var benchShaders = []string{
	"stencil_fill.wgsl",
	"blit.wgsl",
	"convex.wgsl",
	"sdf_render.wgsl",
	"fine.wgsl",
	"flatten.wgsl",
}

const benchShaderDir = "../testdata/upstream/github.com/gogpu/gg/internal/gpu/shaders"

// BenchmarkCompile measures Compile alone (IR to SPIR-V) on real shaders of
// several sizes; each is parsed once outside the timed loop.
func BenchmarkCompile(b *testing.B) {
	for _, name := range benchShaders {
		src, err := os.ReadFile(filepath.Join(benchShaderDir, name))
		if err != nil {
			b.Fatal(err)
		}
		module, _, err := wgsl.Parse(string(src), wgsl.ParseOptions{})
		if err != nil {
			b.Fatalf("%s: %v", name, err)
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(src)))
			var out []byte
			for i := 0; i < b.N; i++ {
				out, _, err = spirv.Compile(module, spirv.Options{Version: spirv.Version1_3})
				if err != nil {
					b.Fatal(err)
				}
			}
			runtime.KeepAlive(out)
		})
	}
}
