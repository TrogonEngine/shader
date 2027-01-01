package wgsl

import (
	"strings"
	"testing"

	"github.com/trogonengine/shader/ir"
	"github.com/trogonengine/shader/valid"
)

// TestTexturePrefixIdentifiers pins that only WGSL's predeclared texture
// types are read as textures. A user name that merely starts with
// "texture" (a function, a local, a struct, a member, a global) is an
// ordinary identifier; the lowerer used to read every such name as an
// image type, so a call to fn texture_lod failed as "not constructible".
func TestTexturePrefixIdentifiers(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"function texture_lod", `
fn texture_lod(x: f32) -> f32 { return x * 2.0; }
@fragment fn main() -> @location(0) vec4<f32> {
    return vec4<f32>(texture_lod(0.5));
}
`},
		{"function without underscore", `
fn textureLodBias(x: f32) -> f32 { return x + 1.0; }
fn texture(x: f32) -> f32 { return x; }
@fragment fn main() -> @location(0) vec4<f32> {
    return vec4<f32>(textureLodBias(texture(0.5)));
}
`},
		{"local texture_count", `
@compute @workgroup_size(1) fn main() {
    let texture_count = 3u;
    var texture_index: u32 = texture_count + 1u;
    texture_index += texture_count;
}
`},
		{"struct member", `
struct Material { texture_index: u32, texture_scale: f32, }
@group(0) @binding(0) var<uniform> material: Material;
@fragment fn main() -> @location(0) vec4<f32> {
    return vec4<f32>(f32(material.texture_index) * material.texture_scale);
}
`},
		{"struct named texture_info", `
struct texture_info { lod: f32, }
fn texture_info_lod(info: texture_info) -> f32 { return info.lod; }
@fragment fn main() -> @location(0) vec4<f32> {
    let info = texture_info(2.0);
    return vec4<f32>(texture_info_lod(info));
}
`},
		{"global named after a texture", `
@group(0) @binding(0) var texture_atlas: texture_2d<f32>;
@group(0) @binding(1) var texture_sampler: sampler;
fn texture_lod(uv: vec2<f32>) -> vec4<f32> {
    return textureSampleLevel(texture_atlas, texture_sampler, uv, 0.0);
}
@fragment fn main() -> @location(0) vec4<f32> {
    return texture_lod(vec2<f32>(0.5));
}
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			module, _, err := Parse(tt.src, ParseOptions{})
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if _, err := valid.Validate(module, valid.Options{}); err != nil {
				t.Fatalf("Validate: %v", err)
			}
			for _, ty := range module.Types {
				if _, ok := ty.Inner.(ir.ImageType); ok && !strings.Contains(tt.src, "texture_2d") {
					t.Fatalf("module has an image type %+v, want none", ty.Inner)
				}
			}
		})
	}
}

// TestTextureTypesStillLower checks every WGSL texture type against the
// image type it lowers to.
func TestTextureTypesStillLower(t *testing.T) {
	tests := []struct {
		decl string
		want ir.ImageType
	}{
		{"texture_1d<f32>", ir.ImageType{Dim: ir.Dim1D, Class: ir.ImageClassSampled, SampledKind: ir.ScalarFloat}},
		{"texture_2d<u32>", ir.ImageType{Dim: ir.Dim2D, Class: ir.ImageClassSampled, SampledKind: ir.ScalarUint}},
		{"texture_2d_array<i32>", ir.ImageType{Dim: ir.Dim2D, Arrayed: true, Class: ir.ImageClassSampled, SampledKind: ir.ScalarSint}},
		{"texture_3d<f32>", ir.ImageType{Dim: ir.Dim3D, Class: ir.ImageClassSampled, SampledKind: ir.ScalarFloat}},
		{"texture_cube<f32>", ir.ImageType{Dim: ir.DimCube, Class: ir.ImageClassSampled, SampledKind: ir.ScalarFloat}},
		{"texture_cube_array<f32>", ir.ImageType{Dim: ir.DimCube, Arrayed: true, Class: ir.ImageClassSampled, SampledKind: ir.ScalarFloat}},
		{"texture_multisampled_2d<f32>", ir.ImageType{Dim: ir.Dim2D, Multisampled: true, Class: ir.ImageClassSampled, SampledKind: ir.ScalarFloat}},
		{"texture_depth_2d", ir.ImageType{Dim: ir.Dim2D, Class: ir.ImageClassDepth}},
		{"texture_depth_2d_array", ir.ImageType{Dim: ir.Dim2D, Arrayed: true, Class: ir.ImageClassDepth}},
		{"texture_depth_cube", ir.ImageType{Dim: ir.DimCube, Class: ir.ImageClassDepth}},
		{"texture_depth_cube_array", ir.ImageType{Dim: ir.DimCube, Arrayed: true, Class: ir.ImageClassDepth}},
		{"texture_depth_multisampled_2d", ir.ImageType{Dim: ir.Dim2D, Multisampled: true, Class: ir.ImageClassDepth}},
		{"texture_storage_1d<rgba8unorm, write>", ir.ImageType{Dim: ir.Dim1D, Class: ir.ImageClassStorage, StorageFormat: ir.StorageFormatRgba8Unorm, StorageAccess: ir.StorageAccessStore}},
		{"texture_storage_2d<rgba8unorm, write>", ir.ImageType{Dim: ir.Dim2D, Class: ir.ImageClassStorage, StorageFormat: ir.StorageFormatRgba8Unorm, StorageAccess: ir.StorageAccessStore}},
		{"texture_storage_2d_array<rgba8unorm, write>", ir.ImageType{Dim: ir.Dim2D, Arrayed: true, Class: ir.ImageClassStorage, StorageFormat: ir.StorageFormatRgba8Unorm, StorageAccess: ir.StorageAccessStore}},
		{"texture_storage_3d<rgba8unorm, write>", ir.ImageType{Dim: ir.Dim3D, Class: ir.ImageClassStorage, StorageFormat: ir.StorageFormatRgba8Unorm, StorageAccess: ir.StorageAccessStore}},
		{"texture_external", ir.ImageType{Dim: ir.Dim2D, Class: ir.ImageClassExternal}},
	}
	for _, tt := range tests {
		t.Run(tt.decl, func(t *testing.T) {
			src := "@group(0) @binding(0) var t: " + tt.decl + ";\n"
			module, _, err := Parse(src, ParseOptions{})
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			var global *ir.GlobalVariable
			for i := range module.GlobalVariables {
				if module.GlobalVariables[i].Name == "t" {
					global = &module.GlobalVariables[i]
				}
			}
			if global == nil {
				t.Fatal("global t not lowered")
			}
			got, ok := module.Types[global.Type].Inner.(ir.ImageType)
			if !ok {
				t.Fatalf("t has type %T, want ir.ImageType", module.Types[global.Type].Inner)
			}
			if got != tt.want {
				t.Fatalf("t lowered to %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestUnknownTextureTypeRejected checks that a name shaped like a texture
// type but not one of WGSL's is an unknown type, not a 2D texture.
func TestUnknownTextureTypeRejected(t *testing.T) {
	for _, decl := range []string{"texture_lod", "texture_2d_foo<f32>", "texture_count<f32>"} {
		t.Run(decl, func(t *testing.T) {
			src := "@group(0) @binding(0) var t: " + decl + ";\n"
			if _, _, err := Parse(src, ParseOptions{}); err == nil {
				t.Fatalf("Parse accepted var t: %s", decl)
			}
		})
	}
}

// TestVecMatPrefixIdentifiers: only vec2..vec4 and matCxR are type
// generators. A user function named vecs or matte is an ordinary call; the
// lowerer used to read any four-letter vec name as a vector constructor.
func TestVecMatPrefixIdentifiers(t *testing.T) {
	src := `
fn vecs(x: f32) -> f32 { return x * 2.0; }
fn vec5(x: f32) -> f32 { return x + 1.0; }
fn mat2x9(x: f32) -> f32 { return x - 1.0; }
fn matte(x: f32) -> f32 { return x; }
@fragment fn main() -> @location(0) vec4<f32> {
    let m = mat2x3<f32>(vec3<f32>(1.0), vec3<f32>(2.0));
    return vec4<f32>(vecs(vec5(mat2x9(matte(m[1].x)))));
}
`
	module, _, err := Parse(src, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := valid.Validate(module, valid.Options{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
