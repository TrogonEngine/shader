# SPIR-V

Import `github.com/trogonengine/shader/spirv` to read a SPIR-V binary or compile a shader module.

```go
module, _, err := spirv.Parse(data, spirv.ParseOptions{})
if err != nil {
    return err
}
binary, info, err := spirv.Compile(module, spirv.Options{})
```

[Compile](spirv.go) leaves the input untouched. The low-level writer lives in [internal/codegen](internal/codegen).

Run `go test ./spirv/...` from the repository root.

[Example](backend_example_test.go) · [Parser](parse.go) · [SPIR-V specification](https://registry.khronos.org/SPIR-V/specs/unified1/SPIRV.html) · [MIT license](../LICENSE)
