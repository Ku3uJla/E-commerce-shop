package features

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"auth_service/internal/domain/user"
)

const defaultTokenTTL = time.Hour

type JWTService struct {
	secret []byte
	ttl    time.Duration
}

type accessClaims struct {
	jwt.RegisteredClaims
	Role user.Role `json:"role"`
}

func NewJWTService(secret string, ttl time.Duration) *JWTService {
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	return &JWTService{secret: []byte(secret), ttl: ttl}
}

func (s *JWTService) CreateToken(id string, role user.Role) (string, error) {
	if len(s.secret) < 32 {
		return "", errors.New("JWT_SECRET must be at least 32 bytes")
	}
	now := time.Now().UTC()
	claims := accessClaims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "shop-auth", Audience: jwt.ClaimStrings{"shop-api"}, Subject: id,
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}
