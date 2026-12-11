package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gerardrecinto/resource-graph/api"
	"github.com/gerardrecinto/resource-graph/etl"
	"github.com/gerardrecinto/resource-graph/store"
)

func srv(t *testing.T, key string) *httptest.Server {
	f, _ := os.Open("../testdata/day1.json")
	defer f.Close()
	inv, _ := etl.Read(f)
	st := store.NewMemory()
	if _, err := etl.Run(context.Background(), st, inv, etl.Options{}); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer((&api.Server{St: st, Key: key}).Handler())
	t.Cleanup(s.Close)
	return s
}

func get(t *testing.T, url, key string) (int, map[string]any) {
	req, _ := http.NewRequest("GET", url, nil)
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(r.Body).Decode(&m)
	return r.StatusCode, m
}

func TestEndpoints(t *testing.T) {
	s := srv(t, "")
	if c, m := get(t, s.URL+"/v1/exposed", ""); c != 200 || len(m["findings"].([]any)) != 2 {
		t.Fatalf("exposed %d %v", c, m)
	}
	if c, m := get(t, s.URL+"/v1/blast-radius/role-web?depth=2", ""); c != 200 || len(m["affected"].([]any)) != 3 {
		t.Fatalf("blast %d %v", c, m)
	}
	if c, m := get(t, s.URL+"/v1/resources/nope", ""); c != 404 || m["error"].(map[string]any)["code"] != "not_found" {
		t.Fatalf("404 %d %v", c, m)
	}
}

func TestDepthLimit(t *testing.T) {
	s := srv(t, "")
	for _, d := range []string{"0", "9", "x"} {
		if c, _ := get(t, s.URL+"/v1/blast-radius/role-web?depth="+d, ""); c != 400 {
			t.Fatalf("depth=%s gave %d", d, c)
		}
	}
}

func TestPagination(t *testing.T) {
	s := srv(t, "")
	seen := 0
	url := s.URL + "/v1/resources?first=5"
	for pages := 0; pages < 10; pages++ {
		c, m := get(t, url, "")
		if c != 200 {
			t.Fatal(c, m)
		}
		seen += len(m["items"].([]any))
		next, _ := m["next"].(string)
		if next == "" {
			break
		}
		url = s.URL + "/v1/resources?first=5&after=" + next
	}
	if seen != 14 {
		t.Fatalf("paged through %d nodes, want 14", seen)
	}
	if c, _ := get(t, s.URL+"/v1/resources?after=!!!", ""); c != 400 {
		t.Fatal("bad cursor accepted")
	}
}

func TestKey(t *testing.T) {
	s := srv(t, "secret")
	if c, _ := get(t, s.URL+"/v1/exposed", ""); c != 401 {
		t.Fatalf("no key gave %d", c)
	}
	if c, _ := get(t, s.URL+"/v1/exposed", "secret"); c != 200 {
		t.Fatalf("right key gave %d", c)
	}
	if c, _ := get(t, s.URL+"/healthz", ""); c != 200 {
		t.Fatalf("healthz gave %d", c)
	}
}
