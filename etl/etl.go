// Package etl turns an inventory snapshot into a graph and loads it, with checks that keep a bad run from replacing a good graph.
package etl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/gerardrecinto/resource-graph/graph"
	"github.com/gerardrecinto/resource-graph/store"
)

type Inventory struct {
	Run       string       `json:"run"`
	Resources []graph.Node `json:"resources"`
	Edges     []graph.Edge `json:"edges"`
}

var ErrShrink = errors.New("new snapshot is much smaller than the current graph; refusing to publish")

type Options struct {
	// MinRatio is the smallest new/old node ratio accepted. Zero means 0.7.
	MinRatio float64
	Force    bool
}

type Report struct {
	Run                      string `json:"run"`
	Nodes, Edges, PriorNodes int
}

func Read(r io.Reader) (*Inventory, error) {
	var inv Inventory
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&inv); err != nil {
		return nil, fmt.Errorf("read inventory: %w", err)
	}
	return &inv, nil
}

// Build validates the inventory: unique ids, a kind on every node, no edge to a node that is not in the snapshot.
func Build(inv *Inventory) (*graph.Graph, error) {
	g := graph.New()
	for _, n := range inv.Resources {
		if err := g.AddNode(n); err != nil {
			return nil, err
		}
	}
	for _, e := range inv.Edges {
		if err := g.AddEdge(e); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// Run is safe to repeat: the same inventory twice leaves the same graph.
func Run(ctx context.Context, st store.Store, inv *Inventory, o Options) (Report, error) {
	g, err := Build(inv)
	if err != nil {
		return Report{}, err
	}
	prior, err := st.Count(ctx)
	if err != nil {
		return Report{}, err
	}
	ratio := o.MinRatio
	if ratio == 0 {
		ratio = 0.7
	}
	if !o.Force && prior > 0 && float64(g.Len()) < ratio*float64(prior) {
		return Report{PriorNodes: prior, Nodes: g.Len(), Run: inv.Run}, fmt.Errorf("%w (%d nodes, was %d)", ErrShrink, g.Len(), prior)
	}
	if err := st.Replace(ctx, inv.Run, g); err != nil {
		return Report{}, err
	}
	return Report{Run: inv.Run, Nodes: g.Len(), Edges: len(g.Edges()), PriorNodes: prior}, nil
}
