package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestGatewayForwardsVerifiedIdentityOnly(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	subject := "11111111-1111-4111-8111-111111111111"
	now := time.Now()
	claims := accessClaims{
		Role: "user",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "shop-auth", Audience: jwt.ClaimStrings{"shop-api"},
			Subject: subject, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
	valid, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Hour))
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	upstreamCalls := 0
	gateway := newGateway(key, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		if r.Header.Get("X-User-Role") != "user" || r.Header.Get("X-User-Id") != subject ||
			r.Header.Get("Authorization") != "" {
			t.Error("upstream did not receive only the verified identity")
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tt := range []struct {
		token string
		want  int
	}{
		{"", 401}, {"invalid-test-token", 401}, {expired, 401}, {valid, 204},
	} {
		request := httptest.NewRequest(http.MethodPost, "/products", nil)
		request.Header.Set("X-User-Role", "admin")
		request.Header.Set("X-User-Id", "unverified-id")
		if tt.token != "" {
			request.Header.Set("Authorization", "Bearer "+tt.token)
		}
		response := httptest.NewRecorder()
		gateway.ServeHTTP(response, request)
		if response.Code != tt.want {
			t.Errorf("authenticated route returned %d, want %d", response.Code, tt.want)
		}
	}
	if upstreamCalls != 1 {
		t.Fatalf("upstream called %d times, want 1", upstreamCalls)
	}
}

func TestRateLimitCountsRequestsByIPAndResets(t *testing.T) {
	limiter := newRateLimiter()
	now := time.Unix(100, 0)
	limiter.now = func() time.Time { return now }
	for i := 1; i <= 101; i++ {
		response := httptest.NewRecorder()
		allowed := limiter.allow(response, "192.0.2.1:61000", false)
		if allowed != (i <= 100) {
			t.Fatalf("request %d: allowed=%v", i, allowed)
		}
		if i >= 100 && response.Header().Get("X-RateLimit-Remaining") != "0" {
			t.Fatalf("request %d: incorrect remaining quota", i)
		}
	}
	if !limiter.allow(httptest.NewRecorder(), "192.0.2.2:61000", false) {
		t.Fatal("another IP inherited the quota")
	}
	now = now.Add(rateWindow)
	res := httptest.NewRecorder()
	if !limiter.allow(res, "192.0.2.1:62000", false) || res.Header().Get("X-RateLimit-Remaining") != "99" {
		t.Fatal("global limit did not reset")
	}
}

func TestLoginAliasesShareFiveAttempts(t *testing.T) {
	gateway := newGateway(nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	aliases := []string{"/auth/login", "/api/auth/login", "/api/v1/auth/login"}
	for i := 0; i < 6; i++ {
		request := httptest.NewRequest(http.MethodPost, aliases[i%len(aliases)], strings.NewReader(`{}`))
		request.Header.Set("X-Forwarded-For", "192.0.2."+string(rune('1'+i)))
		response := httptest.NewRecorder()
		gateway.ServeHTTP(response, request)
		if response.Header().Get("X-RateLimit-Limit") != "5" ||
			(i < 5 && response.Code != 401) || (i == 5 && response.Code != 429) {
			t.Fatalf("login attempt %d: %d %v", i+1, response.Code, response.Header())
		}
	}
}
