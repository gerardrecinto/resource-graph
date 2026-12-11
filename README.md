# resource-graph

**Live demo: [gerardrecinto.github.io/resource-graph](https://gerardrecinto.github.io/resource-graph/)**. The graph code on that page is this repository's Go code, compiled to WebAssembly.

A Go service that maps cloud resources and how they connect, loads them with a daily ETL that refuses a bad snapshot, and answers two questions: what can the internet reach, and what is affected if this resource fails.

## Try it

Needs Go 1.23 or later.

```bash
git clone https://github.com/gerardrecinto/resource-graph && cd resource-graph
go run ./cmd/resource-graph serve --inventory testdata/day1.json &
curl -s localhost:8080/v1/exposed
curl -s "localhost:8080/v1/blast-radius/role-web?depth=2"
```

`/v1/exposed` returns the two sensitive resources reachable from the internet and the path to each. Load `testdata/day2.json` instead and a public function URL exposes a third.

## With Neo4j

```bash
docker run -d -p 7474:7474 -e NEO4J_AUTH=neo4j/changeme123 neo4j:5-community
export NEO4J_USER=neo4j NEO4J_PASSWORD=changeme123
go run ./cmd/resource-graph etl --inventory testdata/day1.json --neo4j http://localhost:7474
go run ./cmd/resource-graph etl --inventory testdata/day2.json --neo4j http://localhost:7474
```

The second run upserts by id, deletes the resources the run did not see, and runs in one transaction. A run whose snapshot has under 70% of the current nodes is refused unless you pass `--force`.

## Model

An edge `A -> B` means A can reach or uses B. Blast radius is everything that can reach a node. Exposure is every sensitive node reachable from the node with id `internet`.

| Endpoint | Returns |
|---|---|
| `GET /v1/resources?kind=&first=&after=` | page of resources, cursor in `next` |
| `GET /v1/resources/{id}` | one resource |
| `GET /v1/blast-radius/{id}?depth=` | what depends on it, with hop count |
| `GET /v1/paths?from=&to=&depth=` | simple paths, shortest first |
| `GET /v1/exposed` | sensitive resources the internet can reach, with the path |

Depth is 1 to 8. Set `API_KEY` to require an `X-API-Key` header. Errors are `{"error":{"code","message"}}`.

## Tested

`go test -race ./...` covers the graph, the ETL (repeat runs, refused shrink, bad inventory), the API (paging, depth limit, key) and a store suite that runs on memory and, in CI, on a real Neo4j 5 container so both return identical answers.

```
graph/   in-memory graph and algorithms
etl/     inventory to graph, validation, load
store/   Store interface: memory and Neo4j over HTTP
api/     read-only HTTP API
cmd/     resource-graph CLI and the WebAssembly build for the site
```

MIT licensed.
