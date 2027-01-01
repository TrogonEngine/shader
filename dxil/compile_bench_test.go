package dxil_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/trogonengine/shader/backend"
	"github.com/trogonengine/shader/dxil"
	"github.com/trogonengine/shader/wgsl"
)

// dxilBenchShaders are gg's production shaders the DX12 backend compiles,
// smallest to largest.
var dxilBenchShaders = []string{
	"shaders/msdf_text.wgsl",
	"shaders/fine.wgsl",
	"shaders/coarse.wgsl",
	"shaders/blend.wgsl",
	"shaders/flatten.wgsl",
	"tilecompute/shaders/coarse.wgsl",
}

const dxilBenchDir = "../testdata/upstream/github.com/gogpu/gg/internal/gpu"

// BenchmarkCompile measures Compile alone (IR to DXIL container) on real
// shaders, every entry point of each; each shader is parsed once outside the
// timed loop.
func BenchmarkCompile(b *testing.B) {
	for _, name := range dxilBenchShaders {
		src, err := os.ReadFile(filepath.Join(dxilBenchDir, name))
		if err != nil {
			b.Fatal(err)
		}
		module, _, err := wgsl.Parse(string(src), wgsl.ParseOptions{})
		if err != nil {
			b.Fatalf("%s: %v", name, err)
		}
		opts := make([]dxil.Options, 0, len(module.EntryPoints))
		for _, ep := range module.EntryPoints {
			o := dxil.DefaultOptions()
			o.EntryPoint = &backend.EntryPointSelector{Stage: ep.Stage, Name: ep.Name}
			if _, _, err := dxil.Compile(module, o); err != nil {
				var vErr *backend.VersionError
				if !errors.As(err, &vErr) || vErr.Space != backend.VersionShaderModel {
					b.Fatalf("%s %s: %v", name, ep.Name, err)
				}
				o.ShaderModel = backend.ShaderModel(vErr.Required)
			}
			opts = append(opts, o)
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(src)))
			var out []byte
			for i := 0; i < b.N; i++ {
				for _, o := range opts {
					out, _, err = dxil.Compile(module, o)
					if err != nil {
						b.Fatal(err)
					}
				}
			}
			runtime.KeepAlive(out)
		})
	}
}
