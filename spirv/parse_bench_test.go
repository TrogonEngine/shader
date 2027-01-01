package spirv_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/trogonengine/shader/spirv"
	"github.com/trogonengine/shader/wgsl"
)

// BenchmarkParse measures Parse (the SPIR-V frontend, SPIR-V to IR) on the
// SPIR-V this package writes for gg's production shaders; the input is built
// once outside the timed loop.
func BenchmarkParse(b *testing.B) {
	for _, name := range append(benchShaders, "msdf_text.wgsl") {
		src, err := os.ReadFile(filepath.Join(benchShaderDir, name))
		if err != nil {
			b.Fatal(err)
		}
		module, _, err := wgsl.Parse(string(src), wgsl.ParseOptions{})
		if err != nil {
			b.Fatalf("%s: %v", name, err)
		}
		words, _, err := spirv.Compile(module, spirv.Options{})
		if err != nil {
			b.Fatalf("%s: %v", name, err)
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(words)))
			for i := 0; i < b.N; i++ {
				parsed, _, err := spirv.Parse(words, spirv.ParseOptions{})
				if err != nil {
					b.Fatal(err)
				}
				runtime.KeepAlive(parsed)
			}
		})
	}
}
