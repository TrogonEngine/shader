# shader

TrogonEngine’s fork of [gogpu/naga](https://github.com/gogpu/naga) compiles WGSL to SPIR-V, MSL, HLSL, GLSL and experimental DXIL in Go. It also reads SPIR-V and supports GLSL input in preview.

## Use in Go

With Go 1.25 or later, run these commands in your application module to match the [SDK pin](https://github.com/TrogonEngine/trogon/blob/main/go.mod).

```sh
go mod edit -replace=github.com/gogpu/naga@v0.22.8=github.com/trogonengine/shader@v0.22.9-0.20261213003058-c7d3a4fd8451
go get github.com/gogpu/naga@v0.22.8
```

Keep the import `github.com/gogpu/naga`. Call `spirvBytes, err := naga.Compile(source)` for WGSL to SPIR-V. See [examples](example_test.go) for validation, overrides and other targets.

## Compile from the command line

```sh
git clone https://github.com/TrogonEngine/shader.git
cd shader
go install ./cmd/nagac
nagac -o shader.spv snapshot/testdata/own/in/compute_basic.wgsl
```

Put Go’s bin directory on `PATH` before running `nagac`.
Use [spvdis](cmd/spvdis) to inspect SPIR-V or [dxilval](cmd/dxilval) to validate DXIL on Windows.

[Architecture](docs/ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) · [MIT license](LICENSE)

The compiler follows [Rust naga](https://github.com/gfx-rs/wgpu/tree/trunk/naga)’s design and tests against its [shader corpus](snapshot/testdata/rust/README.md).
