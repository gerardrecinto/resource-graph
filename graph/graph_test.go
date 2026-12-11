package graph

import (
	"reflect"
	"testing"
)

func build(t *testing.T) *Graph {
	g := New()
	for _, n := range []Node{{ID: "internet", Kind: "internet"}, {ID: "lb", Kind: "alb"}, {ID: "app", Kind: "ec2"}, {ID: "role", Kind: "iam_role"},
		{ID: "db", Kind: "rds", Sensitive: true}, {ID: "pii", Kind: "s3", Sensitive: true}, {ID: "job", Kind: "ec2"}} {
		if err := g.AddNode(n); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range []Edge{{"internet", "lb", "allows"}, {"lb", "app", "routes"}, {"app", "db", "connects"}, {"app", "role", "assumes"}, {"role", "pii", "reads"}, {"job", "role", "assumes"}} {
		if err := g.AddEdge(e); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func TestBlastRadius(t *testing.T) {
	g := build(t)
	got := g.BlastRadius("role", 6)
	want := []Hit{{"app", 1}, {"job", 1}, {"lb", 2}, {"internet", 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if h := g.BlastRadius("role", 1); len(h) != 2 {
		t.Fatalf("depth limit ignored: %v", h)
	}
	if g.BlastRadius("nope", 3) != nil {
		t.Fatal("unknown id should return nil")
	}
}

func TestBlastRadiusCycleTerminates(t *testing.T) {
	g := build(t)
	if err := g.AddEdge(Edge{"pii", "app", "notifies"}); err != nil {
		t.Fatal(err)
	}
	if h := g.BlastRadius("app", 10); len(h) == 0 {
		t.Fatal("expected hits")
	}
}

func TestPathsAndExposed(t *testing.T) {
	g := build(t)
	p := g.Paths("internet", "pii", 6, 10)
	if len(p) != 1 || !reflect.DeepEqual(p[0], []string{"internet", "lb", "app", "role", "pii"}) {
		t.Fatalf("paths %v", p)
	}
	if g.Paths("internet", "pii", 3, 10) != nil {
		t.Fatal("max depth ignored")
	}
	f := g.Exposed(8)
	if len(f) != 2 || f[0].Target != "db" || len(f[0].Path) != 4 {
		t.Fatalf("findings %v", f)
	}
}

func TestValidation(t *testing.T) {
	g := New()
	if g.AddNode(Node{ID: "a"}) == nil {
		t.Fatal("kind required")
	}
	_ = g.AddNode(Node{ID: "a", Kind: "x"})
	if g.AddNode(Node{ID: "a", Kind: "x"}) == nil {
		t.Fatal("duplicate accepted")
	}
	if g.AddEdge(Edge{"a", "ghost", "t"}) == nil {
		t.Fatal("dangling edge accepted")
	}
}
