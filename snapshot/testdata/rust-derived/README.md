# Derived Rust naga fixtures

Regenerate these outputs at the [vendored commit](../rust/MANIFEST.json). Never edit generated files by hand.

- `out/` contains IR before and after compaction plus translations of [ptr-deref-test](../own/in/ptr-deref-test.wgsl).
- `spv/` holds binaries assembled from vendored SPIR-V. Pin SPIR-V 1.6 so the assembler’s default cannot change the header.
- `row-major/` covers matrix loads and stores. See [provenance](row-major/PROVENANCE.md) for missing Rust outputs.
- `glsl/` contains MSL, HLSL and SPIR-V outputs and [translation failures](glsl/SKIPPED.md).

From the Go module root, rebuild SPIR-V and GLSL outputs using SPIRV-Tools v2026.1 and `NAGA_CLI` set to naga-cli 30.0.0 built at the pinned commit.

```sh
src=snapshot/testdata/rust
dst=snapshot/testdata/rust-derived
for f in "$src"/in/spv/*.spvasm; do
  spirv-as --target-env spv1.6 -o "$dst/spv/$(basename "$f" .spvasm).spv" "$f"
done
go run ./internal/cmd/glslgoldens -naga "$NAGA_CLI" -in "$src/in/glsl" -out "$dst/glsl"
```

After regenerating all outputs, refresh [MANIFEST.json](MANIFEST.json) with `go run ./internal/cmd/corpussync manifest -dir snapshot/testdata/rust-derived -kind derived`. Update source flags when the upstream commit changes. Verify with `go test ./snapshot -run 'TestRustCorpusIntegrity|TestSPVCorpus(Binaries|Assembly)'`.

Derived from gfx-rs/wgpu, © The gfx-rs developers. Choose [Apache 2.0](../rust/LICENSE.APACHE) or [MIT](../rust/LICENSE.MIT).
