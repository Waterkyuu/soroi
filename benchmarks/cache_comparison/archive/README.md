# Archived cache comparison samples

This archive preserves ten historical sample files collected between October 31
and November 20, 2026. Their original bytes are unchanged. The latest landed
single-key snapshot baseline remains in the parent directory; new routine
comparisons use [the cache matrix](../../cache_matrix/README.md).

## Read a dataset

From the repository root, list the archived datasets:

```sh
tar -tzf benchmarks/cache_comparison/archive/historical-samples.tar.gz
```

The command lists the ten dataset names documented below. Read one dataset
without extracting files into the working tree:

```sh
tar -xOf benchmarks/cache_comparison/archive/historical-samples.tar.gz before-darwin-arm64.txt
```

The output begins with `goos: darwin`, `goarch: arm64`, the comparison module
name and `cpu: Apple M3 Pro`, followed by the original benchmark samples.
The SHA-256 values below identify each uncompressed dataset. Source commits
also retain the original paths in Git history.

## Datasets

### 443a17e-baseline-darwin-arm64.txt

Added: 2026-11-19. Source commit: `65f9af93561f556ad9251257a6b13f84b0a46066`.

SHA-256: `98094e22f8ac47392ac3a313db56c848d14e5ebca663375412013f59614d376d`.

### 443a17e-otter-paired-darwin-arm64.txt

Added: 2026-11-19. Source commit: `65f9af93561f556ad9251257a6b13f84b0a46066`.

SHA-256: `85c9c77cd432887ffb4e761c881464b70cded305140ae4b05aa5a243874f04ad`.

### after-darwin-arm64.txt

Added: 2026-10-31. Source commit: `e395e66d633808e8124606498ba8c30b45768407`.

SHA-256: `a80d91ab7646f0fbb39225e9dc02dd6a01eb46ac0d69dec9f9c10709254f2a5a`.

### before-darwin-arm64.txt

Added: 2026-10-31. Source commit: `24978bb0b7cf4c5b8701b503dbce6d1f5a23249a`.

SHA-256: `8b9e1afacc678ef9b0fce5010d5c311031801f72474aa303b57bcc25c907ed8c`.

### default-counter-darwin-arm64.txt

Added: 2026-11-20. Source commit: `7bc81ac6cad6a077062148e75ca8147b236a000b`.

SHA-256: `4ff2831eeba9ea64121ab3e53c4d2b5e050076296751be12998686b497541a29`.

### default-publication-darwin-arm64.txt

Added: 2026-11-20. Source commit: `7bc81ac6cad6a077062148e75ca8147b236a000b`.

SHA-256: `cac74f642f533d9e3f37c57f37ce31950eca4de3e8e48b1e23ef3b25ae6450d3`.

### eager-snapshot-darwin-arm64.txt

Added: 2026-11-19. Source commit: `a5a5f47c260655cfccbb7dd8234203f33dd90a67`.

SHA-256: `71c49418ff80cc2038b9e0b21ce6bfceb8b5ce05914e422c1c30ac91c4a17447`.

### history-matrix-darwin-arm64.txt

Added: 2026-11-19. Source commit: `443a17ecac297a34ce5102e856ac0615357e7551`.

SHA-256: `4ab825649c08df3fc7a29955dab8558071fc68eaef45a01cd0be9ee343e13e35`.

### lazy-get-darwin-arm64.txt

Added: 2026-11-19. Source commit: `e24452d67b3ff6eff95e18851d3026758350f5f7`.

SHA-256: `f0613bc922a6327740cc9b4bf0e3360f9fc1f64e52f338c1456732d6159f537d`.

### optimized-gctime-write-snapshot-darwin-arm64.txt

Added: 2026-11-19. Source commit: `c30b878e0be65b2dd1c425d481aa8230626d9a72`.

SHA-256: `a9656c5ff4db9e66ec4ad71150d9c877e200d2b2babb732547283d0376e75aef`.
