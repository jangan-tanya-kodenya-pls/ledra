package auth

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"golang-blockchain/internal/config"
	internalhttp "golang-blockchain/internal/http"
	"golang-blockchain/internal/storage/postgres"
)

const claimsGinKey = "auth_claims"

// UserStore abstracts user persistence for authentication and startup seeding.
type UserStore interface {
	UpsertUser(ctx context.Context, user postgres.User) error
	GetUserByUsername(ctx context.Context, username string) (postgres.User, error)
}

// Claims represents authenticated JWT claims stored in request context.
type Claims struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// LoginResponse is returned by POST /api/v1/auth/login (Section 12.2).
type LoginResponse struct {
	Token     string    `json:"token"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Service handles user seeding, credential verification, JWT signing, and Gin auth middleware.
type Service struct {
	users  UserStore
	secret []byte
	ttl    time.Duration
}

// NewService creates an auth Service.
func NewService(users UserStore, jwtSecret string, jwtTTL time.Duration) *Service {
	return &Service{
		users:  users,
		secret: []byte(jwtSecret),
		ttl:    jwtTTL,
	}
}

// SeedUsers upserts development seed users with bcrypt-hashed passwords.
func (s *Service) SeedUsers(ctx context.Context, seedUsers []config.SeedUser) error {
	for _, su := range seedUsers {
		hash, err := bcrypt.GenerateFromPassword([]byte(su.Password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash password for %q: %w", su.Username, err)
		}
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.New()
		}
		if err := s.users.UpsertUser(ctx, postgres.User{
			ID:           id.String(),
			Username:     su.Username,
			PasswordHash: string(hash),
			Role:         su.Role,
		}); err != nil {
			return fmt.Errorf("seed user %q: %w", su.Username, err)
		}
	}
	return nil
}

// Login verifies username/password against bcrypt hash and returns a signed HS256 JWT.
func (s *Service) Login(ctx context.Context, username, password string) (LoginResponse, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return LoginResponse{}, internalhttp.NewDomainError(internalhttp.ErrUnauthorized, "invalid credentials", nil)
	}

	user, err := s.users.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return LoginResponse{}, internalhttp.NewDomainError(internalhttp.ErrUnauthorized, "invalid credentials", nil)
		}
		return LoginResponse{}, fmt.Errorf("lookup user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return LoginResponse{}, internalhttp.NewDomainError(internalhttp.ErrUnauthorized, "invalid credentials", nil)
	}

	now := time.Now().UTC()
	exp := now.Add(s.ttl)
	claims := Claims{
		Username: user.Username,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.Username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	if err != nil {
		return LoginResponse{}, fmt.Errorf("sign jwt: %w", err)
	}

	return LoginResponse{
		Token:     signed,
		Role:      user.Role,
		ExpiresAt: exp,
	}, nil
}

// ParseToken verifies a signed HS256 JWT string and returns its Claims.
func (s *Service) ParseToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method %v", token.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid || claims.Username == "" || claims.Role == "" {
		return nil, errors.New("invalid jwt claims")
	}
	return claims, nil
}

// HandleLogin handles POST /api/v1/auth/login.
func (s *Service) HandleLogin(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		internalhttp.WriteError(c, nethttp.StatusBadRequest, internalhttp.ErrValidation, "invalid login request", nil)
		return
	}

	resp, err := s.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		internalhttp.WriteDomainError(c, err)
		return
	}
	internalhttp.WriteData(c, nethttp.StatusOK, resp)
}

// OptionalAuth attaches validated JWT claims to the request context if a valid Bearer token is present.
func (s *Service) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr := extractBearerToken(c.GetHeader("Authorization"))
		if tokenStr != "" {
			if claims, err := s.ParseToken(tokenStr); err == nil {
				c.Set(claimsGinKey, claims)
			}
		}
		c.Next()
	}
}

// RequireRoles enforces a valid Bearer JWT and checks that claims.Role is in allowedRoles.
func (s *Service) RequireRoles(allowedRoles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedRoles))
	for _, r := range allowedRoles {
		allowed[r] = struct{}{}
	}
	return func(c *gin.Context) {
		tokenStr := extractBearerToken(c.GetHeader("Authorization"))
		if tokenStr == "" {
			internalhttp.WriteError(c, nethttp.StatusUnauthorized, internalhttp.ErrUnauthorized, "missing bearer token", nil)
			return
		}
		claims, err := s.ParseToken(tokenStr)
		if err != nil {
			internalhttp.WriteError(c, nethttp.StatusUnauthorized, internalhttp.ErrUnauthorized, "invalid or expired token", nil)
			return
		}
		if _, ok := allowed[claims.Role]; !ok {
			internalhttp.WriteError(c, nethttp.StatusForbidden, internalhttp.ErrForbidden, "insufficient role permissions", nil)
			return
		}
		c.Set(claimsGinKey, claims)
		c.Next()
	}
}

// ClaimsFromGin extracts authenticated Claims from Gin context, or nil if anonymous.
func ClaimsFromGin(c *gin.Context) *Claims {
	v, ok := c.Get(claimsGinKey)
	if !ok {
		return nil
	}
	claims, _ := v.(*Claims)
	return claims
}

// IsAuthenticated reports whether the request carries valid ADMIN or AUDITOR credentials.
func IsAuthenticated(c *gin.Context) bool {
	return ClaimsFromGin(c) != nil
}

func extractBearerToken(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
