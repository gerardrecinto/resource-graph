package store

import (
	"context"
	"sync"

	"github.com/gerardrecinto/resource-graph/graph"
)

type Memory struct {
	mu  sync.RWMutex
	g   *graph.Graph
	run string
}

func NewMemory() *Memory { return &Memory{g: graph.New()} }

// Replace swaps the whole snapshot at once, so readers never see a half-loaded graph.
func (m *Memory) Replace(_ context.Context, run string, g *graph.Graph) error {
	m.mu.Lock()
	m.g, m.run = g, run
	m.mu.Unlock()
	return nil
}

func (m *Memory) snap() *graph.Graph { m.mu.RLock(); defer m.mu.RUnlock(); return m.g }

func (m *Memory) Count(context.Context) (int, error) { return m.snap().Len(), nil }

func (m *Memory) Node(_ context.Context, id string) (graph.Node, bool, error) {
	n, ok := m.snap().Node(id)
	return n, ok, nil
}

func (m *Memory) List(_ context.Context, kind, after string, first int) ([]graph.Node, error) {
	var out []graph.Node
	for _, n := range m.snap().Nodes() {
		if n.ID <= after || (kind != "" && n.Kind != kind) {
			continue
		}
		out = append(out, n)
		if len(out) == first {
			break
		}
	}
	return out, nil
}

func (m *Memory) BlastRadius(_ context.Context, id string, depth int) ([]graph.Hit, error) {
	return m.snap().BlastRadius(id, depth), nil
}

func (m *Memory) Paths(_ context.Context, from, to string, depth int) ([][]string, error) {
	return m.snap().Paths(from, to, depth, 50), nil
}

func (m *Memory) Exposed(context.Context) ([]graph.Finding, error) {
	return m.snap().Exposed(MaxDepth), nil
}
