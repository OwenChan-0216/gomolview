GoMolView for Linux (native window archive)
===========================================

This archive contains a pure Go native UI build of GoMolView:

- Built with CGO_ENABLED=0 and -tags=mygo_nowebview.
- No WebView widget and no WebKitGTK dependency; windows use MyGo native UI only
  (the same compile-time configuration as MyGo's linux.webview: false, though
  these archives do not include Debian/RPM dependency metadata).
- No bundled third-party native shared libraries.

System requirements for the native window
-----------------------------------------

- A glibc-based Linux distribution (for example Ubuntu 24.04+, Debian 13+,
  Fedora 40+). musl-based distributions such as default Alpine Linux are not
  supported for the native window because purego dynamically links glibc
  sonames (libc.so.6, libdl.so.2) directly.
- GTK 4.14.0 or later (libgtk-4.so.1). MyGo refuses to start with GTK older than
  4.14.
  Debian/Ubuntu package: libgtk-4-1 (>= 4.14)
  Fedora package:       gtk4 (>= 4.14)
  Arch Linux package:   gtk4 (>= 4.14)
- Standard GTK4 stack libraries loaded from the host system via purego dlopen:
  libglib-2.0.so.0, libgobject-2.0.so.0, libgio-2.0.so.0, libcairo.so.2,
  libgdk_pixbuf-2.0.so.0, and Pango (libpango-1.0.so.0, libpangocairo-1.0.so.0).
  Normal distribution GTK4 packages pull these in as dependencies.
- WebKitGTK is NOT required or loaded.
- GPU libraries (libvulkan.so.1 or libepoxy.so.0 / libEGL.so.1) depend on the
  graphics backend chosen by MyGo on the host session.

Graphics environment modes
--------------------------

- Default (unset MYGO_GPU): MyGo uses its normal GPU presentation policy.
- MYGO_GPU=0: disables MyGo's GPU presentation path (useful on headless/VM or
  driver-troubled systems, or to test non-GPU rendering).

Running
-------

  chmod +x gomolview-linux-*
  ./gomolview-linux-<arch> -window -input /path/to/structure.cif

Headless summary / PNG export do not open a native window:

  ./gomolview-linux-<arch> -headless -input /path/to/structure.cif -summary
  ./gomolview-linux-<arch> -input /path/to/structure.cif -out out.png

See THIRD_PARTY_NOTICES for bundled Go license texts and native library
attribution details.
