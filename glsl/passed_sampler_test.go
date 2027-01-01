package glsl_test

import (
	"regexp"
	"testing"

	"github.com/trogonengine/shader/glsl"
	"github.com/trogonengine/shader/wgsl"
)

// Every texture is declared under its own name. A sample in a helper has to
// use that name, also when the sampler is an argument or nothing calls the
// helper.
func TestSampledTexturesAreDeclared(t *testing.T) {
	for name, source := range map[string]string{
		"sampler passed": `
@group(0) @binding(0) var a: texture_2d<f32>;
@group(0) @binding(1) var b: texture_2d<f32>;
@group(0) @binding(2) var s: sampler;
fn pick(q: sampler, uv: vec2<f32>) -> vec4<f32> {
    return textureSampleLevel(a, q, uv, 0.0) + textureSampleLevel(b, q, uv, 0.0);
}
@fragment fn fs(@location(0) uv: vec2<f32>) -> @location(0) vec4<f32> { return pick(s, uv); }`,
		"helper not called": `
@group(0) @binding(0) var a: texture_2d<f32>;
@group(0) @binding(1) var b: texture_2d<f32>;
@group(0) @binding(2) var c: texture_2d<f32>;
@group(0) @binding(3) var s: sampler;
fn unused(uv: vec2<f32>) -> vec4<f32> { return textureSampleLevel(c, s, uv, 0.0); }
@fragment fn fs(@location(0) uv: vec2<f32>) -> @location(0) vec4<f32> {
    return textureSampleLevel(a, s, uv, 0.0) + textureSampleLevel(b, s, uv, 0.0);
}`,
	} {
		t.Run(name, func(t *testing.T) {
			module, _, err := wgsl.Parse(source, wgsl.ParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			first := ""
			for range 20 {
				out, _, err := glsl.Compile(module, glsl.Options{LangVersion: glsl.Version330})
				if err != nil {
					t.Fatal(err)
				}
				if first == "" {
					first = out
				} else if out != first {
					t.Fatalf("the output changes between runs:\n%s\n%s", first, out)
				}
			}
			for _, m := range regexp.MustCompile(`textureLod\((\w+)`).FindAllStringSubmatch(first, -1) {
				if !regexp.MustCompile(`uniform (highp )?sampler2D ` + m[1] + `;`).MatchString(first) {
					t.Errorf("%s is sampled but not declared in\n%s", m[1], first)
				}
			}
		})
	}
}
