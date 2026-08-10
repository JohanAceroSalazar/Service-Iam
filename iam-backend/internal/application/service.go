package application

import (
	"context"
	"errors"
	"time"

	"iam-backend/internal/config"
	"iam-backend/internal/domain"
	"iam-backend/internal/infrastructure/security"
)

type IAMService struct {
	cfg               *config.Config
	userRepo          domain.UserRepository
	roleRepo          domain.RoleRepository
	moduleRepo        domain.ModuleRepository
	sessionRepo       domain.SessionRepository
	passwordResetRepo domain.PasswordResetRepository
	scopeRepo         domain.ScopeOverrideRepository
	auditRepo         domain.AuditRepository
}

var (
	ErrInvalidCredentials   = errors.New("invalid credentials")
	ErrUserDisabled         = errors.New("user disabled")
	ErrInvalidRefreshToken  = errors.New("invalid refresh token")
	ErrPasswordResetExpired = errors.New("password reset token expired or used")
	ErrAlreadyExists        = errors.New("resource already exists")
)

func NewIAMService(cfg *config.Config, userRepo domain.UserRepository, roleRepo domain.RoleRepository, moduleRepo domain.ModuleRepository, sessionRepo domain.SessionRepository, passwordResetRepo domain.PasswordResetRepository, scopeRepo domain.ScopeOverrideRepository, auditRepo domain.AuditRepository) *IAMService {
	return &IAMService{
		cfg:               cfg,
		userRepo:          userRepo,
		roleRepo:          roleRepo,
		moduleRepo:        moduleRepo,
		sessionRepo:       sessionRepo,
		passwordResetRepo: passwordResetRepo,
		scopeRepo:         scopeRepo,
		auditRepo:         auditRepo,
	}
}

func (s *IAMService) Login(ctx context.Context, email, password, deviceHint, ipAddress string) (*domain.TokenResponse, error) {
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		_ = s.auditRepo.SaveLoginAudit(ctx, nil, email, "USER_NOT_FOUND", ipAddress, deviceHint)
		return nil, ErrInvalidCredentials
	}
	if !security.VerifyPassword(user.PasswordHash, password) {
		_ = s.auditRepo.SaveLoginAudit(ctx, &user.ID, email, "INVALID_PASSWORD", ipAddress, deviceHint)
		return nil, ErrInvalidCredentials
	}
	if !user.IsActive {
		_ = s.auditRepo.SaveLoginAudit(ctx, &user.ID, email, "ACCOUNT_LOCKED", ipAddress, deviceHint)
		return nil, ErrUserDisabled
	}

	roles, err := s.roleRepo.FindRolesByUserID(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	features, err := s.roleRepo.FindFeatureCodesByUserID(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	modules, err := s.roleRepo.FindModuleCodesByUserID(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	accessToken, err := security.CreateAccessToken(s.cfg.JWTSecret, user, roles, features)
	if err != nil {
		return nil, err
	}

	refreshToken, err := security.CreateRandomToken(48)
	if err != nil {
		return nil, err
	}

	hash := security.CreateRefreshTokenHash(refreshToken)
	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	if err := s.sessionRepo.SaveRefreshToken(ctx, user.ID, hash, deviceHint, ipAddress, expiresAt); err != nil {
		return nil, err
	}

	_ = s.auditRepo.SaveLoginAudit(ctx, &user.ID, email, "SUCCESS", ipAddress, deviceHint)
	return &domain.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(security.AccessTokenExpiry.Seconds()),
		User: domain.MeResponse{
			ID:        user.ID,
			Email:     user.Email,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			FullName:  user.FullName,
			ActorType: user.ActorType,
			ActorID:   user.ActorID,
			Roles:     rolesToAssigned(roles),
			Features:  features,
			Modules:   modules,
		},
	}, nil
}

func (s *IAMService) Refresh(ctx context.Context, refreshToken string) (*domain.TokenResponse, error) {
	hash := security.CreateRefreshTokenHash(refreshToken)
	refresh, err := s.sessionRepo.FindRefreshToken(ctx, hash)
	if err != nil {
		return nil, ErrInvalidRefreshToken
	}
	if refresh.IsRevoked || time.Now().After(refresh.ExpiresAt) {
		return nil, ErrInvalidRefreshToken
	}

	user, err := s.userRepo.FindByID(ctx, refresh.UserID)
	if err != nil {
		return nil, ErrInvalidRefreshToken
	}

	roles, err := s.roleRepo.FindRolesByUserID(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	features, err := s.roleRepo.FindFeatureCodesByUserID(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	modules, err := s.roleRepo.FindModuleCodesByUserID(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	accessToken, err := security.CreateAccessToken(s.cfg.JWTSecret, user, roles, features)
	if err != nil {
		return nil, err
	}

	return &domain.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(security.AccessTokenExpiry.Seconds()),
		User: domain.MeResponse{
			ID:        user.ID,
			Email:     user.Email,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			FullName:  user.FullName,
			ActorType: user.ActorType,
			ActorID:   user.ActorID,
			Roles:     rolesToAssigned(roles),
			Features:  features,
			Modules:   modules,
		},
	}, nil
}

func (s *IAMService) Logout(ctx context.Context, userID string) error {
	return s.sessionRepo.RevokeTokens(ctx, userID)
}

func (s *IAMService) Me(ctx context.Context, userID string) (*domain.MeResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	roles, err := s.roleRepo.FindAssignedRolesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	features, err := s.roleRepo.FindFeatureCodesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	modules, err := s.roleRepo.FindModuleCodesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &domain.MeResponse{
		ID:        user.ID,
		Email:     user.Email,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		FullName:  user.FullName,
		ActorType: user.ActorType,
		ActorID:   user.ActorID,
		Roles:     roles,
		Features:  features,
		Modules:   modules,
	}, nil
}

func (s *IAMService) ListUsers(ctx context.Context, limit, offset int, role string, active *bool, trainingCenterID string) ([]domain.User, int, error) {
	return s.userRepo.ListUsers(ctx, limit, offset, role, active, trainingCenterID)
}

func (s *IAMService) CreateUser(ctx context.Context, req domain.UserCreateRequest) (*domain.UserCreateResponse, error) {
	exists, err := s.userRepo.ExistsByEmail(ctx, req.Email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrAlreadyExists
	}

	tempPassword, err := security.CreateRandomToken(10)
	if err != nil {
		return nil, err
	}
	hash, err := security.HashPassword(tempPassword)
	if err != nil {
		return nil, err
	}

	user := &domain.User{
		Email:        req.Email,
		PasswordHash: hash,
		FirstName:    req.FirstName,
		LastName:     req.LastName,
		ActorType:    req.ActorType,
		ActorID:      req.ActorID,
		IsActive:     true,
	}

	userID, err := s.userRepo.CreateUser(ctx, user)
	if err != nil {
		return nil, err
	}

	if req.InitialRole != "" {
		_, _ = s.userRepo.AssignRole(ctx, userID, req.InitialRole, userID, req.TrainingCenterID, nil)
	}
	for _, roleID := range req.RoleIDs {
		_, _ = s.userRepo.AssignRole(ctx, userID, roleID, userID, req.TrainingCenterID, nil)
	}

	return &domain.UserCreateResponse{
		ID:                userID,
		Email:             req.Email,
		TemporaryPassword: tempPassword,
	}, nil
}

func (s *IAMService) GetUser(ctx context.Context, id string) (*domain.User, error) {
	return s.userRepo.FindByID(ctx, id)
}

func (s *IAMService) UpdateUser(ctx context.Context, id string, req domain.UserUpdateRequest) (*domain.User, error) {
	return s.userRepo.UpdateUser(ctx, id, req)
}

func (s *IAMService) DeactivateUser(ctx context.Context, userID string) error {
	if err := s.userRepo.DeactivateUser(ctx, userID); err != nil {
		return err
	}
	return s.sessionRepo.RevokeTokens(ctx, userID)
}

func (s *IAMService) ListRoles(ctx context.Context) ([]domain.Role, error) {
	return s.roleRepo.ListRoles(ctx)
}

func (s *IAMService) ListModules(ctx context.Context) ([]domain.Module, error) {
	return s.moduleRepo.ListModules(ctx)
}

func (s *IAMService) AssignUserRole(ctx context.Context, userID string, req domain.AssignRoleRequest, assignedBy string) (*domain.UserRole, error) {
	return s.userRepo.AssignRole(ctx, userID, req.RoleName, assignedBy, req.TrainingCenterID, req.ExpiresAt)
}

func (s *IAMService) RevokeUserRole(ctx context.Context, userID, roleName string) error {
	return s.userRepo.RevokeRole(ctx, userID, roleName)
}

func (s *IAMService) ListRoleFeatures(ctx context.Context, roleID string) ([]domain.RoleFeature, error) {
	return s.roleRepo.ListRoleFeatures(ctx, roleID)
}

func (s *IAMService) ListUserSessions(ctx context.Context, userID string) ([]domain.RefreshToken, error) {
	return s.sessionRepo.ListUserSessions(ctx, userID)
}

func (s *IAMService) RevokeUserSession(ctx context.Context, userID, sessionID string) error {
	return s.sessionRepo.RevokeSession(ctx, userID, sessionID)
}

func (s *IAMService) ListScopeOverrides(ctx context.Context, userID string) ([]domain.ScopeOverride, error) {
	return s.scopeRepo.ListScopeOverrides(ctx, userID)
}

func (s *IAMService) CreateScopeOverride(ctx context.Context, userID string, req domain.ScopeOverrideCreate, grantedBy string) (*domain.ScopeOverride, error) {
	return s.scopeRepo.CreateScopeOverride(ctx, userID, req, grantedBy)
}

func (s *IAMService) RevokeScopeOverride(ctx context.Context, userID, overrideID string) error {
	return s.scopeRepo.RevokeScopeOverride(ctx, userID, overrideID)
}

func (s *IAMService) ListLoginAudit(ctx context.Context, limit int, cursor, userID, email, outcome, from, to string) ([]domain.LoginAuditEntry, string, error) {
	return s.auditRepo.ListLoginAudit(ctx, limit, cursor, userID, email, outcome, from, to)
}

func (s *IAMService) RequestPasswordReset(ctx context.Context, email string) (string, error) {
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return "", nil
	}

	token, err := security.CreateRandomToken(48)
	if err != nil {
		return "", err
	}

	hash := security.CreateRefreshTokenHash(token)
	expiresAt := time.Now().Add(1 * time.Hour)
	return token, s.passwordResetRepo.SavePasswordResetRequest(ctx, user.ID, hash, expiresAt, "")
}

func (s *IAMService) ConfirmPasswordReset(ctx context.Context, resetToken, password string) error {
	hash := security.CreateRefreshTokenHash(resetToken)
	request, err := s.passwordResetRepo.FindPasswordResetRequestByTokenHash(ctx, hash)
	if err != nil {
		return ErrInvalidRefreshToken
	}
	if request.IsUsed || time.Now().After(request.ExpiresAt) {
		return ErrPasswordResetExpired
	}

	hashed, err := security.HashPassword(password)
	if err != nil {
		return err
	}

	if err := s.userRepo.UpdatePassword(ctx, request.UserID, hashed); err != nil {
		return err
	}
	return s.passwordResetRepo.MarkPasswordResetUsed(ctx, hash)
}

func rolesToAssigned(roles []domain.Role) []domain.AssignedRole {
	assigned := make([]domain.AssignedRole, 0, len(roles))
	for _, role := range roles {
		assigned = append(assigned, domain.AssignedRole{ID: role.ID, Name: role.Name})
	}
	return assigned
}
