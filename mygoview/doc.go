// Package mygoview adapts viewer sessions to MyGo native UI elements. The
// bitmap-backed Component is a minimal embeddable chemical viewport with orbit,
// pan, wheel and animated button/shortcut zoom, atom picking, a measurement
// overlay, a keyboard atom-roaming cursor and HUD, and in-viewport icon controls
// for Reset view, Fit Camera, Clear Selection, Enter/Exit fullscreen, and Zoom
// in/out. Viewport shortcuts cover F5 (Reset), Ctrl+F (Fit), Ctrl+plus/minus
// (animated zoom), F11 (fullscreen request), arrows and WASD (pan), IJKL (orbit),
// Tab/Shift+Tab and Enter (atom roam and multi-select toggle), and Esc (clear
// selection and exit roaming). FullScreen, SetFullScreen, and ToggleFullScreen
// maintain only the shared fullscreen request signal; the host shell applies
// system fullscreen and panel visibility. Optional Controls provide
// representation, supercell, and summary settings without duplicating the
// viewport camera/selection buttons; optional TimelineControls mount outside
// the viewport in the side panel for trajectory navigation, playback, and
// vibration previews.
package mygoview
