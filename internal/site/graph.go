package site

import (
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

// GraphNode is a page in the global graph. X/Y are a deterministic layout
// computed at build time so the client can paint immediately.
type GraphNode struct {
	ID     string  `json:"id"`     // page slug
	Title  string  `json:"title"`  // display label
	URL    string  `json:"url"`    // relative to the site root ("" = home)
	Group  string  `json:"group"`  // top-level folder, used for colouring
	Degree int     `json:"degree"` // number of distinct neighbours
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}

type GraphLink struct {
	Source int `json:"source"`
	Target int `json:"target"`
}

type GraphData struct {
	Nodes []GraphNode `json:"nodes"`
	Links []GraphLink `json:"links"`
}

func nodeURL(slug string) string {
	if slug == "index" {
		return ""
	}
	if strings.HasSuffix(slug, "/index") {
		return strings.TrimSuffix(slug, "index")
	}
	return slug
}

func (s *Site) buildGraph() *GraphData {
	g := &GraphData{Nodes: make([]GraphNode, 0, len(s.Published))}
	docIdx := make(map[*ofm.Doc]int, len(s.Published))
	for _, d := range s.Published {
		docIdx[d] = len(g.Nodes)
		g.Nodes = append(g.Nodes, graphNodeFor(d.Slug, d.Title, d.RelPath))
	}

	tagEdges := s.addTagGraphNodes(g, docIdx)

	for _, ep := range s.ExtraPages {
		g.Nodes = append(g.Nodes, graphNodeFor(ep.Slug, ep.Title, ep.RelPath))
	}
	slugIndex := make(map[string]int, len(g.Nodes))
	for i := range g.Nodes {
		slugIndex[g.Nodes[i].ID] = i
	}

	seen := make(map[[2]int]bool)
	addEdge := func(a, b int) {
		if a == b || a < 0 || b < 0 {
			return
		}
		if a > b {
			a, b = b, a
		}
		k := [2]int{a, b}
		if seen[k] {
			return
		}
		seen[k] = true
		g.Links = append(g.Links, GraphLink{Source: a, Target: b})
		g.Nodes[a].Degree++
		g.Nodes[b].Degree++
	}
	for _, e := range s.edges {
		a, okA := docIdx[e[0]]
		b, okB := docIdx[e[1]]
		if okA && okB {
			addEdge(a, b)
		}
	}
	for _, e := range tagEdges {
		addEdge(e[0], e[1])
	}
	for _, e := range s.extraEdges {
		a, okA := slugIndex[e[0]]
		b, okB := slugIndex[e[1]]
		if okA && okB {
			addEdge(a, b)
		}
	}
	layoutGraph(g.Nodes, g.Links)
	return g
}

// graphNodeFor builds a graph node for a page, deriving its colour group from
// the top-level vault folder.
func graphNodeFor(pageSlug, title, relPath string) GraphNode {
	group := ""
	if i := strings.IndexByte(relPath, '/'); i > 0 {
		group = relPath[:i]
	}
	return GraphNode{
		ID:    pageSlug,
		Title: title,
		URL:   nodeURL(pageSlug),
		Group: group,
	}
}

// addTagGraphNodes appends the "#tag" graph nodes (unless the graph is
// configured to omit tags) and returns the doc→tag edges as node index pairs.
func (s *Site) addTagGraphNodes(g *GraphData, docIdx map[*ofm.Doc]int) [][2]int {
	if !s.Cfg.Graph.ShowTagsOn() {
		return nil
	}
	excluded := map[string]bool{}
	for _, t := range s.Cfg.Graph.RemoveTags {
		t = strings.TrimPrefix(strings.TrimSpace(t), "#")
		if t == "" {
			continue
		}
		excluded[strings.ToLower(t)] = true
		excluded[strings.ToLower(slug.TagSlug(t))] = true
	}
	tagIndex := map[string]int{}
	var tagIDs []string
	for _, d := range s.Published {
		for _, t := range d.Tags {
			key := strings.ToLower(t)
			if excluded[key] || excluded[strings.ToLower(slug.TagSlug(t))] {
				continue
			}
			id := "tags/" + slug.TagSlug(t)
			if id == "tags/" || id == "tags" {
				continue
			}
			if _, ok := tagIndex[id]; !ok {
				tagIndex[id] = -1
				tagIDs = append(tagIDs, id)
			}
		}
	}
	sort.Strings(tagIDs)
	for _, id := range tagIDs {
		tagIndex[id] = len(g.Nodes)
		g.Nodes = append(g.Nodes, GraphNode{
			ID:    id,
			Title: "#" + strings.TrimPrefix(id, "tags/"),
			URL:   id,
			Group: "tags",
		})
	}
	var tagEdges [][2]int
	for _, d := range s.Published {
		for _, t := range d.Tags {
			if idx, ok := tagIndex["tags/"+slug.TagSlug(t)]; ok {
				tagEdges = append(tagEdges, [2]int{docIdx[d], idx})
			}
		}
	}
	return tagEdges
}

// graphJSON marshals the graph for emission. Building it before the output
// directory is touched keeps a failed build from destroying the last output.
func (s *Site) graphJSON() ([]byte, error) {
	return json.Marshal(s.buildGraph())
}

// layoutGraph runs a deterministic force layout (d3-style: 1/d^2 repulsion,
// spring links, mild gravity). Disconnected notes stay scattered near their
// deterministic starting positions instead of forming a giant ring. For very
// large vaults it falls back to a grid to keep the build fast.
func layoutGraph(nodes []GraphNode, links []GraphLink) {
	n := len(nodes)
	if n == 0 {
		return
	}
	if n == 1 {
		nodes[0].X, nodes[0].Y = 0, 0
		return
	}
	if n > 1200 {
		layoutGraphGrid(nodes)
		return
	}
	layoutGraphForce(nodes, links)
}

// layoutGraphGrid places nodes on a square grid for very large vaults.
func layoutGraphGrid(nodes []GraphNode) {
	n := len(nodes)
	k := math.Sqrt(1_000_000.0 / float64(n))
	cols := int(math.Ceil(math.Sqrt(float64(n))))
	for i := range nodes {
		nodes[i].X = float64(i%cols) * k
		nodes[i].Y = float64(i/cols) * k
	}
}

// layoutGraphForce runs the deterministic force-directed layout.
func layoutGraphForce(nodes []GraphNode, links []GraphLink) {
	n := len(nodes)
	const (
		repulsion    = 900.0
		linkDist     = 55.0
		linkStrength = 0.05
		gravity      = 0.0015
		damping      = 0.6
		maxStep      = 25.0
		iterations   = 300
	)
	spread := math.Sqrt(float64(n)) * 35
	xs := make([]float64, n)
	ys := make([]float64, n)
	vx := make([]float64, n)
	vy := make([]float64, n)
	dx := make([]float64, n)
	dy := make([]float64, n)
	for i := range nodes {
		xs[i] = (rand01(i*2+1) - 0.5) * spread
		ys[i] = (rand01(i*2+2) - 0.5) * spread
	}
	for it := 0; it < iterations; it++ {
		for i := range dx {
			dx[i], dy[i] = 0, 0
		}
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				ddx := xs[i] - xs[j]
				ddy := ys[i] - ys[j]
				d2 := ddx*ddx + ddy*ddy
				if d2 < 1 {
					d2 = 1
					ddx = 0.01 * float64(i-j)
					ddy = 0.01
				}
				d := math.Sqrt(d2)
				f := repulsion / d2
				fx := ddx / d * f
				fy := ddy / d * f
				dx[i] += fx
				dy[i] += fy
				dx[j] -= fx
				dy[j] -= fy
			}
		}
		for _, e := range links {
			a, b := e.Source, e.Target
			ddx := xs[a] - xs[b]
			ddy := ys[a] - ys[b]
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < 1e-6 {
				continue
			}
			f := (d - linkDist) * linkStrength
			fx := ddx / d * f
			fy := ddy / d * f
			dx[a] -= fx
			dy[a] -= fy
			dx[b] += fx
			dy[b] += fy
		}
		for i := 0; i < n; i++ {
			dx[i] -= xs[i] * gravity
			dy[i] -= ys[i] * gravity
			vx[i] = (vx[i] + dx[i]) * damping
			vy[i] = (vy[i] + dy[i]) * damping
			sp := math.Sqrt(vx[i]*vx[i] + vy[i]*vy[i])
			if sp > maxStep {
				vx[i] = vx[i] / sp * maxStep
				vy[i] = vy[i] / sp * maxStep
			}
			xs[i] += vx[i]
			ys[i] += vy[i]
		}
	}
	for i := range nodes {
		nodes[i].X = math.Round(xs[i]*10) / 10
		nodes[i].Y = math.Round(ys[i]*10) / 10
	}
}

// rand01 is a deterministic hash-based pseudo random number in [0, 1).
func rand01(seed int) float64 {
	x := uint64(seed)*0x9E3779B97F4A7C15 + 0x2545F4914F6CDD1D
	x ^= x >> 30
	x *= 0xBF58476D1CE4E5B9
	x ^= x >> 27
	x *= 0x94D049BB133111EB
	x ^= x >> 31
	return float64(x>>11) / float64(uint64(1)<<53)
}
