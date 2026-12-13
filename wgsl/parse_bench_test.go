package wgsl

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// parseBenchShaders are real shaders of several sizes: a small compute
// shader from the wgpu examples, then gg's production shaders.
var parseBenchShaders = []struct{ name, path string }{
	{"hello_compute", "github.com/gfx-rs/wgpu/examples/standalone/01_hello_compute/src/shader.wgsl"},
	{"blit", "github.com/gogpu/gg/internal/gpu/shaders/blit.wgsl"},
	{"textured_quad", "github.com/gogpu/gg/internal/gpu/shaders/textured_quad.wgsl"},
	{"stencil_fill", "github.com/gogpu/gg/internal/gpu/shaders/stencil_fill.wgsl"},
	{"convex", "github.com/gogpu/gg/internal/gpu/shaders/convex.wgsl"},
	{"sdf_render", "github.com/gogpu/gg/internal/gpu/shaders/sdf_render.wgsl"},
	{"fine", "github.com/gogpu/gg/internal/gpu/shaders/fine.wgsl"},
	{"flatten", "github.com/gogpu/gg/internal/gpu/shaders/flatten.wgsl"},
}

// BenchmarkParseCorpus measures Parse (lexing, parsing and lowering WGSL to
// IR) on real shaders of several sizes.
func BenchmarkParseCorpus(b *testing.B) {
	for _, sh := range parseBenchShaders {
		src, err := os.ReadFile(filepath.Join("../testdata/upstream", sh.path))
		if err != nil {
			b.Fatal(err)
		}
		source := string(src)
		b.Run(sh.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(source)))
			for i := 0; i < b.N; i++ {
				module, _, err := Parse(source, ParseOptions{})
				if err != nil {
					b.Fatal(err)
				}
				runtime.KeepAlive(module)
			}
		})
	}
}
