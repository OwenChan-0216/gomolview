// Package raster implements an analytic, pure Go orthographic CPU renderer
// for scene snapshots. It renders spheres, finite two-color cylinders, and
// depth-tested line segments with per-pixel linear view-space depth, and shares
// the same camera and intersection mathematics for ray picking.
package raster
