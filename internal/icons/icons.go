// Package icons provides the embedded monochrome Lucide icons used by the UI.
package icons

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed svg
var svgFS embed.FS

// RotateCcw is the Lucide rotate-ccw icon.
var RotateCcw *ui.SVG = ui.MustParseSVG(embeddedSVG("rotate-ccw.svg"))

// registry maps SVG file names under svg/ to their parsed icons. It is the
// only registration point for icons in this package.
var registry = map[string]*ui.SVG{
	"rotate-ccw.svg": RotateCcw,
}

func embeddedSVG(name string) []byte {
	// A missing embedded file yields nil, which ui.MustParseSVG rejects by
	// panicking during package initialization.
	data, _ := svgFS.ReadFile("svg/" + name)
	return data
}
