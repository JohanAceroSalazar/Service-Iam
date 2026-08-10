package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"iam-backend/internal/application"
	"iam-backend/internal/domain"
)

func LoginHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.LoginRequest
		if !parseJSON(w, r, &req) {
			return
		}

		resp, err := service.Login(r.Context(), req.Email, req.Password, r.UserAgent(), r.RemoteAddr)
		if err != nil {
			if errors.Is(err, application.ErrInvalidCredentials) {
				respondError(w, http.StatusUnauthorized, "invalid credentials")
				return
			}
			if errors.Is(err, application.ErrUserDisabled) {
				respondError(w, http.StatusForbidden, "user account is disabled")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot authenticate")
			return
		}

		respondJSON(w, http.StatusOK, resp)
	}
}

func RefreshHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.RefreshRequest
		if !parseJSON(w, r, &req) {
			return
		}
		if req.RefreshToken == "" {
			respondError(w, http.StatusBadRequest, "refresh_token is required")
			return
		}

		resp, err := service.Refresh(r.Context(), req.RefreshToken)
		if err != nil {
			if errors.Is(err, application.ErrInvalidRefreshToken) {
				respondError(w, http.StatusUnauthorized, "invalid refresh token")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot refresh token")
			return
		}

		respondJSON(w, http.StatusOK, resp)
	}
}

func LogoutHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims := authClaimsFromContext(r.Context())
		if claims == nil {
			respondError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if err := service.Logout(r.Context(), claims.UserID); err != nil {
			respondError(w, http.StatusInternalServerError, "cannot revoke refresh tokens")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func MeHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims := authClaimsFromContext(r.Context())
		if claims == nil {
			respondError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		resp, err := service.Me(r.Context(), claims.UserID)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load user")
			return
		}
		respondJSON(w, http.StatusOK, resp)
	}
}

func ListUsersHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page := parseIntWithDefault(r.URL.Query().Get("page"), 1)
		pageSize := parseIntWithDefault(r.URL.Query().Get("page_size"), 20)
		role := r.URL.Query().Get("role")
		var active *bool
		if isActive := r.URL.Query().Get("is_active"); isActive != "" {
			b, err := strconv.ParseBool(isActive)
			if err == nil {
				active = &b
			}
		}
		if page < 1 {
			page = 1
		}
		if pageSize < 1 || pageSize > 100 {
			pageSize = 20
		}

		users, total, err := service.ListUsers(r.Context(), pageSize, (page-1)*pageSize, role, active, r.URL.Query().Get("training_center_id"))
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load users")
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{
			"data": users,
			"pagination": map[string]any{
				"page":      page,
				"page_size": pageSize,
				"total":     total,
			},
		})
	}
}

func CreateUserHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserCreateRequest
		if !parseJSON(w, r, &req) {
			return
		}
		if req.Email == "" || req.FirstName == "" || req.LastName == "" || req.ActorType == "" {
			respondError(w, http.StatusBadRequest, "missing required fields")
			return
		}

		resp, err := service.CreateUser(r.Context(), req)
		if err != nil {
			if errors.Is(err, application.ErrAlreadyExists) {
				respondError(w, http.StatusConflict, "email already exists")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot create user")
			return
		}
		respondJSON(w, http.StatusCreated, resp)
	}
}

func GetUserHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getStringParam(r, "id")
		user, err := service.GetUser(r.Context(), userID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				respondError(w, http.StatusNotFound, "user not found")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot load user")
			return
		}
		respondJSON(w, http.StatusOK, user)
	}
}

func DeactivateUserHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := getStringParam(r, "id")
		if err := service.DeactivateUser(r.Context(), userID); err != nil {
			respondError(w, http.StatusInternalServerError, "cannot deactivate user")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func UpdateUserHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserUpdateRequest
		if !parseJSON(w, r, &req) {
			return
		}
		user, err := service.UpdateUser(r.Context(), getStringParam(r, "id"), req)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				respondError(w, http.StatusNotFound, "user not found")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot update user")
			return
		}
		respondJSON(w, http.StatusOK, user)
	}
}

func ListRolesHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roles, err := service.ListRoles(r.Context())
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load roles")
			return
		}
		respondJSON(w, http.StatusOK, roles)
	}
}

func ListRoleFeaturesHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		features, err := service.ListRoleFeatures(r.Context(), getStringParam(r, "id"))
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load role features")
			return
		}
		respondJSON(w, http.StatusOK, features)
	}
}

func ListModulesHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		modules, err := service.ListModules(r.Context())
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load modules")
			return
		}
		respondJSON(w, http.StatusOK, modules)
	}
}

func ListUserSessionsHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessions, err := service.ListUserSessions(r.Context(), getStringParam(r, "id"))
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load sessions")
			return
		}
		respondJSON(w, http.StatusOK, sessions)
	}
}

func RevokeUserSessionHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := service.RevokeUserSession(r.Context(), getStringParam(r, "id"), getStringParam(r, "session_id"))
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				respondError(w, http.StatusNotFound, "session not found")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot revoke session")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func AssignUserRoleHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.AssignRoleRequest
		if !parseJSON(w, r, &req) {
			return
		}
		if req.RoleName == "" {
			respondError(w, http.StatusBadRequest, "role_name is required")
			return
		}
		claims := authClaimsFromContext(r.Context())
		assignedBy := getStringParam(r, "id")
		if claims != nil {
			assignedBy = claims.UserID
		}
		role, err := service.AssignUserRole(r.Context(), getStringParam(r, "id"), req, assignedBy)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot assign role")
			return
		}
		respondJSON(w, http.StatusCreated, role)
	}
}

func RevokeUserRoleHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := service.RevokeUserRole(r.Context(), getStringParam(r, "id"), getStringParam(r, "role_name"))
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				respondError(w, http.StatusNotFound, "role assignment not found")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot revoke role")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func ListScopeOverridesHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		overrides, err := service.ListScopeOverrides(r.Context(), getStringParam(r, "id"))
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load scope overrides")
			return
		}
		respondJSON(w, http.StatusOK, overrides)
	}
}

func CreateScopeOverrideHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.ScopeOverrideCreate
		if !parseJSON(w, r, &req) {
			return
		}
		if req.FeatureCode == "" || req.ScopeType == "" || req.Reason == "" {
			respondError(w, http.StatusBadRequest, "feature_code, scope_type and reason are required")
			return
		}
		claims := authClaimsFromContext(r.Context())
		grantedBy := getStringParam(r, "id")
		if claims != nil {
			grantedBy = claims.UserID
		}
		override, err := service.CreateScopeOverride(r.Context(), getStringParam(r, "id"), req, grantedBy)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot create scope override")
			return
		}
		respondJSON(w, http.StatusCreated, override)
	}
}

func RevokeScopeOverrideHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := service.RevokeScopeOverride(r.Context(), getStringParam(r, "id"), getStringParam(r, "override_id"))
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				respondError(w, http.StatusNotFound, "scope override not found")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot revoke scope override")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func LoginAuditReportHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit := parseIntWithDefault(q.Get("limit"), 50)
		if limit < 1 || limit > 200 {
			limit = 50
		}
		entries, next, err := service.ListLoginAudit(r.Context(), limit, q.Get("cursor"), q.Get("user_id"), q.Get("email"), q.Get("outcome"), q.Get("from"), q.Get("to"))
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot load login audit")
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{"data": entries, "pagination": map[string]any{"next_cursor": next, "limit": limit}})
	}
}

func RequestPasswordResetHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.PasswordResetRequest
		if !parseJSON(w, r, &req) {
			return
		}
		if req.Email == "" {
			respondError(w, http.StatusBadRequest, "email is required")
			return
		}
		token, err := service.RequestPasswordReset(r.Context(), req.Email)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "cannot request password reset")
			return
		}
		respondJSON(w, http.StatusAccepted, map[string]any{
			"message":     "Si el correo existe, se genero una solicitud de recuperacion.",
			"reset_token": token,
		})
	}
}

func ConfirmPasswordResetHandler(service *application.IAMService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.PasswordResetConfirm
		if !parseJSON(w, r, &req) {
			return
		}
		password := req.NewPassword
		if password == "" {
			password = req.Password
		}
		if req.Token == "" || password == "" {
			respondError(w, http.StatusBadRequest, "token and password are required")
			return
		}
		if err := service.ConfirmPasswordReset(r.Context(), req.Token, password); err != nil {
			if errors.Is(err, application.ErrInvalidRefreshToken) {
				respondError(w, http.StatusBadRequest, "invalid token")
				return
			}
			if errors.Is(err, application.ErrPasswordResetExpired) {
				respondError(w, http.StatusBadRequest, "token expired or used")
				return
			}
			respondError(w, http.StatusInternalServerError, "cannot reset password")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func parseIntWithDefault(value string, defaultValue int) int {
	if value == "" {
		return defaultValue
	}
	v, err := strconv.Atoi(value)
	if err != nil {
		return defaultValue
	}
	return v
}
