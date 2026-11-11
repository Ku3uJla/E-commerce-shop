package http

import (
	nethttp "net/http"
	"strings"

	graphql "github.com/graph-gophers/graphql-go"
	"github.com/graph-gophers/graphql-go/relay"

	"graphql_gateway/internal/graph"
)

const sandboxHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>GraphQL Sandbox</title>
  <style>html, body { margin: 0; height: 100%; } #sandbox { height: 100vh; }</style>
</head>
<body>
  <div id="sandbox"></div>
  <script src="https://embeddable-sandbox.cdn.apollographql.com/_latest/embeddable-sandbox.umd.production.min.js"></script>
  <script>
    new window.EmbeddedSandbox({
      target: "#sandbox",
      initialEndpoint: location.origin + location.pathname,
      initialState: {
        document: "query OrdersByUser($userId: ID!) {\n  ordersByUserId(userId: $userId) {\n    id\n    userId\n    createdAt\n    items {\n      quantity\n      product {\n        id\n        name\n        price\n      }\n    }\n  }\n}",
        variables: { userId: "11111111-1111-1111-1111-111111111111" },
      },
    });
  </script>
</body>
</html>`

func NewRouter(schema *graphql.Schema, catalog graph.ProductFetcher, dev bool) nethttp.Handler {
	mux := nethttp.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	api := withLoaders(catalog, &relay.Handler{Schema: schema})
	mux.Handle("POST /graphql", api)
	mux.HandleFunc("GET /graphql", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if !dev || !strings.Contains(r.Header.Get("Accept"), "text/html") {
			nethttp.Error(w, "send queries with POST", nethttp.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sandboxHTML))
	})
	mux.HandleFunc("OPTIONS /graphql", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		w.WriteHeader(nethttp.StatusNoContent)
	})

	return withCORS(mux)
}

func withLoaders(catalog graph.ProductFetcher, next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		ctx := graph.WithLoaders(r.Context(), graph.NewLoaders(catalog))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func withCORS(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		next.ServeHTTP(w, r)
	})
}
