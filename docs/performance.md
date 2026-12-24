# Performance Baseline (Phase 4)

This document records the public performance baseline for the pure-Go CPU
renderer and release binary measured at commit `5df4d9a` (`feat(raster):
highlight selected primitives`). All numbers below come from real benchmark
runs executed on the host described below; none are estimated or extrapolated.
Renderer micro-benchmarks and end-to-end CLI timings are reported separately,
and shared-machine wall-clock numbers are **not** used as hard CI pass/fail
thresholds.

## 1. Measurement environment and protocol

| Item | Value |
|---|---|
| Host hardware | ThinkBook 16 running WSL2 (Windows 11 Linux guest) |
| CPU | Intel Core Ultra 7 155H, as exposed to the guest: 4 cores / 8 threads (`lscpu`: `Core(s) per socket: 4`, `Thread(s) per core: 2`, `CPU(s): 8`); 24 MiB L3 |
| Memory | 15.62 GiB RAM (`MemTotal` 16,378,076 kB) |
| OS / kernel | `linux/amd64`, kernel `6.6.87.2-microsoft-standard-WSL2` |
| Go toolchain | Locked Go `1.27.3 linux/amd64` (`.tools/go/bin/go`) |
| Build settings | `CGO_ENABLED=0`, **no `-race`**, `go test` for micro-benchmarks; CLI binary built with `go build -tags=mygo_nowebview -trimpath -ldflags="-s -w"` |
| Background load | Shared WSL2 guest with other lightweight agent tasks running. Recorded 1-minute load averages (`/proc/loadavg`): committed suite start `2.93` / end `5.31`; overlay suite start `1.69` / end `3.35` |

Protocol and metric definitions:

- Each Go benchmark case ran with `-count=5` and `-benchtime=500ms` (committed
  benchmarks) or `-benchtime=400ms` (supplementary scenarios), so each median
  aggregates 5 independent benchmark iterations. The tables also show the
  min–max spread across those 5 iterations so variance is visible.
- **Physical pixels** are the destination `image.RGBA` dimensions (`w×h`).
  **Internal pixels** are the render target dimensions after `Options.Scale`,
  computed with `max(1, round(dim × scale))` (matching `reportPixelCounts`).
  MP means megapixels (10⁶ pixels). Example: 4K `3840×2160` at scale `0.35` has
  `8.294` physical MP and `1.016` internal MP (`1344×756`).
- **Allocations** (`B/op` and `allocs/op` from `-benchmem`) are heap allocations
  per render call while the destination image and renderer instance are reused.
  Parallel worker scheduling produces small run-to-run variance in band/task
  allocations; ranges show the observed min–max across the samples.
- Earlier reference results on the **same host** are also cited where useful:
  - `public-after-final.txt` from the `perf(raster): speed up resolve and
    destination copy` task (ancestor commit `7a1a206`, 5 × 500 ms on the 4555
    scene, before the selection-highlight commit), column "Earlier 7a1a206 run".
  - The `BenchmarkRenderSelection` earlier run on `ac74e3c`/`5df4d9a` code
    (7 × 500 ms, Workers=1) shown in section 9.1.
- Pure renderer micro-benchmarks measure `internal/raster.Renderer.Render` on a
  pre-compiled scene and **exclude** scene compilation, window event handling,
  GTK/AppKit/Win32 presentation, and PNG encoding. CLI timings include the full
  process lifetime. Neither is a substitute for a native window end-to-end P95
  measurement on target OS displays (still pending; see `packaging/README.md`).

## 2. Workload definitions

- **4555-primitive scene** (`makeBenchmarkScene` in
  `internal/raster/benchmark_test.go`): deterministic synthetic grid with
  **1,500 spheres, 2,815 bond cylinders, and 240 line segments = 4,555 primitives**
  (`25×12×5` lattice positions, spacing 2.3 Å). Camera `OrthoHeight = 34` Å.
  `BenchmarkPick` uses 4,096 deterministic points on a 1280×720 image.
- **High-coverage CPK dense lattice** (supplementary benchmark, run via
  `go test -overlay=...` with no repository Go file modified): 120 spheres
  cycling C, N, O elements (Bondi van der Waals radii 1.70, 1.55, 1.52 Å) placed
  on a `6×5×4` grid with 2.3 Å spacing inside a `13.8×11.5×9.2` Å cell. CPK mode
  emits 120 spheres, 0 bond cylinders, and 12 cell lines. Camera is fitted to the
  projected bounding box × 1.05 margin; non-background pixel coverage is
  measured directly from the rendered RGBA buffer (background is the modal
  pixel value) and reported as `coverage-pct`. `3×3×3` replication of that cell
  gives **3,240 CPK spheres** (59.27% coverage).
- **Local zoom**: camera `OrthoHeight` divided by 4× or 10× relative to the fitted
  camera while keeping viewport physical size fixed at `1920×1080`. Zooming in
  increases per-primitive screen footprint and overdraw.
- **4K / Retina**: 1920×1080 (2.074 MP), 3840×2160 4K UHD (8.294 MP; identical
  backing pixel size to a logical 1920×1080 window on a 2× HiDPI display),
  3024×1964 (5.939 MP, native panel resolution of a 14.2-inch Retina laptop),
  and 5120×2880 (14.75 MP, 5K Retina).
- **Supercell stress (bonded crystal)**: synthetic diamond-cubic silicon cell
  (`a = b = c = 5.43` Å, 90° angles, periodic on all three axes, 8 Si atoms/cell).
  `chem.InferBonds` produces **16 inferred bond templates per base cell**
  (nearest-neighbor Si–Si distance 2.35 Å). These bonds are **inferred**, not
  file-provided chemistry. Scene compilation expands supercells non-destructively
  with `MaxCellInstances = 10000` (the scene/viewer default cap). Cylinders and
  spheres below are exact compiled scene counts; `L` is the 12 cell-box lines.
  - `testdata/corpus/p21c-explicit-ops.cif` (4 expanded C atoms/cell) was also
    checked via CLI: its atoms are far apart enough that `InferBonds` finds
    **0 bonds**, so it is **not** used as a bond-cylinder stress case.

## 3. 4555-primitive 1080p / 4K baseline (`BenchmarkRender`)

Default camera (`OrthoHeight = 34`). All rows have 4,555 primitives (1,500
spheres, 2,815 cylinders, 240 lines). Earlier reference values come from
`public-after-final.txt` (commit `7a1a206`, same hardware).

| Physical | Scale | Workers | Physical pixels | Internal pixels | Fresh median (ms) | Fresh range (ms) | Earlier 7a1a206 median (range) (ms) | Allocations per render |
|---|---:|---:|---|---|---:|---:|---|---|
| 720p | 1 | 1 | 1280×720 | 1280×720 | 39.485 | 39.13–39.75 | 36.255 (35.97–37.69) | 192 B / 2 |
| 720p | 1 | auto | 1280×720 | 1280×720 | 9.715 | 9.41–10.14 | 8.490 (8.46–9.07) | 2,592–3,929 B / 48–50 |
| 720p | 0.5 | auto | 1280×720 | 640×360 | 3.648 | 3.60–3.80 | 3.248 (3.21–3.27) | 2,592–2,638 B / 48 |
| 1080p | 1 | auto | 1920×1080 | 1920×1080 | 19.208 | 18.76–19.63 | 16.425 (15.26–17.04) | 2,592–2,700 B / 48 |
| 1080p | 0.75 | auto | 1920×1080 | 1440×810 | 12.149 | 11.86–12.18 | 10.339 (10.15–10.60) | 2,592–2,632 B / 48 |
| 1080p | 0.5 | auto | 1920×1080 | 960×540 | 6.783 | 6.57–6.94 | 5.628 (5.59–5.70) | 2,592–2,603 B / 48 |
| 1080p | 0.35 | auto | 1920×1080 | 672×378 | 4.482 | 4.38–4.59 | 3.757 (3.74–3.83) | 2,592 B / 48 |
| 4K | 1 | auto | 3840×2160 | 3840×2160 | 68.749 | 67.77–71.94 | 59.867 (58.02–60.43) | 2,592 B / 48 |
| 4K | 0.75 | auto | 3840×2160 | 2880×1620 | 40.651 | 39.70–41.40 | 35.770 (33.49–36.10) | 2,592–2,600 B / 48 |
| 4K | 0.5 | auto | 3840×2160 | 1920×1080 | 21.470 | 20.81–21.74 | 18.510 (18.41–18.65) | 2,592–2,596 B / 48 |
| 4K | 0.35 | auto | 3840×2160 | 1344×756 | 13.851 | 13.39–14.26 | 11.563 (11.07–12.02) | 2,592–2,594 B / 48 |

Notes on the comparison:

- At `1920×1080` scale 1, the fresh run on `5df4d9a` measured **19.208 ms**
  (18.761–19.629 ms), and the earlier `7a1a206` run measured **16.425 ms**
  (15.265–17.039 ms). At `3840×2160` scale 1, fresh measured **68.749 ms**
  (67.773–71.939 ms) vs earlier **59.867 ms** (58.016–60.431 ms). The fresh run
  had higher background load (1-minute load average rising from 2.93 to 5.31 in a
  shared WSL2 guest), illustrating why wall-clock numbers are reported with
  ranges and not enforced as hard thresholds.
- Allocations in multi-worker renders are ~2.6 KB/op and 48 allocs/op; single
  worker (`workers1`) is **192 B/op and 2 allocs/op**. Pixel loops themselves do
  not allocate per pixel.

## 4. Interactive pixel-budget baseline (`BenchmarkInteractivePixelBudget`)

Multi-worker auto mode on the 4555-primitive scene. Scale is derived as
`sqrt(budget / physical_pixels)`; internal pixel dimensions are exact rounded
values.

| Physical | Pixel budget | Scale | Internal pixels | Median (ms) | Range (ms) | Allocations |
|---|---:|---:|---|---:|---:|---|
| 1920×1080 | 0.5 MP | 0.4910 | 943×530 (0.4998 MP) | 6.756 | 6.68–6.97 | 2,592 B / 48 |
| 3840×2160 | 0.5 MP | 0.2455 | 943×530 (0.4998 MP) | 9.909 | 9.71–9.95 | 2,592–2,653 B / 48 |
| 1920×1080 | 1 MP | 0.6944 | 1333×750 (0.9998 MP) | 10.784 | 10.73–11.05 | 2,592–2,629 B / 48 |
| 3840×2160 | 1 MP | 0.3472 | 1333×750 (0.9998 MP) | 14.369 | 13.76–14.69 | 2,592 B / 48 |
| 1920×1080 | 1.5 MP | 0.8505 | 1633×919 (1.5007 MP) | 14.881 | 14.58–15.38 | 2,592–2,595 B / 48 |
| 3840×2160 | 1.5 MP | 0.4253 | 1633×919 (1.5007 MP) | 18.285 | 17.09–18.96 | 2,592–2,598 B / 48 |

## 5. High-coverage CPK baseline

Pre-compiled CPK scenes, multi-worker auto mode. Coverage is the measured
fraction of non-background pixels in the rendered physical-size image.

| Scene primitives | Physical pixels | Scale | Internal pixels | Coverage | Median (ms) | Range (ms) | Allocations |
|---|---:|---:|---|---:|---:|---:|---|
| 120 spheres + 12 lines (132 total) | 1920×1080 | 1 | 1920×1080 | 55.91% | 12.312 | 11.29–13.49 | 3,574–4,777 B / 48–50 |
| 120 spheres + 12 lines (132 total) | 1920×1080 | 0.75 | 1440×810 | 55.90% | 6.820 | 6.51–7.49 | 3,125–3,451 B / 48 |
| 120 spheres + 12 lines (132 total) | 1920×1080 | 0.5 | 960×540 | 55.93% | 3.669 | 3.59–4.07 | 2,903–2,910 B / 48 |
| 120 spheres + 12 lines (132 total) | 3840×2160 | 1 | 3840×2160 | 55.91% | 47.460 | 45.49–52.01 | 6,738–7,257 B / 49 |
| 120 spheres + 12 lines (132 total) | 3840×2160 | 0.5 | 1920×1080 | 55.91% | 15.141 | 15.01–15.50 | 3,836–3,928 B / 48 |
| 120 spheres + 12 lines (132 total) | 3840×2160 | 0.35 | 1344×756 | 55.92% | 10.136 | 10.12–10.36 | 3,421–3,459 B / 48 |
| 3,240 spheres + 12 lines (3252 total) | 1920×1080 | 1 | 1920×1080 | 59.27% | 31.274 | 30.43–32.08 | 5,080–5,273 B / 49 |
| 3,240 spheres + 12 lines (3252 total) | 1920×1080 | 0.5 | 960×540 | 59.26% | 9.453 | 9.23–9.71 | 3,353–3,369 B / 48 |

## 6. Local zoom baseline

Physical size is fixed at `1920×1080` (2.074 physical MP) for every row.

| Scene | Zoom relative to fit | Scale | Internal pixels | Coverage | Median (ms) | Range (ms) | Allocations |
|---|---|---:|---|---:|---:|---:|---|
| 4555 ball-and-stick | fit-1x | 1 | 1920×1080 | 60.54% | 17.683 | 17.51–18.87 | 5,448–5,562 B / 48 |
| 4555 ball-and-stick | fit-1x | 0.5 | 960×540 | 60.54% | 6.385 | 6.33–6.66 | 3,609–3,684 B / 48 |
| 4555 ball-and-stick | zoom-4x | 1 | 1920×1080 | 70.95% | 21.966 | 20.76–22.15 | 6,128–6,305 B / 48–49 |
| 4555 ball-and-stick | zoom-4x | 0.5 | 960×540 | 70.95% | 6.816 | 6.58–6.90 | 3,700–3,768 B / 48 |
| 4555 ball-and-stick | zoom-10x | 1 | 1920×1080 | 76.04% | 34.805 | 31.48–35.33 | 7,896–8,313 B / 49 |
| 4555 ball-and-stick | zoom-10x | 0.5 | 960×540 | 76.04% | 10.582 | 9.98–11.15 | 4,242–4,319 B / 48 |
| 120-sphere CPK | zoom-4x | 1 | 1920×1080 | 98.62% | 19.065 | 18.39–19.71 | 4,147–4,288 B / 48 |
| 120-sphere CPK | zoom-8x | 1 | 1920×1080 | 98.73% | 16.759 | 16.31–17.56 | 3,290–3,325 B / 48 |

Observations on this host:

- Ball-and-stick 4× and 10× linear zoom keep all 4,555 primitives in the scene.
  At scale 1, 4× zoom is 21.97 ms median and 10× zoom is 34.81 ms median
  (crossing the plan's 33 ms reference budget on this host). At scale 0.5
  (`960×540` internal pixels), they drop to 6.82 ms and 10.58 ms.
- CPK zoom saturates screen coverage at ~98.6–98.7%, yet renders in
  16.76–19.07 ms at full 1080p internal resolution — faster than zoomed
  ball-and-stick because CPK omits long diagonal bond lines and cylinders.

## 7. Retina / HiDPI baseline (`BenchmarkBaselineRetina`)

4555-primitive scene at native Retina panel pixel dimensions, multi-worker auto.
A logical 1920×1080 viewport at 2× scaling is `3840×2160` physical pixels
(already covered in section 3).

| Physical pixels | Physical MP | Scale | Internal pixels (internal MP) | Median (ms) | Range (ms) | Allocations |
|---|---:|---:|---|---:|---:|---|
| 3024×1964 | 5.939 | 1 | 3024×1964 (5.939 MP) | 53.681 | 52.77–56.06 | 11,875 B / 50 |
| 3024×1964 | 5.939 | 0.75 | 2268×1473 (3.341 MP) | 32.299 | 30.99–33.38 | 7,896–8,313 B / 49 |
| 3024×1964 | 5.939 | 0.5 | 1512×982 (1.485 MP) | 17.196 | 16.87–17.48 | 5,448–5,686 B / 48 |
| 5120×2880 | 14.750 | 1 | 5120×2880 (14.750 MP) | 143.894 | 139.50–151.04 | 27,346–27,384 B / 54–55 |
| 5120×2880 | 14.750 | 0.75 | 3840×2160 (8.294 MP) | 85.447 | 83.32–88.78 | 17,444 B / 52 |
| 5120×2880 | 14.750 | 0.5 | 2560×1440 (3.686 MP) | 44.327 | 41.77–47.19 | 10,018–10,843 B / 50 |

At 5K Retina (`5120×2880`, 14.75 MP) scale 0.5 (`2560×1440` internal pixels)
still takes 44.33 ms median, above 33 ms. Full-panel native Retina rendering is
for stationary Final quality, not interactive dragging on this CPU.

## 8. Bonded supercell stress baseline (diamond Si, inferred bonds)

Base cell: 8 Si atoms, 16 inferred bond templates. Scene compilation policy
omits dangling bonds whose endpoint leaves the generated supercell occurrence
set, which is why bond cylinder counts grow slightly sublinearly relative to
`cells³ × 16`.

### 8.1 Render-only baseline (multi-worker auto)

Columns show sphere count / bond cylinder count / cell line count / total
primitive count.

| Supercell | Spheres / Cyl / Lines / Total prims | Physical pixels | Scale | Internal pixels | Median (ms) | Range (ms) | Allocations |
|---|---|---|---:|---|---:|---:|---|
| 2×2×2 | 64 / 86 / 12 / 162 | 1920×1080 | 1 | 1920×1080 | 6.456 | 6.36–6.61 | 2,853–2,875 B / 48 |
| 2×2×2 | 64 / 86 / 12 / 162 | 1920×1080 | 0.5 | 960×540 | 2.930 | 2.58–3.09 | 2,704–2,721 B / 48 |
| 4×4×4 | 512 / 844 / 12 / 1,368 | 1920×1080 | 1 | 1920×1080 | 11.796 | 11.44–13.54 | 3,075–3,101 B / 48 |
| 4×4×4 | 512 / 844 / 12 / 1,368 | 1920×1080 | 0.5 | 960×540 | 4.379 | 4.25–4.65 | 2,771–2,799 B / 48 |
| 8×8×8 | 4,096 / 7,448 / 12 / 11,556 | 1920×1080 | 1 | 1920×1080 | 23.649 | 23.35–25.45 | 3,584–3,639 B / 48 |
| 8×8×8 | 4,096 / 7,448 / 12 / 11,556 | 1920×1080 | 0.5 | 960×540 | 8.008 | 7.92–8.56 | 2,917–2,961 B / 48 |
| 10×10×10 | 8,000 / 14,830 / 12 / 22,842 | 1920×1080 | 1 | 1920×1080 | 31.487 | 29.89–33.77 | 3,849–3,946 B / 48–49 |
| 10×10×10 | 8,000 / 14,830 / 12 / 22,842 | 1920×1080 | 0.5 | 960×540 | 11.470 | 11.34–11.68 | 3,040–3,075 B / 48 |
| 10×10×10 | 8,000 / 14,830 / 12 / 22,842 | 3840×2160 | 0.35 | 1344×756 | 22.471 | 22.05–23.12 | 3,489–3,534 B / 48 |

### 8.2 Scene compilation cost (`internal/scene.Compile`)

Measured separately per call with a fresh scene allocation (this is what
`SetSceneParams` pays when a supercell multiplier changes, not per rendered frame).

| Supercell | Expanded primitives (excl. 12 lines) | Compile median (range) | Heap per compile | Alloc count |
|---|---|---|---|---|
| 2×2×2 | 64 spheres + 86 cylinders | 0.021 (0.02–0.02) ms | 0.06 MB/op | 22 |
| 4×4×4 | 512 spheres + 844 cylinders | 0.151 (0.14–0.15) ms | 0.42 MB/op | 28 |
| 8×8×8 | 4,096 spheres + 7,448 cylinders | 2.016 (1.96–2.06) ms | 5.30 MB/op | 42 |
| 10×10×10 | 8,000 spheres + 14,830 cylinders | 4.851 (4.69–5.06) ms | 11.84 MB/op | 48–49 |

The default instance cap (`DefaultMaxCellInstances = 10000` atom occurrences)
is enforced: on the CLI, a `12×12×12` supercell of the 4-atom P21/c test cell
(6,912 atom occurrences) succeeds, whereas `16×16×16` (16,384 occurrences)
exits with code 1 and `scene: limit exceeded: atom occurrences exceed 10000`.

## 9. Selection highlight, cancellation, picking, and bond inference

### 9.1 Selection highlight (`BenchmarkRenderSelection`, Workers=1, 1920×1080)

Fresh run on `5df4d9a` (5 × 500 ms) compared with the earlier selection-task run
(7 × 500 ms on `ac74e3c`/`5df4d9a` code on this same host). Physical and internal
size are both 1920×1080 (2.074 MP).

| Case | Selected primitives | Fresh median (range) ms | Fresh allocations | Earlier 7-count median ms | Earlier allocations |
|---|---:|---|---|---:|---|
| Unselected | 0 / 4,555 | 88.657 (87.76–89.08) | 192 B / 2 | 81.914 | 192 B, 2 allocs |
| Partial (stride 7: 215 spheres + 403 cyl + 35 lines) | 653 / 4,555 | 90.463 (90.22–92.15) | 192 B / 2 | 84.386 | 192 B, 2 allocs |
| All selected | 4,555 / 4,555 | 104.333 (104.04–104.72) | 192 B / 2 | 96.900 | 192 B, 2 allocs |

Selection adds 0 B/op and 0 allocs/op relative to unselected rendering. Workers=1
single-threaded timings here are slower than the multi-worker table in section 3
by design (scheduler isolation).

### 9.2 Cancellation (`BenchmarkRenderCancel`, multi-worker auto)

`cancel-return` is the delay from canceling an in-flight render context until
`Render` returns `context.Canceled` (mean per iteration within each sample;
median and min–max across the 5 samples below).

| Case | Total elapsed median | cancel-return median (min–max) | cancel trigger delay median | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|
| In-flight 1920×1080 scale 0.5 | 3.843 ms | 25.6 (18.6–26.6) µs | 3.53 ms | 1,544 B | 20 |
| In-flight 3840×2160 scale 0.35 | 7.489 ms | 26.0 (22.8–30.8) µs | 7.11 ms | 1,544 B | 20 |
| In-flight 3840×2160 scale 1 | 34.259 ms | 47.5 (41.4–164.1) µs | 33.31 ms | 1,544 B | 20 |
| Pre-canceled 1920×1080 scale 0.5 | 21.23 ns/op | n/a (not started) | n/a | 0 B | 0 |
| Pre-canceled 3840×2160 scale 0.35 | 21.05 ns/op | n/a (not started) | n/a | 0 B | 0 |

In-flight cancellation responds in ~26 µs median (up to ~164 µs worst sample)
once the context is canceled.

### 9.3 Stage breakdown (`BenchmarkRenderStages`)

| Stage case | Physical / Internal MP | Median (ms) | Range (ms) | Allocations |
|---|---|---:|---:|---|
| 1920×1080 scale 1 / bands | 2.074 / 2.074 MP | 18.389 | 18.23–19.75 | 1,312–1,315 B / 16 |
| 1920×1080 scale 1 / resolve | 2.074 / 2.074 MP | 0.532 | 0.51–0.63 | 640 B / 16 |
| 1920×1080 scale 1 / dst_copy | 2.074 / 2.074 MP | 0.196 | 0.19–0.20 | 640 B / 16 |
| 1920×1080 scale 0.5 / bands | 2.074 / 0.5184 MP | 5.582 | 5.51–6.47 | 1,312 B / 16 |
| 1920×1080 scale 0.5 / resolve | 2.074 / 0.5184 MP | 0.668 | 0.57–0.69 | 640–646 B / 16 |
| 1920×1080 scale 0.5 / dst_copy | 2.074 / 0.5184 MP | 0.242 | 0.23–0.29 | 640 B / 16 |
| 1920×1080 scale 0.35 / bands | 2.074 / 0.254 MP | 3.447 | 3.34–3.47 | 1,312 B / 16 |
| 1920×1080 scale 0.35 / resolve | 2.074 / 0.254 MP | 0.603 | 0.59–0.70 | 640 B / 16 |
| 1920×1080 scale 0.35 / dst_copy | 2.074 / 0.254 MP | 0.226 | 0.21–0.23 | 640 B / 16 |
| 3840×2160 scale 1 / bands | 8.294 / 8.294 MP | 64.539 | 63.63–66.93 | 1,312 B / 16 |
| 3840×2160 scale 1 / resolve | 8.294 / 8.294 MP | 2.188 | 2.18–2.33 | 640 B / 16 |
| 3840×2160 scale 1 / dst_copy | 8.294 / 8.294 MP | 1.808 | 1.81–1.85 | 640 B / 16 |
| 3840×2160 scale 0.5 / bands | 8.294 / 2.074 MP | 17.082 | 15.70–17.76 | 1,312–1,314 B / 16 |
| 3840×2160 scale 0.5 / resolve | 8.294 / 2.074 MP | 1.964 | 1.86–2.19 | 640 B / 16 |
| 3840×2160 scale 0.5 / dst_copy | 8.294 / 2.074 MP | 1.893 | 1.87–1.92 | 640 B / 16 |
| 3840×2160 scale 0.35 / bands | 8.294 / 1.016 MP | 9.378 | 9.26–9.71 | 1,312 B / 16 |
| 3840×2160 scale 0.35 / resolve | 8.294 / 1.016 MP | 2.116 | 2.06–2.18 | 640 B / 16 |
| 3840×2160 scale 0.35 / dst_copy | 8.294 / 1.016 MP | 1.870 | 1.85–1.88 | 640–645 B / 16 |

### 9.4 Picking and bond inference

- `BenchmarkPick` (4,555-primitive scene, 1280×720 viewport, 4,096 precomputed
  query points, `Scale=1`): median **0.135 ms/op** (0.13–0.14 ms), **0 B / 0**.
- `BenchmarkInferBonds2000` (2,000 atoms, 6,000 inferred bonds per call):
  median **12.428 ms/op** (12.36–12.59 ms), **1,473,994–1,474,001 B / 74** (~1.47 MB and
  74 allocations per inferred bond set).

## 10. End-to-end release binary CLI timings (headless PNG export)

These timings measure **whole-process wall time** of the release binary built
with `CGO_ENABLED=0 go build -tags=mygo_nowebview -trimpath -ldflags="-s -w"`:
process startup, CIF read and symmetry expansion, `InferBonds`, scene compile,
full render, and PNG encode + file write. Seven runs per case; the first two are
discarded as warm-ups and 5 timed samples are reported. Times were measured on
this host with PNG output written to WSL2 `/tmp`.

Input files: a synthetic diamond Si CIF (8 base Si atoms, 16 inferred bonds;
exact file content in section 11.2) and `testdata/corpus/p21c-explicit-ops.cif`
(4 base C atoms, 0 inferred bonds). Note that CLI `-summary` prints **base-cell**
`atoms`/`bonds`, while the supercell columns below are expanded counts.

| CLI case | Input | Rep | Supercell | Expanded atoms / rendered bond cyl. | Physical pixels | Scale (internal px) | Median process wall (range) ms |
|---|---|---|---:|---|---:|---|---|
| Si CPK 4×4×4 | Si CIF | cpk | 4×4×4 | 512 spheres / 0 | 1920×1080 | 1 (1920×1080) | 83.65 (82.19–86.77) |
| Si CPK 4×4×4 | Si CIF | cpk | 4×4×4 | 512 spheres / 0 | 3840×2160 | 1 (3840×2160) | 298.28 (296.92–307.39) |
| Si CPK 4×4×4 | Si CIF | cpk | 4×4×4 | 512 spheres / 0 | 3840×2160 | 0.5 (1920×1080) | 167.75 (165.91–170.24) |
| Si ball-and-stick 10×10×10 | Si CIF | ball-and-stick | 10×10×10 | 8,000 atoms / 14,830 cyl. | 1920×1080 | 1 (1920×1080) | 102.73 (102.37–103.91) |
| Si ball-and-stick 10×10×10 | Si CIF | ball-and-stick | 10×10×10 | 8,000 atoms / 14,830 cyl. | 1920×1080 | 0.5 (960×540) | 62.73 (61.41–64.29) |
| Si ball-and-stick 10×10×10 | Si CIF | ball-and-stick | 10×10×10 | 8,000 atoms / 14,830 cyl. | 3840×2160 | 0.35 (1344×756) | 158.72 (155.06–160.70) |

Rendered bond cylinder count comes from section 8.1's `scene.Compile` counts for
the same geometry (boundary policy omits out-of-supercell dangling bonds).

On the small 4-atom P21/c corpus CIF at `cells=8` (32 C atoms, 0 bonds):
CPK 1080p scale 1 took 57.01 ms (55.86–60.68) and 4K scale 1 took 188.51 ms
(183.93–191.50) end-to-end (dominated by 4K PNG compression and file write).

Native window check on this host (WSLg display present, `libgtk-4.so.1` **not**
installed): launching `-window -input testdata/corpus/water.xyz` under both
default environment and `MYGO_GPU=0` exited with code **1** and a clear,
actionable message rather than crashing:

```text
gomolview: run native viewer: cannot load libgtk-4.so.1: libgtk-4.so.1: cannot open shared object file: No such file or directory (install GTK 4.14 or later: libgtk-4-1 on Debian/Ubuntu, gtk4 on Fedora and Arch)
```

Both `MYGO_GPU` settings still reach the GTK load step because MyGo initializes
GTK before selecting the GPU/non-GPU presentation path. Actual rendering inside a
live GTK 4.14+ window with default and `MYGO_GPU=0` settings remains unverified on
this machine (see section 12).

## 11. Reproducing the baseline

### 11.1 Committed Go benchmarks (exact command used for fresh runs)

Run from repository root with the locked toolchain, without `-race`, ideally on
an otherwise idle machine:

```sh
CGO_ENABLED=0 go test -run '^$' -benchmem -benchtime=500ms -count=5 \
  -bench '^(BenchmarkRender|BenchmarkInteractivePixelBudget|BenchmarkRenderSelection|BenchmarkRenderStages|BenchmarkRenderCancel|BenchmarkPick)$' \
  ./internal/raster
CGO_ENABLED=0 go test -run '^$' -benchmem -benchtime=500ms -count=5 \
  -bench '^BenchmarkInferBonds2000$' ./chem
```

Record `uname -a`, `go version`, `lscpu`, `/proc/loadavg`, physical dimensions,
atom/bond/instance counts, and allocations alongside output when publishing new
numbers. Use `benchstat` (or medians + min–max ranges across ≥5 counts) to compare
changes rather than single runs.

### 11.2 Self-contained CLI end-to-end commands (no test code needed)

```sh
CGO_ENABLED=0 go build -tags=mygo_nowebview -trimpath -ldflags="-s -w" \
  -o /tmp/gomolview ./cmd/gomolview

# Synthetic diamond Si CIF (8 atoms/cell, 16 inferred bonds)
cat > /tmp/si-diamond.cif <<'EOF'
data_si_diamond_synthetic
_cell_length_a 5.43
_cell_length_b 5.43
_cell_length_c 5.43
_cell_angle_alpha 90.0
_cell_angle_beta 90.0
_cell_angle_gamma 90.0
_space_group_name_H-M_alt 'P 1'
loop_
_space_group_symop_id
_space_group_symop_operation_xyz
1 'x,y,z'
loop_
_atom_site_label
_atom_site_type_symbol
_atom_site_fract_x
_atom_site_fract_y
_atom_site_fract_z
Si1 Si 0.0 0.0 0.0
Si2 Si 0.0 0.5 0.5
Si3 Si 0.5 0.0 0.5
Si4 Si 0.5 0.5 0.0
Si5 Si 0.25 0.25 0.25
Si6 Si 0.25 0.75 0.75
Si7 Si 0.75 0.25 0.75
Si8 Si 0.75 0.75 0.25
EOF

/tmp/gomolview -headless -input /tmp/si-diamond.cif -representation cpk \
  -cells 4 -width 3840 -height 2160 -scale 1 -out /tmp/cpk-4k.png
/tmp/gomolview -headless -input /tmp/si-diamond.cif -representation ball-and-stick \
  -cells 10 -width 1920 -height 1080 -scale 1 -out /tmp/bs-10x-1080p.png
```

### 11.3 Supplementary micro-benchmark scenarios (not yet committed as Go tests)

Sections 5–8 and 8.2 use scenarios not currently defined in committed `*_test.go`
files because this task was restricted from changing Go source files. They were
run through Go's read-only `-overlay` mechanism (a temporary test file outside
the repository mapped to a virtual `internal/raster/release_baseline_overlay_test.go`
path; no Go file was created or modified in the worktree). Their exact scene and
camera definitions are in section 2 so they can be promoted into a committed
benchmark test in a follow-up. CI runs the committed benchmarks (11.1), and the
CLI commands above (11.2) provide CPK and supercell end-to-end reproduction
without extra test files.

### 11.4 CI benchmark policy

`.github/workflows/ci.yml` defines a `benchmark` job on `ubuntu-latest`:

- Runs with `CGO_ENABLED=0`, no `-race`, fixed `-benchtime=200ms -count=5`, saving
  `environment.txt` (uname, go version, lscpu, initial/final loadavg),
  `raster.txt`, and `chem.txt`.
- Uploads all raw outputs as the `benchmark-results` artifact (14-day retention)
  and writes a summary to the GitHub Actions step summary.
- **Pass/fail rule:** the job fails only if checkout, setup, or `go test` itself
  fails (for example a benchmark panic, invalid output, or cancellation
  assertion failure). It **never** fails based on `ns/op` against a wall-clock
  threshold, because shared GitHub-hosted runners have variable CPU, cache, and
  neighbor contention. Cross-run comparisons for performance work should use
  dedicated hardware and `benchstat` on fixed counts.

## 12. Unmeasured / not-yet-verified items

- Native window end-to-end interaction P95 on a reference machine (opening,
  rendering, selecting, exporting, quitting) on Windows, macOS, or a Linux host
  with GTK 4.14+ installed — pending. The plan's Gate 2B target (basic
  ball-and-stick 1080p end-to-end P95 ≤ 33 ms on a reference machine) is **not
  certified by these numbers**: our 19.208 ms figure is raster-only `Render` on
  the 4,555-primitive scene, excluding window/compositor latency and the
  input-to-present pipeline.
- High-coverage CPK on a larger chemically realistic molecular/crystal dataset
  (our CPK micro-benchmark uses a synthetic C/N/O vdW sphere packing and its
  3×3×3 supercell, 55.9–59.3% measured screen coverage).
- Retina measurements on actual macOS hardware backing scale factors and Metal
  presentation; numbers above measure the pure Go rasterizer pixel buffer only.
- Native window timing for `MYGO_GPU` default vs `0` on Linux GTK 4.14+ hardware
  — pending GTK 4.14+ installation and a desktop session.
