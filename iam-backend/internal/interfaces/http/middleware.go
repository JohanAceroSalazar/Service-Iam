package httpapi

import (
	"context"
	"net/http"
	"strings"

	"iam-backend/internal/domain"
	"iam-backend/internal/infrastructure/security"
)

type contextKey string

const userContextKey = contextKey("user")

func RequireAuth(jwtSecret string, requiredFeatures []string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			respondError(w, http.StatusUnauthorized, "missing Authorization header")
			return
		}
		parts := strings.Fields(authHeader)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			respondError(w, http.StatusUnauthorized, "invalid Authorization header")
			return
		}
		claims, err := security.ParseAccessToken(jwtSecret, parts[1])
		if err != nil {
			respondError(w, http.StatusUnauthorized, "invalid token")
			return
		}
		for _, required := range requiredFeatures {
			if required != "" && !contains(claims.Features, required) {
				respondError(w, http.StatusForbidden, "missing required feature")
				return
			}
		}
		ctx := context.WithValue(r.Context(), userContextKey, claims)
		next(w, r.WithContext(ctx))
	}
}

func authClaimsFromContext(ctx context.Context) *domain.AuthClaims {
	value, _ := ctx.Value(userContextKey).(*domain.AuthClaims)
	return value
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
