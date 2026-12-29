// Package mygoview adapts viewer sessions to MyGo native UI elements. The
// bitmap-backed Component is a minimal embeddable chemical viewport with orbit,
// pan, wheel and animated button/shortcut zoom, atom picking, a measurement
// overlay, a keyboard atom-roaming 3D cyan cursor and HUD, and in-viewport icon
// controls for Reset view, Fit Camera, Clear Selection, Enter/Exit fullscreen,
// and Zoom in/out. Viewport shortcuts cover F5 (Reset), Ctrl+F (Fit),
// Ctrl+plus/minus (animated zoom), F11 (fullscreen request), animated arrows and
// WASD (pan), animated IJKL (orbit), Tab/Shift+Tab and Enter (atom roam cursor
// and multi-select toggle that keeps the cursor), and Esc (clear selection and
// session roam cursor, and exit roaming). FullScreen, SetFullScreen, and
// ToggleFullScreen maintain only the shared fullscreen request signal; the host shell applies
// system fullscreen and panel visibility. Optional Controls provide
// representation, supercell, and summary settings without duplicating the
// viewport camera/selection buttons; optional TimelineControls mount outside
// the viewport in the side panel for trajectory navigation, playback, and
// vibration previews.
package mygoview
