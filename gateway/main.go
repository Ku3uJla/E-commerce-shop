package main

import (
	"encoding/json"
	"errors"
	"log"
	"marketplace/observability"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type accessClaims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

func main() {
	defer observability.Start("gateway")()
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 bytes")
	}
	target, err := url.Parse(os.Getenv("UPSTREAM_URL"))
	if err != nil || target.Host == "" || target.Scheme != "http" {
		log.Fatal("UPSTREAM_URL must be an HTTP origin")
	}
	proxy := &httputil.ReverseProxy{
		Transport: observability.Transport(),
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
			req.SetXForwarded()
		},
	}
	server := &http.Server{
		Addr: ":8090", Handler: observability.Instrument(newGateway([]byte(secret), proxy)),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second,
		DisableGeneralOptionsHandler: true,
	}
	metrics := &http.Server{Addr: ":9091", Handler: observability.Metrics(), ReadHeaderTimeout: 5 * time.Second}
	go func() { log.Print(metrics.ListenAndServe()) }()
	log.Fatal(server.ListenAndServe())
}

func newGateway(secret []byte, next http.Handler) http.Handler {
	limit := newRateLimiter()
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(), jwt.WithIssuer("shop-auth"), jwt.WithAudience("shop-api"),
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Pattern = routeGroup(r.URL.Path)
		login := r.Method == http.MethodPost && authRoute(r.URL.Path, "/login")
		if !limit.allow(w, r.RemoteAddr, login) {
			writeError(w, http.StatusTooManyRequests, "too many requests")
			return
		}

		// The internal router and the edge must agree on the path used for authorization.
		if path.Clean(r.URL.Path) != r.URL.Path || r.URL.EscapedPath() != r.URL.Path {
			writeError(w, http.StatusBadRequest, "invalid route")
			return
		}
		r.Header.Del("X-User-Id")
		r.Header.Del("X-User-Role")
		if !(r.Method == http.MethodPost && authRoute(r.URL.Path, "/register")) {
			r.Header.Del("X-Admin-Registration-Key")
		}

		if !publicRoute(r) {
			claims, err := authenticate(parser, secret, r.Header.Values("Authorization"))
			if err != nil {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeError(w, http.StatusUnauthorized, "valid bearer token required")
				return
			}
			r.Header.Set("X-User-Id", claims.Subject)
			r.Header.Set("X-User-Role", claims.Role)
		}
		r.Header.Del("Authorization")
		next.ServeHTTP(w, r)
	})
}

func authenticate(parser *jwt.Parser, secret []byte, headers []string) (*accessClaims, error) {
	if len(headers) != 1 {
		return nil, errors.New("expected one Authorization header")
	}
	fields := strings.Fields(headers[0])
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return nil, errors.New("expected a bearer token")
	}
	claims := new(accessClaims)
	token, err := parser.ParseWithClaims(fields[1], claims, func(_ *jwt.Token) (any, error) {
		return secret, nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid access token")
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil || id == uuid.Nil || id.String() != claims.Subject {
		return nil, errors.New("invalid subject")
	}
	if claims.Role != "user" && claims.Role != "admin" {
		return nil, errors.New("invalid role")
	}
	return claims, nil
}

func authRoute(route, endpoint string) bool {
	return route == "/auth"+endpoint || route == "/api/auth"+endpoint || route == "/api/v1/auth"+endpoint
}

func publicRoute(r *http.Request) bool {
	route := r.URL.Path
	switch r.Method {
	case http.MethodPost:
		return authRoute(route, "/login") || authRoute(route, "/register")
	case http.MethodOptions:
		return route == "/graphql"
	case http.MethodGet, http.MethodHead:
		if route == "/healthz" || route == "/graphql" {
			return true
		}
		for _, service := range []string{"auth", "catalog", "orders", "payments", "notifications"} {
			prefix := "/docs/" + service
			if route == prefix+"/api-docs" || route == prefix+"/openapi.yaml" {
				return true
			}
		}
	}
	return false
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func routeGroup(route string) string {
	for _, prefix := range []string{"/api/v1/auth", "/api/auth", "/auth", "/api/catalog/products", "/api/v1/products", "/products", "/api/orders", "/orders", "/api/payments", "/api/notifications", "/analytics/summary", "/graphql", "/docs"} {
		if route == prefix || strings.HasPrefix(route, prefix+"/") {
			return prefix
		}
	}
	return "unmatched"
}
