//go:build js && wasm

// Package main compiles the same graph and ETL code the server uses to WebAssembly, so the project site runs the real thing.
package main

import (
	"encoding/json"
	"strings"
	"syscall/js"

	"github.com/gerardrecinto/resource-graph/etl"
	"github.com/gerardrecinto/resource-graph/graph"
)

var g = graph.New()

func out(v any) any {
	b, _ := json.Marshal(v)
	return string(b)
}

func main() {
	js.Global().Set("rg", map[string]any{
		"load": js.FuncOf(func(_ js.Value, a []js.Value) any {
			inv, err := etl.Read(strings.NewReader(a[0].String()))
			if err == nil {
				var ng *graph.Graph
				if ng, err = etl.Build(inv); err == nil {
					g = ng
					return out(map[string]any{"run": inv.Run, "nodes": g.Nodes(), "edges": g.Edges()})
				}
			}
			return out(map[string]any{"error": err.Error()})
		}),
		"blast": js.FuncOf(func(_ js.Value, a []js.Value) any {
			return out(g.BlastRadius(a[0].String(), a[1].Int()))
		}),
		"exposed": js.FuncOf(func(_ js.Value, _ []js.Value) any { return out(g.Exposed(8)) }),
		"paths": js.FuncOf(func(_ js.Value, a []js.Value) any {
			return out(g.Paths(a[0].String(), a[1].String(), a[2].Int(), 20))
		}),
	})
	select {}
}
