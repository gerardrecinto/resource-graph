package etl_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gerardrecinto/resource-graph/etl"
	"github.com/gerardrecinto/resource-graph/store"
)

func inv(t *testing.T, name string) *etl.Inventory {
	f, err := os.Open("../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	i, err := etl.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestRepeatRunIsSafe(t *testing.T) {
	st := store.NewMemory()
	for i := 0; i < 3; i++ {
		rep, err := etl.Run(context.Background(), st, inv(t, "day1.json"), etl.Options{})
		if err != nil || rep.Nodes != 14 {
			t.Fatalf("run %d: %v %+v", i, err, rep)
		}
	}
}

func TestShrinkIsRefusedAndLastGraphKept(t *testing.T) {
	st := store.NewMemory()
	ctx := context.Background()
	if _, err := etl.Run(ctx, st, inv(t, "day1.json"), etl.Options{}); err != nil {
		t.Fatal(err)
	}
	small := inv(t, "day1.json")
	small.Resources, small.Edges = small.Resources[:5], nil
	_, err := etl.Run(ctx, st, small, etl.Options{})
	if !errors.Is(err, etl.ErrShrink) {
		t.Fatalf("want ErrShrink, got %v", err)
	}
	if n, _ := st.Count(ctx); n != 14 {
		t.Fatalf("graph changed to %d nodes after a refused run", n)
	}
	if _, err := etl.Run(ctx, st, small, etl.Options{Force: true}); err != nil {
		t.Fatalf("force should publish: %v", err)
	}
}

func TestRejectsBadInventory(t *testing.T) {
	st := store.NewMemory()
	bad := inv(t, "day1.json")
	bad.Edges = append(bad.Edges, bad.Edges[0])
	bad.Edges[len(bad.Edges)-1].To = "does-not-exist"
	if _, err := etl.Run(context.Background(), st, bad, etl.Options{}); err == nil || !strings.Contains(err.Error(), "unknown target") {
		t.Fatalf("got %v", err)
	}
	if _, err := etl.Read(strings.NewReader(`{"resorces":[]}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
}
