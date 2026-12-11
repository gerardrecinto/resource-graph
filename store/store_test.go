package store_test

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/gerardrecinto/resource-graph/etl"
	"github.com/gerardrecinto/resource-graph/graph"
	"github.com/gerardrecinto/resource-graph/store"
)

func load(t *testing.T, name string) *graph.Graph {
	t.Helper()
	f, err := os.Open("../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	inv, err := etl.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	g, err := etl.Build(inv)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// The same suite runs on every store, so Neo4j and memory must agree.
func suite(t *testing.T, st store.Store) {
	ctx := context.Background()
	if err := st.Replace(ctx, "r1", load(t, "day1.json")); err != nil {
		t.Fatal(err)
	}
	if err := st.Replace(ctx, "r1", load(t, "day1.json")); err != nil { // idempotent
		t.Fatal(err)
	}
	if n, _ := st.Count(ctx); n != 14 {
		t.Fatalf("count after double load = %d, want 14", n)
	}
	hits, err := st.BlastRadius(ctx, "role-report", 6)
	if err != nil {
		t.Fatal(err)
	}
	want := []graph.Hit{{ID: "lambda-report", Depth: 1}}
	if !reflect.DeepEqual(hits, want) {
		t.Fatalf("blast role-report = %v, want %v", hits, want)
	}
	hits, _ = st.BlastRadius(ctx, "role-web", 6)
	if len(hits) != 4 || hits[0].ID != "i-web1" || hits[3].ID != "internet" {
		t.Fatalf("blast role-web = %v", hits)
	}
	ex, err := st.Exposed(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex) != 2 || ex[0].Target != "rds-orders" || ex[1].Target != "secret-db" ||
		!reflect.DeepEqual(ex[0].Path, []string{"internet", "alb-web", "i-web1", "rds-orders"}) {
		t.Fatalf("day1 exposed = %v", ex)
	}
	p, _ := st.Paths(ctx, "internet", "bucket-assets", 6)
	if len(p) != 2 || len(p[0]) != 5 {
		t.Fatalf("paths = %v", p)
	}
	page, _ := st.List(ctx, "ec2", "", 2)
	if len(page) != 2 || page[0].ID != "i-batch" || page[1].ID != "i-web1" {
		t.Fatalf("page 1 = %v", page)
	}
	page, _ = st.List(ctx, "ec2", "i-web1", 5)
	if len(page) != 1 || page[0].ID != "i-web2" {
		t.Fatalf("page 2 = %v", page)
	}
	if n, ok, _ := st.Node(ctx, "bucket-pii"); !ok || !n.Sensitive || n.Account != "analytics" {
		t.Fatalf("node = %v %v", n, ok)
	}

	// Day 2: a public function URL exposes the PII bucket; the batch host is gone and must be deleted.
	if err := st.Replace(ctx, "r2", load(t, "day2.json")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := st.Node(ctx, "i-batch"); ok {
		t.Fatal("stale node i-batch survived the reconcile")
	}
	ex, _ = st.Exposed(ctx)
	if len(ex) != 3 || ex[0].Target != "bucket-pii" ||
		!reflect.DeepEqual(ex[0].Path, []string{"internet", "lambda-report", "role-report", "bucket-pii"}) {
		t.Fatalf("day2 exposed = %v", ex)
	}
}

func TestMemory(t *testing.T) { suite(t, store.NewMemory()) }

// Runs only when NEO4J_URL is set (CI starts a Neo4j service container).
func TestNeo4j(t *testing.T) {
	url := os.Getenv("NEO4J_URL")
	if url == "" {
		t.Skip("NEO4J_URL not set")
	}
	n := store.NewNeo4j(url, os.Getenv("NEO4J_USER"), os.Getenv("NEO4J_PASSWORD"))
	if err := n.Setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	suite(t, n)
}
