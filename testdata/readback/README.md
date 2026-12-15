# GPU readback cases

The compiler checks every case against the [reference reader](../../internal/readback/spec.go) and each applicable backend. [gpu](https://github.com/TrogonEngine/gpu) runs the shaders on GPUs and compares output buffers bit for bit.

## Add a case

1. Pair `<area>/<name>.wgsl` with `<area>/<name>.json`. Use lowercase words joined by hyphens, one compute entry point and small workgroups. For foldable inputs, test both [literal](loops/collatz-lit.wgsl) and [runtime](loops/collatz-rt.wgsl) values.
2. Derive expected words from WGSL semantics. Explain them in the shader or `desc`. Leave a sentinel beyond the final write to catch overruns.
3. Run `go test -run 'TestReadbackCorpusCompile|TestReadbackReadmeExample' .` from the module root. This needs no GPU.

## Case format

```json
{
  "format": 1,
  "desc": "The loop writes 1 through 4 and leaves the last word untouched",
  "entry": "main",
  "workgroups": [1, 1, 1],
  "bindings": [
    {"binding": 0, "kind": "storage-rw", "len": 5, "fill": "0xDEADBEEF",
     "expect": [[1, 2, 3, 4, "fill"]]}
  ]
}
```

All top-level fields shown are required. Use format 1 unless a failure needs `skip` (format 2). Readers accept older formats and reject unknown fields and newer formats. Supply three positive workgroup counts.

Optional fields include `constants` keyed by decimal override ID or name (numbers, 0 or 1 for booleans), `requires` (include `shader-f16` exactly when used) and `knownFailures`. Skip adapters missing a required feature.

## Bindings

- Include each buffer used by the entry point once, all in group 0. Match its binding number and kind (`storage-read`, `storage-rw` or `uniform`). Size it for the declared type, counting one element for a runtime array.
- Give either `words` or `len` with optional `fill` (default 0). A word is an unsigned 32-bit integer or `0x` plus 1–8 hex digits. Encode negatives and floats as raw bits. Optional `type` affects diagnostics only (`u32` by default, `i32` or `f32`).
- At least one `storage-rw` binding must have `expect`. Only these buffers can be checked. Each checked buffer must equal one complete listed alternative. The string `"fill"` means the initial fill value.

## Known failures

Each `knownFailures` entry requires a `backend` (`vulkan`, `software`, `metal`, `gles`, `dx12-fxc` or `dx12-dxil`), a tracking `card` (local ID or `gogpu/<repo>:<ID>`) and a one-line `reason`. Optional `adapter` and `driver` filters match case-insensitive substrings.

- A matching failure is expected. An unexpected pass or unmatched failure fails the run.
- Use `"skip": true` only for hangs or device loss. Report the card without dispatching. Retest manually before removing the entry.
- Compile failures need an unfiltered entry for every affected backend, including both Vulkan and software for SPIR-V. Skip compilation for features the backend never exposes.

Remove local failures in the fix PR. For a wgpu fix, first publish a compiler revision without the entry, then update the compiler pin in the same wgpu PR as the fix.

## Corpus discovery

wgpu appends `/testdata/readback` to the directory from `go list -m -f '{{.Dir}}' github.com/trogonengine/shader`. If empty, read `Dir` from `go mod download -json github.com/trogonengine/shader@<pinned>`. A missing corpus fails the test.
