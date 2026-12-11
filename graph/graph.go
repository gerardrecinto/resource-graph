// Package graph is the in-memory resource graph. An edge A -> B means "A can reach or uses B".
package graph

import (
	"fmt"
	"sort"
	"strings"
)

type Node struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	Account   string            `json:"account,omitempty"`
	Sensitive bool              `json:"sensitive,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
}

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

type Hit struct {
	ID    string `json:"id"`
	Depth int    `json:"depth"`
}

type Finding struct {
	Target string   `json:"target"`
	Path   []string `json:"path"`
}

const InternetID = "internet"

type Graph struct {
	nodes map[string]Node
	out   map[string]map[string]Edge
	in    map[string]map[string]Edge
}

func New() *Graph {
	return &Graph{nodes: map[string]Node{}, out: map[string]map[string]Edge{}, in: map[string]map[string]Edge{}}
}

func key(e Edge) string { return e.From + "|" + e.To + "|" + e.Type }

func (g *Graph) AddNode(n Node) error {
	if n.ID == "" || n.Kind == "" {
		return fmt.Errorf("node needs id and kind: %+v", n)
	}
	if _, dup := g.nodes[n.ID]; dup {
		return fmt.Errorf("duplicate node id %q", n.ID)
	}
	g.nodes[n.ID] = n
	return nil
}

func (g *Graph) AddEdge(e Edge) error {
	if _, ok := g.nodes[e.From]; !ok {
		return fmt.Errorf("edge %s -> %s: unknown source", e.From, e.To)
	}
	if _, ok := g.nodes[e.To]; !ok {
		return fmt.Errorf("edge %s -> %s: unknown target", e.From, e.To)
	}
	if g.out[e.From] == nil {
		g.out[e.From] = map[string]Edge{}
	}
	if g.in[e.To] == nil {
		g.in[e.To] = map[string]Edge{}
	}
	g.out[e.From][key(e)] = e
	g.in[e.To][key(e)] = e
	return nil
}

func (g *Graph) Node(id string) (Node, bool) { n, ok := g.nodes[id]; return n, ok }
func (g *Graph) Len() int                    { return len(g.nodes) }

func (g *Graph) Nodes() []Node {
	out := make([]Node, 0, len(g.nodes))
	for _, n := range g.nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (g *Graph) Edges() []Edge {
	var out []Edge
	for _, m := range g.out {
		for _, e := range m {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out
}

func (g *Graph) nextIDs(id string, forward bool) []string {
	src := g.in
	if forward {
		src = g.out
	}
	seen := map[string]bool{}
	for _, e := range src[id] {
		if forward {
			seen[e.To] = true
		} else {
			seen[e.From] = true
		}
	}
	ids := make([]string, 0, len(seen))
	for k := range seen {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	return ids
}

// BlastRadius returns everything that can reach id (depends on it), with its shortest distance.
func (g *Graph) BlastRadius(id string, maxDepth int) []Hit {
	if _, ok := g.nodes[id]; !ok {
		return nil
	}
	seen := map[string]bool{id: true}
	frontier := []string{id}
	var hits []Hit
	for d := 1; d <= maxDepth && len(frontier) > 0; d++ {
		var next []string
		for _, n := range frontier {
			for _, p := range g.nextIDs(n, false) {
				if !seen[p] {
					seen[p] = true
					hits = append(hits, Hit{p, d})
					next = append(next, p)
				}
			}
		}
		frontier = next
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Depth != hits[j].Depth {
			return hits[i].Depth < hits[j].Depth
		}
		return hits[i].ID < hits[j].ID
	})
	return hits
}

// Paths returns simple paths from -> to up to maxDepth edges, shortest first, at most limit.
func (g *Graph) Paths(from, to string, maxDepth, limit int) [][]string {
	var all [][]string
	if _, ok := g.nodes[from]; !ok {
		return nil
	}
	var walk func(cur string, path []string, on map[string]bool)
	walk = func(cur string, path []string, on map[string]bool) {
		if cur == to && len(path) > 1 {
			all = append(all, append([]string(nil), path...))
			return
		}
		if len(path)-1 >= maxDepth {
			return
		}
		for _, n := range g.nextIDs(cur, true) {
			if on[n] {
				continue
			}
			on[n] = true
			walk(n, append(path, n), on)
			delete(on, n)
		}
	}
	walk(from, []string{from}, map[string]bool{from: true})
	SortPaths(all)
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all
}

func SortPaths(p [][]string) {
	sort.Slice(p, func(i, j int) bool {
		if len(p[i]) != len(p[j]) {
			return len(p[i]) < len(p[j])
		}
		return strings.Join(p[i], ">") < strings.Join(p[j], ">")
	})
}

// Exposed finds sensitive nodes reachable from the internet, with the shortest path (ties broken alphabetically).
func (g *Graph) Exposed(maxDepth int) []Finding {
	if _, ok := g.nodes[InternetID]; !ok {
		return nil
	}
	parent := map[string]string{InternetID: ""}
	depth := map[string]int{InternetID: 0}
	frontier := []string{InternetID}
	for d := 1; d <= maxDepth && len(frontier) > 0; d++ {
		var next []string
		for _, n := range frontier {
			for _, c := range g.nextIDs(n, true) {
				if _, ok := parent[c]; !ok {
					parent[c] = n
					depth[c] = d
					next = append(next, c)
				}
			}
		}
		frontier = next
	}
	var out []Finding
	for id := range parent {
		if n := g.nodes[id]; n.Sensitive && id != InternetID {
			var path []string
			for c := id; c != ""; c = parent[c] {
				path = append([]string{c}, path...)
			}
			out = append(out, Finding{Target: id, Path: path})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}
