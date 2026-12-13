package features

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"auth_service/internal/domain/user"
)

func TestJWTIncludesAccessClaims(t *testing.T) {
	key := strings.Repeat("a", 32)
	svc := NewJWTService(key, time.Hour)
	signed, err := svc.CreateToken("user-123", user.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	var claims accessClaims
	_, err = jwt.ParseWithClaims(signed, &claims, func(_ *jwt.Token) (any, error) {
		return []byte(key), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(),
		jwt.WithIssuer("shop-auth"), jwt.WithAudience("shop-api"))
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-123" || claims.Role != user.RoleAdmin ||
		claims.ExpiresAt.Sub(claims.IssuedAt.Time) != time.Hour {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestJWTServiceRequiresSecret(t *testing.T) {
	if _, err := NewJWTService("", time.Hour).CreateToken("user-123", user.RoleUser); err == nil {
		t.Fatal("expected an error for an empty signing key")
	}
}
