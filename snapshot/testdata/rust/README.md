# Rust naga test corpus

[in](in) holds WGSL, SPIR-V assembly, GLSL and test parameters from [Rust naga](https://github.com/gfx-rs/wgpu/tree/trunk/naga/tests). [out](out) holds reference translations and IR. See [derived fixtures](../rust-derived/README.md) for assembled SPIR-V and GLSL translations.

Keep vendored files byte-exact. [MANIFEST.json](MANIFEST.json) records the source commit, Git object IDs and SHA-256 hashes for `TestRustCorpusIntegrity`.

## Refresh

Set `WGPU` to a clean gfx-rs/wgpu checkout at the desired commit. This command replaces the corpus from Git objects. Run it from the Go module root.

```sh
go run ./internal/cmd/corpussync sync -wgpu "$WGPU" -out snapshot/testdata/rust
```

Regenerate derived fixtures at the same commit and review all test differences.

© The gfx-rs developers. Choose [Apache 2.0](LICENSE.APACHE) or [MIT](LICENSE.MIT).
