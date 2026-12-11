// resource-graph loads an inventory snapshot and serves the graph over HTTP.
//
//	resource-graph serve --inventory testdata/day1.json
//	resource-graph etl   --inventory testdata/day2.json --neo4j http://localhost:7474
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gerardrecinto/resource-graph/api"
	"github.com/gerardrecinto/resource-graph/etl"
	"github.com/gerardrecinto/resource-graph/store"
)

func main() {
	if len(os.Args) < 2 || (os.Args[1] != "serve" && os.Args[1] != "etl") {
		fmt.Fprintln(os.Stderr, "usage: resource-graph serve|etl --inventory FILE [--neo4j URL] [--addr :8080] [--force]")
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	inv := fs.String("inventory", "", "inventory JSON file")
	neo := fs.String("neo4j", os.Getenv("NEO4J_URL"), "Neo4j HTTP URL; empty means in-memory")
	addr := fs.String("addr", ":8080", "listen address (serve)")
	force := fs.Bool("force", false, "publish even if the snapshot shrank a lot (etl)")
	_ = fs.Parse(os.Args[2:])

	var st store.Store = store.NewMemory()
	if *neo != "" {
		n := store.NewNeo4j(*neo, env("NEO4J_USER", "neo4j"), env("NEO4J_PASSWORD", "neo4j"))
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := n.Setup(ctx); err != nil {
			die("cannot reach Neo4j at %s: %v\nStart one with: docker run -d -p 7474:7474 -p 7687:7687 -e NEO4J_AUTH=neo4j/changeme123 neo4j:5-community", *neo, err)
		}
		st = n
	}

	if *inv != "" {
		f, err := os.Open(*inv)
		if err != nil {
			die("%v", err)
		}
		in, err := etl.Read(f)
		f.Close()
		if err != nil {
			die("%v", err)
		}
		rep, err := etl.Run(context.Background(), st, in, etl.Options{Force: *force})
		if errors.Is(err, etl.ErrShrink) {
			die("%v\nIf the drop is real, run again with --force.", err)
		}
		if err != nil {
			die("etl: %v", err)
		}
		fmt.Printf("loaded run %s: %d nodes, %d edges (was %d nodes)\n", rep.Run, rep.Nodes, rep.Edges, rep.PriorNodes)
	} else if cmd == "etl" {
		die("etl needs --inventory FILE")
	}
	if cmd == "etl" {
		return
	}
	s := &api.Server{St: st, Key: os.Getenv("API_KEY")}
	fmt.Println("listening on", *addr)
	srv := &http.Server{Addr: *addr, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	die("%v", srv.ListenAndServe())
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, f+"\n", a...)
	os.Exit(1)
}
