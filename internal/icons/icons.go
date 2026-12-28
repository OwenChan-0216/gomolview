// Package icons provides the embedded monochrome Lucide icons used by the UI.
package icons

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed svg
var svgFS embed.FS

// AudioLines is the Lucide audio-lines icon.
var AudioLines *ui.SVG = ui.MustParseSVG(embeddedSVG("audio-lines.svg"))

// ChevronLeft is the Lucide chevron-left icon.
var ChevronLeft *ui.SVG = ui.MustParseSVG(embeddedSVG("chevron-left.svg"))

// ChevronRight is the Lucide chevron-right icon.
var ChevronRight *ui.SVG = ui.MustParseSVG(embeddedSVG("chevron-right.svg"))

// Eraser is the Lucide eraser icon.
var Eraser *ui.SVG = ui.MustParseSVG(embeddedSVG("eraser.svg"))

// Maximize is the Lucide maximize icon.
var Maximize *ui.SVG = ui.MustParseSVG(embeddedSVG("maximize.svg"))

// Minimize is the Lucide minimize icon.
var Minimize *ui.SVG = ui.MustParseSVG(embeddedSVG("minimize.svg"))

// Minus is the Lucide minus icon.
var Minus *ui.SVG = ui.MustParseSVG(embeddedSVG("minus.svg"))

// Pause is the Lucide pause icon.
var Pause *ui.SVG = ui.MustParseSVG(embeddedSVG("pause.svg"))

// Play is the Lucide play icon.
var Play *ui.SVG = ui.MustParseSVG(embeddedSVG("play.svg"))

// Plus is the Lucide plus icon.
var Plus *ui.SVG = ui.MustParseSVG(embeddedSVG("plus.svg"))

// RotateCcw is the Lucide rotate-ccw icon.
var RotateCcw *ui.SVG = ui.MustParseSVG(embeddedSVG("rotate-ccw.svg"))

// Focus is the Lucide focus icon.
var Focus *ui.SVG = ui.MustParseSVG(embeddedSVG("focus.svg"))

// Square is the Lucide square icon.
var Square *ui.SVG = ui.MustParseSVG(embeddedSVG("square.svg"))

// ZoomIn is the Lucide zoom-in icon.
var ZoomIn *ui.SVG = ui.MustParseSVG(embeddedSVG("zoom-in.svg"))

// ZoomOut is the Lucide zoom-out icon.
var ZoomOut *ui.SVG = ui.MustParseSVG(embeddedSVG("zoom-out.svg"))

// registry maps SVG file names under svg/ to their parsed icons. It is the
// only registration point for icons in this package.
var registry = map[string]*ui.SVG{
	"audio-lines.svg":   AudioLines,
	"chevron-left.svg":  ChevronLeft,
	"chevron-right.svg": ChevronRight,
	"eraser.svg":        Eraser,
	"maximize.svg":      Maximize,
	"minimize.svg":      Minimize,
	"minus.svg":         Minus,
	"pause.svg":         Pause,
	"play.svg":          Play,
	"plus.svg":          Plus,
	"rotate-ccw.svg":    RotateCcw,
	"focus.svg":         Focus,
	"square.svg":        Square,
	"zoom-in.svg":       ZoomIn,
	"zoom-out.svg":      ZoomOut,
}

func embeddedSVG(name string) []byte {
	// A missing embedded file yields nil, which ui.MustParseSVG rejects by
	// panicking during package initialization.
	data, _ := svgFS.ReadFile("svg/" + name)
	return data
}
