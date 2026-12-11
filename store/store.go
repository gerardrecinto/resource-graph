// Package store is the storage interface. Memory and Neo4j both implement it and share one test suite.
package store

import (
	"context"

	"github.com/gerardrecinto/resource-graph/graph"
)

const MaxDepth = 8

type Store interface {
	// Replace makes the store match g exactly: upsert everything in g, delete everything else.
	Replace(ctx context.Context, run string, g *graph.Graph) error
	Count(ctx context.Context) (int, error)
	Node(ctx context.Context, id string) (graph.Node, bool, error)
	// List pages nodes in id order. after is the last id of the previous page.
	List(ctx context.Context, kind, after string, first int) ([]graph.Node, error)
	BlastRadius(ctx context.Context, id string, depth int) ([]graph.Hit, error)
	Paths(ctx context.Context, from, to string, depth int) ([][]string, error)
	Exposed(ctx context.Context) ([]graph.Finding, error)
}
