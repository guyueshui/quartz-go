package site

// Canvas geometry: viewport layout, node anchors, edge Bezier curves and a
// number formatter for SVG/CSS coordinates.

import (
	"math"
	"strconv"
	"strings"
)

type canvasRect struct {
	x, y, w, h float64
}

// canvasLayout is the normalized coordinate space of a canvas page. Node
// coordinates are shifted by (offsetX, offsetY) so content starts at a small
// padding; rects maps node IDs to their shifted rectangles for edge anchoring.
type canvasLayout struct {
	offsetX, offsetY float64
	width, height    float64
	rects            map[string]canvasRect
}

// layoutCanvas computes the viewport size and normalized node rectangles. An
// empty canvas falls back to 800x500.
func layoutCanvas(cf *canvasFile) canvasLayout {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, n := range cf.Nodes {
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
		if n.X+n.Width > maxX {
			maxX = n.X + n.Width
		}
		if n.Y+n.Height > maxY {
			maxY = n.Y + n.Height
		}
	}
	const pad = 32.0
	if len(cf.Nodes) == 0 || math.IsInf(minX, 1) {
		minX, minY, maxX, maxY = 0, 0, 800, 500
	}
	offX, offY := pad-minX, pad-minY
	l := canvasLayout{
		offsetX: offX,
		offsetY: offY,
		width:   math.Max(1, maxX-minX+2*pad),
		height:  math.Max(1, maxY-minY+2*pad),
		rects:   map[string]canvasRect{},
	}
	for _, n := range cf.Nodes {
		l.rects[n.ID] = canvasRect{x: n.X + offX, y: n.Y + offY, w: n.Width, h: n.Height}
	}
	return l
}

// canvasNodesInPaintOrder returns nodes with groups first so they sit behind
// everything else, preserving input order within each group.
func canvasNodesInPaintOrder(nodes []canvasNode) []canvasNode {
	ordered := make([]canvasNode, 0, len(nodes))
	for _, n := range nodes {
		if n.Type == "group" {
			ordered = append(ordered, n)
		}
	}
	for _, n := range nodes {
		if n.Type != "group" {
			ordered = append(ordered, n)
		}
	}
	return ordered
}

// fmtDim formats a viewport dimension (width/height/viewBox) with no decimal
// places, matching the original canvas markup.
func fmtDim(f float64) string {
	return strconv.FormatFloat(f, 'f', 0, 64)
}

func fmtNum(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "0"
	}
	s := strconv.FormatFloat(f, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	return s
}

// canvasAnchor returns the attachment point on a node side and the outward
// direction used for the edge's Bezier control point. Unknown sides default to
// the Obsidian default of right -> left.
func canvasAnchor(r canvasRect, side string) (x, y, dx, dy float64) {
	switch side {
	case "top":
		return r.x + r.w/2, r.y, 0, -1
	case "bottom":
		return r.x + r.w/2, r.y + r.h, 0, 1
	case "left":
		return r.x, r.y + r.h/2, -1, 0
	case "right":
		return r.x + r.w, r.y + r.h/2, 1, 0
	}
	return r.x + r.w, r.y + r.h/2, 1, 0
}

// canvasEdgePath is the resolved cubic Bezier of an edge plus its label
// midpoint.
type canvasEdgePath struct {
	startX, startY float64
	c1x, c1y       float64
	c2x, c2y       float64
	endX, endY     float64
	labelX, labelY float64
}

// canvasEdgeGeometry computes the edge curve between two normalized node
// rectangles.
func canvasEdgeGeometry(from, to canvasRect, e canvasEdge) canvasEdgePath {
	sx, sy, sdx, sdy := canvasAnchor(from, e.FromSide)
	ex, ey, edx, edy := canvasAnchor(to, e.ToSide)
	dist := math.Hypot(ex-sx, ey-sy)
	handle := math.Max(30, dist*0.35)
	c1x, c1y := sx+sdx*handle, sy+sdy*handle
	c2x, c2y := ex+edx*handle, ey+edy*handle
	return canvasEdgePath{
		startX: sx, startY: sy,
		c1x: c1x, c1y: c1y,
		c2x: c2x, c2y: c2y,
		endX: ex, endY: ey,
		// cubic Bezier midpoint
		labelX: 0.125*sx + 0.375*c1x + 0.375*c2x + 0.125*ex,
		labelY: 0.125*sy + 0.375*c1y + 0.375*c2y + 0.125*ey,
	}
}
