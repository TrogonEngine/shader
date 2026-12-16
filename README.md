# Trogon Shader

A shader compiler in Go. It turns WGSL into SPIR-V, MSL, HLSL, GLSL and experimental DXIL. It also reads SPIR-V, and GLSL in preview.

[Documentation](https://trogonengine.github.io/docs/shader/) · [All modules](https://trogonengine.github.io/docs/#modules) · Fork of [gogpu/naga](https://github.com/gogpu/naga)

## Install

**Requirements:** Go 1.25 or newer

```sh
go get github.com/trogonengine/shader@main
```

The package name is `naga`. Use `@main`: the older tags come from upstream and carry its module path.

## Use in Go

`spirvBytes, err := naga.Compile(source)` compiles WGSL to SPIR-V. The [examples](example_test.go) cover validation, overrides and the other targets.

## Compile from the command line

```sh
git clone https://github.com/TrogonEngine/shader.git
cd shader
go install ./cmd/nagac
nagac -o shader.spv snapshot/testdata/own/in/compute_basic.wgsl
```

Put Go’s bin directory on `PATH` before running `nagac`.
Use [spvdis](cmd/spvdis) to inspect SPIR-V or [dxilval](cmd/dxilval) to validate DXIL on Windows.

## Documentation

- [Architecture](docs/ARCHITECTURE.md)
- [Contributing](CONTRIBUTING.md)

## License

[MIT](LICENSE). The compiler follows the design of [Rust naga](https://github.com/gfx-rs/wgpu/tree/trunk/naga) and tests against its [shader corpus](snapshot/testdata/rust/README.md).
