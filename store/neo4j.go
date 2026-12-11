package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gerardrecinto/resource-graph/graph"
)

// Neo4j talks to Neo4j's HTTP transaction endpoint with the standard library only.
type Neo4j struct {
	URL, User, Pass, DB string
	HTTP                *http.Client
}

func NewNeo4j(url, user, pass string) *Neo4j {
	return &Neo4j{URL: strings.TrimRight(url, "/"), User: user, Pass: pass, DB: "neo4j", HTTP: &http.Client{Timeout: 30 * time.Second}}
}

type stmt struct {
	Statement  string         `json:"statement"`
	Parameters map[string]any `json:"parameters,omitempty"`
}

type resp struct {
	Results []struct {
		Data []struct {
			Row []json.RawMessage `json:"row"`
		} `json:"data"`
	} `json:"results"`
	Errors []struct{ Code, Message string } `json:"errors"`
}

func (n *Neo4j) do(ctx context.Context, stmts ...stmt) (*resp, error) {
	body, _ := json.Marshal(map[string]any{"statements": stmts})
	req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/db/%s/tx/commit", n.URL, n.DB), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(n.User, n.Pass)
	req.Header.Set("Content-Type", "application/json")
	r, err := n.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var out resp
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("neo4j: status %d: %w", r.StatusCode, err)
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("neo4j: %s: %s", out.Errors[0].Code, out.Errors[0].Message)
	}
	return &out, nil
}

// Setup creates the uniqueness constraint that makes MERGE fast and safe.
func (n *Neo4j) Setup(ctx context.Context) error {
	_, err := n.do(ctx, stmt{Statement: "CREATE CONSTRAINT resource_id IF NOT EXISTS FOR (r:Resource) REQUIRE r.id IS UNIQUE"})
	return err
}

// Replace upserts every node and edge tagged with the run id, then deletes whatever the run did not touch.
// One transaction, so a failure leaves the previous snapshot untouched.
func (n *Neo4j) Replace(ctx context.Context, run string, g *graph.Graph) error {
	var nodes, edges []map[string]any
	for _, x := range g.Nodes() {
		props, _ := json.Marshal(x.Props)
		nodes = append(nodes, map[string]any{"id": x.ID, "kind": x.Kind, "account": x.Account, "sensitive": x.Sensitive, "props": string(props)})
	}
	for _, e := range g.Edges() {
		edges = append(edges, map[string]any{"from": e.From, "to": e.To, "type": e.Type})
	}
	p := map[string]any{"run": run, "nodes": nodes, "edges": edges}
	_, err := n.do(ctx,
		stmt{"UNWIND $nodes AS x MERGE (r:Resource {id: x.id}) SET r.kind = x.kind, r.account = x.account, r.sensitive = x.sensitive, r.props = x.props, r.run = $run", p},
		stmt{"UNWIND $edges AS e MATCH (a:Resource {id: e.from}), (b:Resource {id: e.to}) MERGE (a)-[r:REL {type: e.type}]->(b) SET r.run = $run", p},
		stmt{"MATCH ()-[r:REL]->() WHERE r.run <> $run DELETE r", p},
		stmt{"MATCH (r:Resource) WHERE r.run <> $run DETACH DELETE r", p},
	)
	return err
}

func (n *Neo4j) Count(ctx context.Context) (int, error) {
	r, err := n.do(ctx, stmt{Statement: "MATCH (r:Resource) RETURN count(r)"})
	if err != nil {
		return 0, err
	}
	var c int
	_ = json.Unmarshal(r.Results[0].Data[0].Row[0], &c)
	return c, nil
}

const nodeCols = "r.id, r.kind, r.account, r.sensitive, r.props"

func decodeNode(row []json.RawMessage) graph.Node {
	var x graph.Node
	var props string
	_ = json.Unmarshal(row[0], &x.ID)
	_ = json.Unmarshal(row[1], &x.Kind)
	_ = json.Unmarshal(row[2], &x.Account)
	_ = json.Unmarshal(row[3], &x.Sensitive)
	_ = json.Unmarshal(row[4], &props)
	if props != "" && props != "null" {
		_ = json.Unmarshal([]byte(props), &x.Props)
	}
	return x
}

func (n *Neo4j) Node(ctx context.Context, id string) (graph.Node, bool, error) {
	r, err := n.do(ctx, stmt{"MATCH (r:Resource {id: $id}) RETURN " + nodeCols, map[string]any{"id": id}})
	if err != nil || len(r.Results[0].Data) == 0 {
		return graph.Node{}, false, err
	}
	return decodeNode(r.Results[0].Data[0].Row), true, nil
}

func (n *Neo4j) List(ctx context.Context, kind, after string, first int) ([]graph.Node, error) {
	r, err := n.do(ctx, stmt{"MATCH (r:Resource) WHERE r.id > $after AND ($kind = '' OR r.kind = $kind) RETURN " + nodeCols + " ORDER BY r.id LIMIT $first",
		map[string]any{"after": after, "kind": kind, "first": first}})
	if err != nil {
		return nil, err
	}
	var out []graph.Node
	for _, d := range r.Results[0].Data {
		out = append(out, decodeNode(d.Row))
	}
	return out, nil
}

func clampDepth(d int) int {
	if d < 1 {
		return 1
	}
	if d > MaxDepth {
		return MaxDepth
	}
	return d
}

func (n *Neo4j) BlastRadius(ctx context.Context, id string, depth int) ([]graph.Hit, error) {
	q := fmt.Sprintf("MATCH p = (m:Resource)-[:REL*1..%d]->(t:Resource {id: $id}) RETURN m.id, min(length(p)) ORDER BY min(length(p)), m.id", clampDepth(depth))
	r, err := n.do(ctx, stmt{q, map[string]any{"id": id}})
	if err != nil {
		return nil, err
	}
	var out []graph.Hit
	for _, d := range r.Results[0].Data {
		var h graph.Hit
		_ = json.Unmarshal(d.Row[0], &h.ID)
		_ = json.Unmarshal(d.Row[1], &h.Depth)
		if h.ID != id {
			out = append(out, h)
		}
	}
	return out, nil
}

func (n *Neo4j) Paths(ctx context.Context, from, to string, depth int) ([][]string, error) {
	q := fmt.Sprintf("MATCH p = (a:Resource {id: $from})-[:REL*1..%d]->(b:Resource {id: $to}) RETURN [x IN nodes(p) | x.id]", clampDepth(depth))
	r, err := n.do(ctx, stmt{q, map[string]any{"from": from, "to": to}})
	if err != nil {
		return nil, err
	}
	var out [][]string
	for _, d := range r.Results[0].Data {
		var ids []string
		_ = json.Unmarshal(d.Row[0], &ids)
		if simple(ids) {
			out = append(out, ids)
		}
	}
	out = dedupe(out)
	graph.SortPaths(out)
	if len(out) > 50 {
		out = out[:50]
	}
	return out, nil
}

func simple(ids []string) bool {
	seen := map[string]bool{}
	for _, i := range ids {
		if seen[i] {
			return false
		}
		seen[i] = true
	}
	return true
}

func dedupe(p [][]string) [][]string {
	seen := map[string]bool{}
	var out [][]string
	for _, x := range p {
		k := strings.Join(x, ">")
		if !seen[k] {
			seen[k] = true
			out = append(out, x)
		}
	}
	return out
}

func (n *Neo4j) Exposed(ctx context.Context) ([]graph.Finding, error) {
	q := fmt.Sprintf("MATCH p = allShortestPaths((i:Resource {id: 'internet'})-[:REL*1..%d]->(t:Resource {sensitive: true})) RETURN t.id, [x IN nodes(p) | x.id]", MaxDepth)
	r, err := n.do(ctx, stmt{Statement: q})
	if err != nil {
		return nil, err
	}
	best := map[string][]string{}
	for _, d := range r.Results[0].Data {
		var t string
		var ids []string
		_ = json.Unmarshal(d.Row[0], &t)
		_ = json.Unmarshal(d.Row[1], &ids)
		if cur, ok := best[t]; !ok || strings.Join(ids, ">") < strings.Join(cur, ">") {
			best[t] = ids
		}
	}
	var out []graph.Finding
	for t, p := range best {
		out = append(out, graph.Finding{Target: t, Path: p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out, nil
}
