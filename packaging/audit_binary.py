#!/usr/bin/env python3
"""Audit a release binary's Go build settings and static native library imports.

Uses only the Python standard library so cross-compiled ELF, Mach-O, and PE
artifacts can all be audited on a Linux runner. Note that purego also dlopens
system GUI/GPU libraries at runtime; static import checks alone do not prove
runtime dependency closure.
"""

import argparse
import re
import shutil
import struct
import subprocess
import sys
import tarfile
import zipfile

ALLOWED_LINUX_SONAMES = {"libc.so.6", "libdl.so.2", "libpthread.so.0"}
ALLOWED_LINUX_INTERP = {
    "/lib64/ld-linux-x86-64.so.2",
    "/lib/ld-linux-aarch64.so.1",
}
ALLOWED_MACOS_DYLIBS = {"/usr/lib/libSystem.B.dylib", "/usr/lib/libresolv.9.dylib"}
ALLOWED_WINDOWS_DLLS = {"kernel32.dll"}
BANNED_MEMBER_RE = re.compile(r"\.(so(\.|$)|dylib$|dll$)")


def read_cstr(data, offset):
    end = data.index(b"\x00", offset)
    return data[offset:end].decode("utf-8")


def audit_build_info(go_bin, binary, goos, goarch):
    resolved_go = shutil.which(go_bin) or go_bin
    out = subprocess.run(
        [resolved_go, "version", "-m", binary],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    settings = {}
    for line in out.splitlines():
        parts = line.strip().split(None, 1)
        if len(parts) == 2 and parts[0] == "build" and "=" in parts[1]:
            key, value = parts[1].split("=", 1)
            settings[key] = value
    errors = []
    if settings.get("CGO_ENABLED") != "0":
        errors.append(f"CGO_ENABLED={settings.get('CGO_ENABLED')!r}, want '0'")
    if settings.get("GOOS") != goos:
        errors.append(f"GOOS={settings.get('GOOS')!r}, want {goos!r}")
    if settings.get("GOARCH") != goarch:
        errors.append(f"GOARCH={settings.get('GOARCH')!r}, want {goarch!r}")
    tags = [t for t in settings.get("-tags", "").split(",") if t]
    if "mygo_nowebview" not in tags:
        errors.append(f"-tags={tags!r} does not contain 'mygo_nowebview'")
    print("Go build settings:", {k: settings.get(k) for k in ("CGO_ENABLED", "GOOS", "GOARCH", "-tags")})
    return out, errors


def audit_elf(data, goarch):
    if data[:4] != b"\x7fELF" or data[4] != 2 or data[5] != 1:
        return ["not a 64-bit little-endian ELF binary"]
    hdr = struct.unpack_from("<16sHHIQQQIHHHHHH", data, 0)
    machine, phoff, phentsize, phnum = hdr[2], hdr[5], hdr[9], hdr[10]
    want_machine = {"amd64": 62, "arm64": 183}[goarch]
    errors = []
    if machine != want_machine:
        errors.append(f"ELF e_machine={machine}, want {want_machine}")
    loads = []
    interp = None
    dyn_off = dyn_size = 0
    for i in range(phnum):
        p_type, _flags, p_offset, p_vaddr, _paddr, p_filesz, _memsz, _align = struct.unpack_from(
            "<IIQQQQQQ", data, phoff + i * phentsize
        )
        if p_type == 1:
            loads.append((p_vaddr, p_offset, p_filesz))
        elif p_type == 3:
            interp = data[p_offset : p_offset + p_filesz].rstrip(b"\x00").decode()
        elif p_type == 2:
            dyn_off, dyn_size = p_offset, p_filesz

    def vaddr_to_offset(addr):
        for vaddr, offset, filesz in loads:
            if vaddr <= addr < vaddr + filesz:
                return offset + (addr - vaddr)
        raise ValueError(f"dynamic virtual address {addr:#x} outside PT_LOAD segments")

    needed_offsets = []
    strtab = strsz = 0
    for pos in range(dyn_off, dyn_off + dyn_size, 16):
        tag, val = struct.unpack_from("<qQ", data, pos)
        if tag == 0:
            break
        if tag == 1:
            needed_offsets.append(val)
        elif tag == 5:
            strtab = val
        elif tag == 10:
            strsz = val
    strtab_off = vaddr_to_offset(strtab) if strtab else 0
    needed = [read_cstr(data, strtab_off + off) for off in needed_offsets] if strtab_off else []
    bad_needed = sorted(set(needed) - ALLOWED_LINUX_SONAMES)
    if bad_needed:
        errors.append(f"unexpected DT_NEEDED entries: {bad_needed} (full list: {needed})")
    if interp and interp not in ALLOWED_LINUX_INTERP:
        errors.append(f"unexpected PT_INTERP: {interp}")
    print(f"ELF audit: PT_INTERP={interp!r}, DT_NEEDED={needed}")
    return errors


def audit_macho(data, goarch):
    if len(data) < 32 or data[:4] != b"\xcf\xfa\xed\xfe":
        return ["not a 64-bit little-endian Mach-O binary (universal/fat binaries are not produced)"]
    magic, cputype, _sub, _filetype, ncmds, _sizeofcmds, _flags = struct.unpack_from("<IiiIIII", data, 0)
    want_cputype = {"amd64": 0x01000007, "arm64": 0x0100000C}[goarch]
    errors = []
    if cputype != want_cputype:
        errors.append(f"Mach-O cputype={cputype:#x}, want {want_cputype:#x}")
    dylib_cmds = {0xC, 0x80000018, 0x8000001F, 0x80000023}
    dylibs = []
    has_sig = False
    off = 32
    for _ in range(ncmds):
        cmd, cmdsize = struct.unpack_from("<II", data, off)
        if cmdsize < 8:
            errors.append(f"invalid Mach-O load command size {cmdsize}")
            break
        if cmd in dylib_cmds:
            name_off = struct.unpack_from("<I", data, off + 8)[0]
            dylibs.append(read_cstr(data, off + name_off))
        elif cmd == 0x1D:
            has_sig = True
        off += cmdsize
    bad_dylibs = sorted(
        d for d in dylibs
        if d not in ALLOWED_MACOS_DYLIBS or not (d.startswith("/usr/lib/") or d.startswith("/System/Library/"))
    )
    if bad_dylibs:
        errors.append(f"unexpected LC_LOAD_DYLIB entries: {bad_dylibs} (full list: {dylibs})")
    print(f"Mach-O audit: LC_LOAD_DYLIB={dylibs}, LC_CODE_SIGNATURE present={has_sig} (Go ad-hoc or unsigned, not Developer ID)")
    return errors


def audit_pe(data, goarch):
    if data[:2] != b"MZ":
        return ["not a PE binary (missing MZ header)"]
    pe_off = struct.unpack_from("<I", data, 0x3C)[0]
    if data[pe_off : pe_off + 4] != b"PE\x00\x00":
        return ["missing PE signature"]
    machine, nsec, _ts, _symptr, _nsym, opt_size, _chars = struct.unpack_from("<HHIIIHH", data, pe_off + 4)
    want_machine = {"amd64": 0x8664, "arm64": 0xAA64}[goarch]
    errors = []
    if machine != want_machine:
        errors.append(f"PE machine={machine:#x}, want {want_machine:#x}")
    opt_off = pe_off + 24
    magic = struct.unpack_from("<H", data, opt_off)[0]
    if magic != 0x20B:
        return [f"expected PE32+ optional header (0x20b), got {magic:#x}"]
    imp_rva, _imp_size = struct.unpack_from("<II", data, opt_off + 112 + 8)
    sec_off = opt_off + opt_size
    sections = []
    for i in range(nsec):
        _name, vsize, vaddr, rawsize, rawptr = struct.unpack_from("<8sIIIIIIHHI", data, sec_off + i * 40)[:5]
        sections.append((vaddr, max(vsize, rawsize), rawptr))

    def rva_to_offset(rva):
        for vaddr, span, rawptr in sections:
            if vaddr <= rva < vaddr + span:
                return rawptr + (rva - vaddr)
        raise ValueError(f"RVA {rva:#x} outside PE sections")

    dlls = []
    if imp_rva:
        pos = rva_to_offset(imp_rva)
        while True:
            oft, _tds, _fc, name_rva, first_thunk = struct.unpack_from("<IIIII", data, pos)
            if oft == 0 and name_rva == 0 and first_thunk == 0:
                break
            dlls.append(read_cstr(data, rva_to_offset(name_rva)).lower())
            pos += 20
    bad_dlls = sorted(set(dlls) - ALLOWED_WINDOWS_DLLS)
    if bad_dlls:
        errors.append(f"unexpected PE import DLLs: {bad_dlls} (full list: {dlls})")
    print(f"PE audit: imported DLLs={dlls}")
    return errors


def audit_archive(archive, goos, executable):
    names = []
    if archive.endswith(".zip"):
        with zipfile.ZipFile(archive) as zf:
            names = zf.namelist()
    elif archive.endswith(".tar.gz"):
        with tarfile.open(archive, "r:gz") as tf:
            names = tf.getnames()
    else:
        return [f"unsupported archive extension: {archive}"]
    clean = [n[2:] if n.startswith("./") else n for n in names if n not in (".", "./")]
    expected = {executable, "THIRD_PARTY_NOTICES"}
    if goos == "linux":
        expected.add("README.linux.txt")
    errors = []
    if set(clean) != expected or len(clean) != len(expected):
        errors.append(f"archive members {sorted(clean)} != expected {sorted(expected)}")
    for n in clean:
        if n.startswith("/") or ".." in n.split("/"):
            errors.append(f"unsafe archive member path: {n}")
        if BANNED_MEMBER_RE.search(n):
            errors.append(f"bundled dynamic library found in archive: {n}")
    print(f"Archive audit: members={sorted(clean)}")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True)
    parser.add_argument("--goos", required=True, choices=["linux", "darwin", "windows"])
    parser.add_argument("--goarch", required=True, choices=["amd64", "arm64"])
    parser.add_argument("--go", default="go")
    parser.add_argument("--buildinfo-out")
    parser.add_argument("--archive")
    parser.add_argument("--executable", help="expected executable name inside archive (defaults to binary basename)")
    args = parser.parse_args()

    with open(args.binary, "rb") as f:
        data = f.read()
    buildinfo, errors = audit_build_info(args.go, args.binary, args.goos, args.goarch)
    if args.buildinfo_out:
        with open(args.buildinfo_out, "w", encoding="utf-8") as f:
            f.write(buildinfo)
    if args.goos == "linux":
        errors.extend(audit_elf(data, args.goarch))
    elif args.goos == "darwin":
        errors.extend(audit_macho(data, args.goarch))
    else:
        errors.extend(audit_pe(data, args.goarch))
    if args.archive:
        executable = args.executable or args.binary.rsplit("/", 1)[-1]
        errors.extend(audit_archive(args.archive, args.goos, executable))

    if errors:
        for err in errors:
            print(f"ERROR: {err}", file=sys.stderr)
        return 1
    print("Release binary/artifact audit PASSED")
    return 0


if __name__ == "__main__":
    sys.exit(main())
