// Package api is the read-only HTTP API: versioned, paginated, with a hard depth limit and optional API key.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gerardrecinto/resource-graph/graph"
	"github.com/gerardrecinto/resource-graph/store"
)

type Server struct {
	St  store.Store
	Key string // when set, requests need header X-API-Key
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		n, err := s.St.Count(r.Context())
		if err != nil {
			fail(w, 503, "store_unavailable", err.Error())
			return
		}
		write(w, 200, map[string]any{"status": "ok", "nodes": n})
	})
	mux.HandleFunc("GET /v1/resources", s.list)
	mux.HandleFunc("GET /v1/resources/{id}", s.get)
	mux.HandleFunc("GET /v1/blast-radius/{id}", s.blast)
	mux.HandleFunc("GET /v1/paths", s.paths)
	mux.HandleFunc("GET /v1/exposed", s.exposed)
	return s.guard(mux)
}

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Key != "" && r.URL.Path != "/healthz" && r.Header.Get("X-API-Key") != s.Key {
			fail(w, 401, "unauthorized", "send the key in the X-API-Key header")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, kind, msg string) {
	write(w, code, map[string]any{"error": map[string]string{"code": kind, "message": msg}})
}

func depth(r *http.Request) (int, string) {
	v := r.URL.Query().Get("depth")
	if v == "" {
		return 4, ""
	}
	d, err := strconv.Atoi(v)
	if err != nil || d < 1 || d > store.MaxDepth {
		return 0, "depth must be a number from 1 to " + strconv.Itoa(store.MaxDepth)
	}
	return d, ""
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	n, ok, err := s.St.Node(r.Context(), r.PathValue("id"))
	switch {
	case err != nil:
		fail(w, 502, "store_error", err.Error())
	case !ok:
		fail(w, 404, "not_found", "no resource with that id")
	default:
		write(w, 200, n)
	}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	first := 50
	if v := r.URL.Query().Get("first"); v != "" {
		f, err := strconv.Atoi(v)
		if err != nil || f < 1 || f > 200 {
			fail(w, 400, "bad_request", "first must be 1 to 200")
			return
		}
		first = f
	}
	after := ""
	if c := r.URL.Query().Get("after"); c != "" {
		b, err := base64.RawURLEncoding.DecodeString(c)
		if err != nil {
			fail(w, 400, "bad_request", "after is not a valid cursor")
			return
		}
		after = string(b)
	}
	nodes, err := s.St.List(r.Context(), r.URL.Query().Get("kind"), after, first+1)
	if err != nil {
		fail(w, 502, "store_error", err.Error())
		return
	}
	next := ""
	if len(nodes) > first {
		nodes = nodes[:first]
		next = base64.RawURLEncoding.EncodeToString([]byte(nodes[first-1].ID))
	}
	if nodes == nil {
		nodes = []graph.Node{}
	}
	write(w, 200, map[string]any{"items": nodes, "next": next})
}

func (s *Server) blast(w http.ResponseWriter, r *http.Request) {
	d, msg := depth(r)
	if msg != "" {
		fail(w, 400, "bad_request", msg)
		return
	}
	id := r.PathValue("id")
	if _, ok, _ := s.St.Node(r.Context(), id); !ok {
		fail(w, 404, "not_found", "no resource with that id")
		return
	}
	hits, err := s.St.BlastRadius(r.Context(), id, d)
	if err != nil {
		fail(w, 502, "store_error", err.Error())
		return
	}
	if hits == nil {
		hits = []graph.Hit{}
	}
	write(w, 200, map[string]any{"id": id, "depth": d, "affected": hits})
}

func (s *Server) paths(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("from") == "" || q.Get("to") == "" {
		fail(w, 400, "bad_request", "from and to are required")
		return
	}
	d, msg := depth(r)
	if msg != "" {
		fail(w, 400, "bad_request", msg)
		return
	}
	p, err := s.St.Paths(r.Context(), q.Get("from"), q.Get("to"), d)
	if err != nil {
		fail(w, 502, "store_error", err.Error())
		return
	}
	if p == nil {
		p = [][]string{}
	}
	write(w, 200, map[string]any{"from": q.Get("from"), "to": q.Get("to"), "paths": p})
}

func (s *Server) exposed(w http.ResponseWriter, r *http.Request) {
	f, err := s.St.Exposed(r.Context())
	if err != nil {
		fail(w, 502, "store_error", err.Error())
		return
	}
	if f == nil {
		f = []graph.Finding{}
	}
	write(w, 200, map[string]any{"findings": f})
}
