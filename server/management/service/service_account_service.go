package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gofeatureflag/flag-management-system/server/management/model"
	"github.com/gofeatureflag/flag-management-system/server/management/repository"
)

// ServiceAccountService manages service accounts and their tokens, and
// authenticates the tokens. Every method is scoped to a company: an account of
// another company is not found.
type ServiceAccountService struct {
	repo  *repository.ServiceAccountRepo
	audit *repository.AuditRepo
}

func NewServiceAccountService(repo *repository.ServiceAccountRepo, audit *repository.AuditRepo) *ServiceAccountService {
	return &ServiceAccountService{repo: repo, audit: audit}
}

var notEmailSafe = regexp.MustCompile(`[^a-z0-9]+`)

// serviceAccountEmail derives a unique placeholder email from the name: the
// email is what team member routes and audit entries identify a member by.
func serviceAccountEmail(name string) string {
	slug := strings.Trim(notEmailSafe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(slug) > 40 {
		slug = strings.TrimRight(slug[:40], "-")
	}
	if slug == "" {
		slug = "sa"
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return slug + "-" + hex.EncodeToString(b) + "@" + model.ServiceAccountEmailDomain
}

func (s *ServiceAccountService) Create(
	ctx context.Context, actorID, companyID string, req *model.CreateServiceAccountRequest,
) (*model.ServiceAccount, error) {
	if err := validateName(&req.Name, "name"); err != nil {
		return nil, err
	}
	sa, err := s.repo.Create(ctx, companyID, req.Name, serviceAccountEmail(req.Name))
	if err != nil {
		return nil, writeError(err)
	}
	_ = s.audit.Record(ctx, nil, repository.AuditInput{
		ActorUserID: &actorID, CompanyID: &companyID,
		Action: model.AuditActionCreate, TargetType: model.AuditTargetServiceAccount, TargetID: sa.ID, After: sa,
	})
	return sa, nil
}

func (s *ServiceAccountService) List(ctx context.Context, companyID string) ([]model.ServiceAccount, error) {
	return s.repo.List(ctx, companyID)
}

func (s *ServiceAccountService) Delete(ctx context.Context, actorID, companyID, id string) error {
	sa, err := s.repo.Delete(ctx, companyID, id)
	if err != nil {
		return writeError(err)
	}
	_ = s.audit.Record(ctx, nil, repository.AuditInput{
		ActorUserID: &actorID, CompanyID: &companyID,
		Action: model.AuditActionDelete, TargetType: model.AuditTargetServiceAccount, TargetID: sa.ID, Before: sa,
	})
	return nil
}

// tokenEndLen is how much of a token is kept in clear, as for relay proxy secrets.
const tokenEndLen = 5

// CreateToken mints a token for the service account. The returned Token is
// the only time it is readable: only its hash is stored.
func (s *ServiceAccountService) CreateToken(
	ctx context.Context, actorID, companyID, accountID string, req *model.CreateServiceAccountTokenRequest,
) (*model.ServiceAccountToken, error) {
	errs := validateName(&req.Label, "label")
	if req.ExpiresInDays < 0 || req.ExpiresInDays > model.MaxServiceAccountTokenDays {
		errs = append(errs, model.ValidationError{Field: "expiresInDays",
			Message: fmt.Sprintf("expiresInDays must be between 0 and %d", model.MaxServiceAccountTokenDays)})
	}
	if err := errs.Err(); err != nil {
		return nil, err
	}
	var expiresAt *time.Time
	if req.ExpiresInDays > 0 {
		t := time.Now().AddDate(0, 0, req.ExpiresInDays)
		expiresAt = &t
	}
	token := newSecret(model.ServiceAccountTokenPrefix)
	hash := sha256.Sum256([]byte(token))
	t, err := s.repo.CreateToken(ctx, companyID, accountID, req.Label, hash[:],
		token[len(token)-tokenEndLen:], actorID, expiresAt)
	if err != nil {
		return nil, writeError(err)
	}
	s.auditToken(ctx, actorID, companyID, model.AuditActionCreate, t)
	t.Token = token
	return t, nil
}

func (s *ServiceAccountService) ListTokens(
	ctx context.Context, companyID, accountID string,
) ([]model.ServiceAccountToken, error) {
	return s.repo.ListTokens(ctx, companyID, accountID)
}

// DeleteToken revokes a token at once: the next request with it is a 401.
func (s *ServiceAccountService) DeleteToken(ctx context.Context, actorID, companyID, accountID, tokenID string) error {
	t, err := s.repo.DeleteToken(ctx, companyID, accountID, tokenID)
	if err != nil {
		return writeError(err)
	}
	s.auditToken(ctx, actorID, companyID, model.AuditActionDelete, t)
	return nil
}

// auditToken records a token event with its label; the token itself is a
// secret and never logged.
func (s *ServiceAccountService) auditToken(
	ctx context.Context, actorID, companyID string, action model.AuditAction, t *model.ServiceAccountToken,
) {
	in := repository.AuditInput{
		ActorUserID: &actorID, CompanyID: &companyID,
		Action: action, TargetType: model.AuditTargetServiceAccountToken, TargetID: t.ID,
	}
	snapshot := map[string]string{"label": t.Label, "serviceAccountId": t.ServiceAccountID}
	if action == model.AuditActionDelete {
		in.Before = snapshot
	} else {
		in.After = snapshot
	}
	_ = s.audit.Record(ctx, nil, in)
}

// IsServiceAccountToken reports whether a bearer credential is meant for
// Authenticate, so callers can tell it from other secrets.
func IsServiceAccountToken(token string) bool {
	return strings.HasPrefix(token, model.ServiceAccountTokenPrefix)
}

// Authenticate resolves an unexpired token to its service account as session
// claims, so every RBAC gate treats it like a user. A service account is never
// a super admin.
func (s *ServiceAccountService) Authenticate(ctx context.Context, token string) (*Claims, error) {
	if !IsServiceAccountToken(token) {
		return nil, fmt.Errorf("%w: not a service account token", ErrUnauthenticated)
	}
	hash := sha256.Sum256([]byte(token))
	u, err := s.repo.UserByTokenHash(ctx, hash[:])
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("%w: unknown or expired token", ErrUnauthenticated)
	}
	if err != nil {
		return nil, err
	}
	return &Claims{UserID: u.ID, Email: u.Email, Name: u.Name}, nil
}
