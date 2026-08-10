package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"

	"iam-backend/internal/application"
	"iam-backend/internal/config"
	"iam-backend/internal/infrastructure/postgres"
	httpapi "iam-backend/internal/interfaces/http"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed loading config: %v", err)
	}

	db, err := postgres.ConnectDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed connecting to database: %v", err)
	}
	defer db.Close()

	repo := postgres.NewRepository(db)
	service := application.NewIAMService(cfg, repo, repo, repo, repo, repo, repo, repo)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := repo.EnsureAdminUser(ctx, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		log.Printf("warning: cannot ensure admin user: %v", err)
	}

	router := mux.NewRouter()
	router.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}).Methods(http.MethodGet)

	api := router.PathPrefix("/api/v1").Subrouter()

	api.HandleFunc("/auth/login", httpapi.LoginHandler(service)).Methods(http.MethodPost)
	api.HandleFunc("/auth/refresh", httpapi.RefreshHandler(service)).Methods(http.MethodPost)
	api.HandleFunc("/auth/logout", httpapi.RequireAuth(cfg.JWTSecret, nil, httpapi.LogoutHandler(service))).Methods(http.MethodPost)
	api.HandleFunc("/auth/me", httpapi.RequireAuth(cfg.JWTSecret, nil, httpapi.MeHandler(service))).Methods(http.MethodGet)

	api.HandleFunc("/users", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_USER_VIEW"}, httpapi.ListUsersHandler(service))).Methods(http.MethodGet)
	api.HandleFunc("/users", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_USER_MANAGE"}, httpapi.CreateUserHandler(service))).Methods(http.MethodPost)
	api.HandleFunc("/users/{id}", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_USER_VIEW"}, httpapi.GetUserHandler(service))).Methods(http.MethodGet)
	api.HandleFunc("/users/{id}", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_USER_MANAGE"}, httpapi.UpdateUserHandler(service))).Methods(http.MethodPut)
	api.HandleFunc("/users/{id}/deactivate", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_USER_MANAGE"}, httpapi.DeactivateUserHandler(service))).Methods(http.MethodPost)
	api.HandleFunc("/users/{id}/sessions", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_USER_VIEW"}, httpapi.ListUserSessionsHandler(service))).Methods(http.MethodGet)
	api.HandleFunc("/users/{id}/sessions/{session_id}", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_USER_VIEW"}, httpapi.RevokeUserSessionHandler(service))).Methods(http.MethodDelete)
	api.HandleFunc("/users/{id}/roles", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_ROLE_ASSIGN"}, httpapi.AssignUserRoleHandler(service))).Methods(http.MethodPost)
	api.HandleFunc("/users/{id}/roles/{role_name}", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_ROLE_ASSIGN"}, httpapi.RevokeUserRoleHandler(service))).Methods(http.MethodDelete)
	api.HandleFunc("/users/{id}/scope-overrides", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_SCOPE_MANAGE"}, httpapi.ListScopeOverridesHandler(service))).Methods(http.MethodGet)
	api.HandleFunc("/users/{id}/scope-overrides", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_SCOPE_MANAGE"}, httpapi.CreateScopeOverrideHandler(service))).Methods(http.MethodPost)
	api.HandleFunc("/users/{id}/scope-overrides/{override_id}", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_SCOPE_MANAGE"}, httpapi.RevokeScopeOverrideHandler(service))).Methods(http.MethodDelete)

	api.HandleFunc("/roles", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_ROLE_VIEW"}, httpapi.ListRolesHandler(service))).Methods(http.MethodGet)
	api.HandleFunc("/roles/{id}/features", httpapi.RequireAuth(cfg.JWTSecret, []string{"IDENTITY_ROLE_VIEW"}, httpapi.ListRoleFeaturesHandler(service))).Methods(http.MethodGet)
	api.HandleFunc("/modules", httpapi.RequireAuth(cfg.JWTSecret, nil, httpapi.ListModulesHandler(service))).Methods(http.MethodGet)
	api.HandleFunc("/reports/login-audit", httpapi.RequireAuth(cfg.JWTSecret, []string{"AUDIT_LOG_VIEW"}, httpapi.LoginAuditReportHandler(service))).Methods(http.MethodGet)

	api.HandleFunc("/auth/password-reset/request", httpapi.RequestPasswordResetHandler(service)).Methods(http.MethodPost)
	api.HandleFunc("/auth/password-reset/confirm", httpapi.ConfirmPasswordResetHandler(service)).Methods(http.MethodPost)

	cors := handlers.CORS(
		handlers.AllowedOrigins([]string{"*"}),
		handlers.AllowedMethods([]string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions}),
		handlers.AllowedHeaders([]string{"Authorization", "Content-Type"}),
	)

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      cors(router),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("IAM backend listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
