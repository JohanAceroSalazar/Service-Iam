package domain

import (
	"context"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var ErrNotFound = errors.New("not found")

type User struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"`
	FirstName    string     `json:"first_name"`
	LastName     string     `json:"last_name"`
	FullName     string     `json:"full_name"`
	ActorType    string     `json:"actor_type"`
	ActorID      *string    `json:"actor_id"`
	IsActive     bool       `json:"is_active"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Role struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	DisplayName  string    `json:"display_name"`
	Description  *string   `json:"description"`
	IsSystemRole bool      `json:"is_system_role"`
	CreatedAt    time.Time `json:"created_at"`
}

type Module struct {
	ID           string         `json:"-"`
	Code         string         `json:"code"`
	Name         string         `json:"name"`
	Description  *string        `json:"description"`
	DisplayOrder int            `json:"display_order"`
	IconKey      *string        `json:"icon_key"`
	Features     []FeatureBrief `json:"features"`
}

type FeatureBrief struct {
	ID          string `json:"-"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	ActionLevel string `json:"action_level"`
}

type RoleFeature struct {
	FeatureCode string `json:"feature_code"`
	FeatureName string `json:"feature_name"`
	ActionLevel string `json:"action_level"`
	ScopeType   string `json:"scope_type"`
}

type RefreshToken struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	DeviceHint *string    `json:"device_hint"`
	IPAddress  *string    `json:"ip_address"`
	ExpiresAt  time.Time  `json:"expires_at"`
	IsRevoked  bool       `json:"is_revoked"`
	RevokedAt  *time.Time `json:"revoked_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type PasswordResetRequestEntity struct {
	UserID    string    `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
	IsUsed    bool      `json:"is_used"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type TokenResponse struct {
	AccessToken  string     `json:"access_token"`
	RefreshToken string     `json:"refresh_token"`
	TokenType    string     `json:"token_type"`
	ExpiresIn    int64      `json:"expires_in"`
	User         MeResponse `json:"user"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type MeResponse struct {
	ID        string         `json:"id"`
	Email     string         `json:"email"`
	FirstName string         `json:"first_name,omitempty"`
	LastName  string         `json:"last_name,omitempty"`
	FullName  string         `json:"full_name"`
	ActorType string         `json:"actor_type"`
	ActorID   *string        `json:"actor_id"`
	Roles     []AssignedRole `json:"roles"`
	Features  []string       `json:"features"`
	Modules   []string       `json:"modules,omitempty"`
}

type UserCreateRequest struct {
	Email            string   `json:"email"`
	FirstName        string   `json:"first_name"`
	LastName         string   `json:"last_name"`
	ActorType        string   `json:"actor_type"`
	ActorID          *string  `json:"actor_id"`
	InitialRole      string   `json:"initial_role"`
	TrainingCenterID *string  `json:"training_center_id"`
	RoleIDs          []string `json:"role_ids"`
}

type UserUpdateRequest struct {
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	ActorType *string `json:"actor_type"`
	ActorID   *string `json:"actor_id"`
	IsActive  *bool   `json:"is_active"`
}

type UserCreateResponse struct {
	ID                string `json:"id"`
	Email             string `json:"email"`
	TemporaryPassword string `json:"temporary_password"`
}

type PasswordResetRequest struct {
	Email string `json:"email"`
}

type PasswordResetConfirm struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
	Password    string `json:"password"`
}

type AuthClaims struct {
	UserID   string   `json:"sub"`
	Email    string   `json:"email"`
	Features []string `json:"features"`
	Roles    []string `json:"roles"`
	jwt.RegisteredClaims
}

type AssignedRole struct {
	ID               string     `json:"id,omitempty"`
	Name             string     `json:"name"`
	TrainingCenterID *string    `json:"training_center_id"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
}

type AssignRoleRequest struct {
	RoleName         string     `json:"role_name"`
	TrainingCenterID *string    `json:"training_center_id"`
	ExpiresAt        *time.Time `json:"expires_at"`
}

type UserRole struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	RoleID           string     `json:"role_id"`
	RoleName         string     `json:"role_name"`
	TrainingCenterID *string    `json:"training_center_id"`
	AssignedBy       string     `json:"assigned_by"`
	AssignedAt       time.Time  `json:"assigned_at"`
	ExpiresAt        *time.Time `json:"expires_at"`
}

type ScopeOverride struct {
	ID          string     `json:"id"`
	FeatureCode string     `json:"feature_code"`
	ScopeType   string     `json:"scope_type"`
	IsAllowed   bool       `json:"is_allowed"`
	Reason      string     `json:"reason"`
	GrantedBy   string     `json:"granted_by"`
	ExpiresAt   *time.Time `json:"expires_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type ScopeOverrideCreate struct {
	FeatureCode string     `json:"feature_code"`
	ScopeType   string     `json:"scope_type"`
	IsAllowed   bool       `json:"is_allowed"`
	Reason      string     `json:"reason"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type LoginAuditEntry struct {
	ID             string    `json:"id"`
	UserID         *string   `json:"user_id"`
	EmailAttempted string    `json:"email_attempted"`
	Outcome        string    `json:"outcome"`
	IPAddress      *string   `json:"ip_address"`
	UserAgent      *string   `json:"user_agent"`
	AttemptedAt    time.Time `json:"attempted_at"`
}

// Repository interfaces for DDD application services

type UserRepository interface {
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindByID(ctx context.Context, id string) (*User, error)
	ExistsByEmail(ctx context.Context, email string) (bool, error)
	CreateUser(ctx context.Context, user *User) (string, error)
	UpdateUser(ctx context.Context, userID string, req UserUpdateRequest) (*User, error)
	UpdatePassword(ctx context.Context, userID, passwordHash string) error
	AssignRole(ctx context.Context, userID, roleName, assignedBy string, trainingCenterID *string, expiresAt *time.Time) (*UserRole, error)
	RevokeRole(ctx context.Context, userID, roleName string) error
	DeactivateUser(ctx context.Context, userID string) error
	ListUsers(ctx context.Context, limit, offset int, role string, active *bool, trainingCenterID string) ([]User, int, error)
}

type RoleRepository interface {
	FindRoleByName(ctx context.Context, name string) (*Role, error)
	FindRolesByUserID(ctx context.Context, userID string) ([]Role, error)
	FindAssignedRolesByUserID(ctx context.Context, userID string) ([]AssignedRole, error)
	FindFeatureCodesByUserID(ctx context.Context, userID string) ([]string, error)
	FindModuleCodesByUserID(ctx context.Context, userID string) ([]string, error)
	ListRoles(ctx context.Context) ([]Role, error)
	ListRoleFeatures(ctx context.Context, roleID string) ([]RoleFeature, error)
}

type ModuleRepository interface {
	ListModules(ctx context.Context) ([]Module, error)
}

type SessionRepository interface {
	SaveRefreshToken(ctx context.Context, userID, tokenHash, deviceHint, ipAddress string, expiresAt time.Time) error
	FindRefreshToken(ctx context.Context, tokenHash string) (*RefreshToken, error)
	RevokeTokens(ctx context.Context, userID string) error
	ListUserSessions(ctx context.Context, userID string) ([]RefreshToken, error)
	RevokeSession(ctx context.Context, userID, sessionID string) error
}

type PasswordResetRepository interface {
	SavePasswordResetRequest(ctx context.Context, userID, tokenHash string, expiresAt time.Time, ipAddress string) error
	FindPasswordResetRequestByTokenHash(ctx context.Context, tokenHash string) (*PasswordResetRequestEntity, error)
	MarkPasswordResetUsed(ctx context.Context, tokenHash string) error
}

type ScopeOverrideRepository interface {
	ListScopeOverrides(ctx context.Context, userID string) ([]ScopeOverride, error)
	CreateScopeOverride(ctx context.Context, userID string, req ScopeOverrideCreate, grantedBy string) (*ScopeOverride, error)
	RevokeScopeOverride(ctx context.Context, userID, overrideID string) error
}

type AuditRepository interface {
	SaveLoginAudit(ctx context.Context, userID *string, email, outcome, ipAddress, userAgent string) error
	ListLoginAudit(ctx context.Context, limit int, cursor, userID, email, outcome, from, to string) ([]LoginAuditEntry, string, error)
}
