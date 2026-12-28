package icons

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const (
	svgRootDir     = "svg"
	svgNamespace   = "http://www.w3.org/2000/svg"
	expectedView   = "0 0 24 24"
	expectedStroke = "2"
)

var kebabCasePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func TestEmbeddedSVGCorpus(t *testing.T) {
	files := collectSVGFiles(t)

	if len(files) == 0 {
		t.Fatal("expected at least one embedded SVG icon")
	}

	for _, name := range files {
		t.Run(name, func(t *testing.T) {
			base := strings.TrimSuffix(name, ".svg")
			if !kebabCasePattern.MatchString(base) {
				t.Errorf("file name %q is not kebab-case", name)
			}

			data, err := svgFS.ReadFile(svgRootDir + "/" + name)
			if err != nil {
				t.Fatalf("read embedded SVG: %v", err)
			}

			icon, err := ui.ParseSVG(data)
			if err != nil {
				t.Fatalf("ui.ParseSVG failed: %v", err)
			}
			if unsupported := icon.Unsupported(); len(unsupported) != 0 {
				t.Errorf("unsupported SVG features: %v", unsupported)
			}

			checkSVGSpec(t, data)
		})
	}
}

func TestIconRegistry(t *testing.T) {
	files := collectSVGFiles(t)
	inFS := make(map[string]bool, len(files))
	for _, name := range files {
		inFS[name] = true
	}

	if len(registry) == 0 {
		t.Fatal("registry must contain at least one icon")
	}

	byValue := make(map[*ui.SVG]string, len(registry))
	for name, icon := range registry {
		if !strings.HasSuffix(name, ".svg") || strings.Contains(name, "/") {
			t.Errorf("registry key %q must be a bare .svg file name", name)
		}
		if !inFS[name] {
			t.Errorf("zombie registry entry %q: no such file in %s/", name, svgRootDir)
		}
		if icon == nil {
			t.Errorf("registry entry %q maps to nil", name)
			continue
		}
		if prev, dup := byValue[icon]; dup {
			t.Errorf("registry entries %q and %q share the same *ui.SVG value", prev, name)
		} else {
			byValue[icon] = name
		}
	}

	for _, name := range files {
		if _, ok := registry[name]; !ok {
			t.Errorf("embedded SVG %q is not registered in registry", name)
		}
	}

	if registry["rotate-ccw.svg"] != RotateCcw || RotateCcw == nil {
		t.Error(`registry["rotate-ccw.svg"] must map to the exported RotateCcw icon`)
	}
	if registry["zoom-in.svg"] != ZoomIn || ZoomIn == nil {
		t.Error(`registry["zoom-in.svg"] must map to the exported ZoomIn icon`)
	}
	if registry["zoom-out.svg"] != ZoomOut || ZoomOut == nil {
		t.Error(`registry["zoom-out.svg"] must map to the exported ZoomOut icon`)
	}
	if registry["maximize.svg"] != Maximize || Maximize == nil {
		t.Error(`registry["maximize.svg"] must map to the exported Maximize icon`)
	}
	if registry["minimize.svg"] != Minimize || Minimize == nil {
		t.Error(`registry["minimize.svg"] must map to the exported Minimize icon`)
	}
}

func collectSVGFiles(t *testing.T) []string {
	t.Helper()

	var files []string
	err := fs.WalkDir(svgFS, svgRootDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != svgRootDir {
				return errors.New("unexpected subdirectory: " + p)
			}
			return nil
		}
		if path.Dir(p) != svgRootDir || !strings.HasSuffix(p, ".svg") {
			return errors.New("unexpected file in svg directory: " + p)
		}
		files = append(files, strings.TrimPrefix(p, svgRootDir+"/"))
		return nil
	})
	if err != nil {
		t.Fatalf("walk svgFS: %v", err)
	}

	slices.Sort(files)
	return files
}

func checkSVGSpec(t *testing.T, data []byte) {
	t.Helper()

	dec := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	rootSeen := false

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("invalid SVG XML: %v", err)
		}

		switch el := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if rootSeen {
					t.Fatal("SVG document has multiple root elements")
				}
				rootSeen = true
				if el.Name.Local != "svg" || el.Name.Space != svgNamespace {
					t.Errorf("root element is {%s}%s, want {%s}svg", el.Name.Space, el.Name.Local, svgNamespace)
				}
				checkRootAttrs(t, el.Attr)
			}
			depth++
		case xml.EndElement:
			depth--
			if depth < 0 {
				t.Fatal("unbalanced closing XML tag")
			}
		}
	}

	if depth != 0 || !rootSeen {
		t.Fatalf("malformed SVG document: rootSeen=%v depth=%d", rootSeen, depth)
	}
}

func checkRootAttrs(t *testing.T, attrs []xml.Attr) {
	t.Helper()

	var viewBox, strokeWidth []string
	for _, attr := range attrs {
		switch attr.Name.Local {
		case "viewBox":
			viewBox = append(viewBox, attr.Value)
		case "stroke-width":
			strokeWidth = append(strokeWidth, attr.Value)
		}
	}

	if len(viewBox) != 1 || viewBox[0] != expectedView {
		t.Errorf("viewBox = %q, want exactly one %q", viewBox, expectedView)
	}
	if len(strokeWidth) != 1 || strokeWidth[0] != expectedStroke {
		t.Errorf("stroke-width = %q, want exactly one %q", strokeWidth, expectedStroke)
	}
}
