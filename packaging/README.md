# Packaging and Release Hardening

## Release build contract

Release archives are produced by `.github/workflows/release.yml` with the
pinned Go toolchain (`go.mod` version) and:

```sh
CGO_ENABLED=0 go build -tags=mygo_nowebview -trimpath -ldflags="-s -w" \
  -o <stage>/gomolview-<goos>-<goarch>[.exe] ./cmd/gomolview
```

Target matrix (six `go build` cross-compilations on `ubuntu-latest`):

| GOOS | GOARCH | Archive format | Contents |
|---|---|---|---|
| `linux` | `amd64`, `arm64` | `.tar.gz` | executable, `THIRD_PARTY_NOTICES`, `README.linux.txt` |
| `darwin` | `amd64`, `arm64` | `.tar.gz` | executable, `THIRD_PARTY_NOTICES` |
| `windows` | `amd64`, `arm64` | `.zip` | executable, `THIRD_PARTY_NOTICES` |

Every archive is flat (no parent directory), contains no native shared
libraries, and has SHA-256 checksums recorded in `SHA256SUMS` on tagged releases.

## Binary and archive audit

`packaging/audit_binary.py` (Python standard library only) checks every
cross-compiled binary on the Linux release runner:

1. `go version -m`: `CGO_ENABLED=0`, matching `GOOS`/`GOARCH`, and `-tags`
   containing `mygo_nowebview`. Output is saved as a build-info log and
   uploaded as a workflow artifact.
2. Static native import tables parsed directly from headers:
   - Linux ELF: `DT_NEEDED` must be a subset of `{libc.so.6, libdl.so.2,
     libpthread.so.0}` and `PT_INTERP` (when present) must be the host glibc
     loader (`ld-linux-x86-64.so.2` or `ld-linux-aarch64.so.1`).
   - macOS Mach-O (64-bit thin slice, not a universal binary): `LC_LOAD_DYLIB`
     must be a subset of `{/usr/lib/libSystem.B.dylib, /usr/lib/libresolv.9.dylib}`
     (`libresolv` comes from Go's internal `net` resolver linkage).
   - Windows PE32+: import directory DLLs must be a subset of `{kernel32.dll}`.
3. Archive member lists: exact expected file set, no absolute or `..` paths,
   and no `.so`, `.so.*`, `.dylib`, or `.dll` members.

### Why `CGO_ENABLED=0` still has `libdl`/`libc` (Linux) or `libSystem` (macOS) imports

With `CGO_ENABLED=0`, purego's `dlfcn_nocgo_linux.go` and `internal/fakecgo`
use `//go:cgo_import_dynamic` to bind `dlopen`/`dlsym` and libc/pthread entry
points to `libdl.so.2` and `libc.so.6` (plus `libpthread.so.0`, a compatibility
stub on glibc 2.34+). Consequently Linux executables are **not** freestanding
static binaries; they dynamically link only host glibc components. This also
means musl-based distributions (default Alpine) are unsupported for the native
window.

On macOS the Mach-O binary statically links only `/usr/lib/libSystem.B.dylib`.
On Windows the PE binary imports only Windows system DLLs, and MyGo resolves
additional Win32 DLLs through `System32` absolute paths rather than the
executable directory.

### purego dlopen boundary vs. static imports

Static import checks do **not** capture libraries opened later via
`purego.Dlopen`. On Linux, native window startup additionally requires
`libgtk-4.so.1` and the host GTK/GLib/Cairo/Pango stack loaded via `dlopen` at
runtime. None of those are bundled or redistributed in GoMolView archives. See
`THIRD_PARTY_NOTICES` Part III for the full boundary list.

## Linux GTK 4.14+ and `webview: false`

- `mygo_nowebview` is the compile-time switch: in MyGo v1.0.0-beta.15 it
  compiles `webkit_off.go` on Linux, `webkit_off.go` on Darwin, and
  `webview2_env_off.go` on Windows. `webViewBuilt` is `false` and WebKitGTK
  (`libwebkitgtk-6.0.so.4`), JavaScriptCoreGTK, and libsoup are never loaded.
  All GoMolView windows use `mygo.WindowOptions.Content` (native UI) rather than
  a web page.
- MyGo's `linux.webview: false` configuration setting in `mygo.config.ts`
  (`defineConfig`) is a `mygo build` packaging switch: it makes Debian/RPM/PKGBUILD
  metadata and `install.sh` depend on GTK alone and omit WebKitGTK checks.
  GoMolView's release workflow uses plain `go build -tags=mygo_nowebview` plus
  `tar`/`zip`, not `mygo build`, so the binary behavior matches `webview: false`,
  but the `.tar.gz` archive itself carries **no** package-manager dependency
  declarations or `.desktop` file. Users must install GTK 4.14+ themselves
  (see `packaging/linux/README.txt`, included inside each Linux archive).
- MyGo enforces GTK at runtime (`internal/linux/ffi.go` `checkGTKVersion`):
  `libgtk-4.so.1` must be present and `major == 4 && minor >= 14`; otherwise
  startup fails with an explicit error naming GTK 4.14 and distro packages.
- `MYGO_GPU=0` disables MyGo's GPU presentation path (native non-GPU path).
  Default (unset `MYGO_GPU`) keeps MyGo's normal GPU selection policy.

## Release workflow rehearsal (`workflow_dispatch`)

`release.yml` runs on tag pushes matching `v*` and supports manual
`workflow_dispatch` runs. On manual branch runs, CI verification, six-target
builds, audits, and artifact uploads run normally, while the `Publish GitHub
release` job is skipped (`if: startsWith(github.ref, 'refs/tags/v')`), so a
rehearsal never creates a release from a branch name.

## Status: done vs. TODO

Done in repository and verified on Linux host (see delivery report for commit
hash and exact commands):

- `CGO_ENABLED=0` + `mygo_nowebview` six-target cross-build in CI and locally.
- Static header/build-info/archive audit script exercised against all six
  cross-built binaries and their archives on Linux.
- `THIRD_PARTY_NOTICES` generated and verified with `go-licenses` v2.0.1 and
  manual review of non-Go/assembly and data provenance; bundled into archives.
- Headless release binary behavior (`-summary`, PNG render) and native window
  failure reporting can be exercised on the build host.

TODO / **not done** (no credentials, platform tools, or hardware here; these are
explicitly **not** claimed as complete):

- **macOS code signing and notarization**: current macOS `.tar.gz` archives
  contain a bare unsigned/ad-hoc-linked Mach-O executable, not a `.app` bundle
  or `.dmg`. Developer ID Application signing, Hardened Runtime entitlements,
  `xcrun notarytool` submission, and stapling have **not** been run or tested.
  Gatekeeper will block these executables on other Macs. Requires Apple
  Developer Program credentials and a macOS runner (or configured `codesign`/
  `notarytool` workflow steps).
- **Windows installer and code signing**: current Windows artifacts are
  unsigned `.zip` archives, not an NSIS/MSI installer. Authenticode signing
  (certificate/`MYGO_WINDOWS_CERTIFICATE_PASSWORD` or `signCommand`) and
  SmartScreen clearance have **not** been set up or tested. MyGo's NSIS
  installer path (`mygo build`) is not wired into the release workflow.
- **Linux native packages (`.deb`/`.rpm`)**: not built. Only `.tar.gz` archives
  are produced, without Debian `Depends: libgtk-4-1 (>= 4.14)` metadata. If
  native packages are added later, set MyGo `linux.webview: false` (or write
  equivalent `Depends` metadata manually) and verify `dpkg -I`/`rpm -qpR` shows
  GTK 4.14+ and no WebKitGTK dependency.
- **Real native window smoke tests on target OSes**: opening, rendering,
  selecting, PNG export, and quitting on physical/real displays for all three
  OSes (both default and `MYGO_GPU=0` on Linux, on GTK 4.14+ hardware) remain
  pending. Local cross-builds on Linux do not prove macOS/Windows runtime
  behavior or arm64 hardware execution.
- **Project root `LICENSE`**: absent at repository root. `go-licenses check`
  reports `no license found` for GoMolView's own packages. The copyright
  holder must add a project license before public distribution.
- **Re-audit after symmetry-data changes**: `task/chem-hardening` may introduce
  standard space-group operation tables or external space-group data into
  `chem`. Re-check `THIRD_PARTY_NOTICES` Part II after merging that branch and
  before tagging a release.
