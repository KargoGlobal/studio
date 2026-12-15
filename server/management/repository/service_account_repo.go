package repository

import (
	"context"
	"time"

	"github.com/gofeatureflag/flag-management-system/server/management/model"
	"github.com/jackc/pgx/v5"
)

type ServiceAccountRepo struct{ db *DB }

func NewServiceAccountRepo(db *DB) *ServiceAccountRepo { return &ServiceAccountRepo{db: db} }

const serviceAccountCols = `id, company_id, name, email, created_at`

// issuedCols are a service_account_tokens row (aliased t) without its hash.
const issuedCols = `t.id, t.user_id, t.label, t.token_end, t.created_by, t.created_at, t.expires_at`

// Create adds a service account to the company as a plain member.
func (r *ServiceAccountRepo) Create(ctx context.Context, companyID, name, email string) (*model.ServiceAccount, error) {
	rows, err := r.db.Pool.Query(ctx, `
		INSERT INTO users (email, name, is_service_account, company_id, company_role)
		VALUES ($3, $2, TRUE, $1, 'member')
		RETURNING `+serviceAccountCols, companyID, name, email)
	if err != nil {
		return nil, err
	}
	return collectOne[model.ServiceAccount](rows)
}

func (r *ServiceAccountRepo) List(ctx context.Context, companyID string) ([]model.ServiceAccount, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+serviceAccountCols+` FROM users
		WHERE company_id = $1 AND is_service_account ORDER BY name, created_at`, companyID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[model.ServiceAccount])
}

// Delete removes a service account of the company; its tokens and team
// memberships go with it.
func (r *ServiceAccountRepo) Delete(ctx context.Context, companyID, id string) (*model.ServiceAccount, error) {
	rows, err := r.db.Pool.Query(ctx, `DELETE FROM users
		WHERE id = $2 AND company_id = $1 AND is_service_account
		RETURNING `+serviceAccountCols, companyID, id)
	if err != nil {
		return nil, err
	}
	return collectOne[model.ServiceAccount](rows)
}

// CreateToken stores a token's hash for a service account of the company;
// ErrNotFound when the account is not one.
func (r *ServiceAccountRepo) CreateToken(
	ctx context.Context, companyID, accountID, label string, hash []byte, end, createdBy string, expiresAt *time.Time,
) (*model.ServiceAccountToken, error) {
	rows, err := r.db.Pool.Query(ctx, `
		INSERT INTO service_account_tokens AS t (user_id, label, token_hash, token_end, created_by, expires_at)
		SELECT id, $3, $4, $5, $6, $7 FROM users
		WHERE id = $2 AND company_id = $1 AND is_service_account
		RETURNING `+issuedCols, companyID, accountID, label, hash, end, createdBy, expiresAt)
	if err != nil {
		return nil, err
	}
	return collectOne[model.ServiceAccountToken](rows)
}

// ListTokens lists the tokens of a service account of the company, expired
// ones included so admins can see what to clean up.
func (r *ServiceAccountRepo) ListTokens(
	ctx context.Context, companyID, accountID string,
) ([]model.ServiceAccountToken, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+issuedCols+`
		FROM service_account_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.user_id = $2 AND u.company_id = $1 AND u.is_service_account
		ORDER BY t.created_at DESC`, companyID, accountID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[model.ServiceAccountToken])
}

func (r *ServiceAccountRepo) DeleteToken(
	ctx context.Context, companyID, accountID, tokenID string,
) (*model.ServiceAccountToken, error) {
	rows, err := r.db.Pool.Query(ctx, `DELETE FROM service_account_tokens t USING users u
		WHERE t.id = $3 AND t.user_id = $2 AND u.id = t.user_id AND u.company_id = $1 AND u.is_service_account
		RETURNING `+issuedCols,
		companyID, accountID, tokenID)
	if err != nil {
		return nil, err
	}
	return collectOne[model.ServiceAccountToken](rows)
}

// UserByTokenHash returns the service account holding an unexpired token
// with this hash, or ErrNotFound.
func (r *ServiceAccountRepo) UserByTokenHash(ctx context.Context, hash []byte) (*model.User, error) {
	return NewUserRepo(r.db).scanOne(ctx, `SELECT `+userCols+` FROM users
		WHERE is_service_account AND id = (SELECT user_id FROM service_account_tokens
			WHERE token_hash = $1 AND (expires_at IS NULL OR expires_at > NOW()))`, hash)
}

// collectOne returns the only row as T, or ErrNotFound when there is none.
func collectOne[T any](rows pgx.Rows) (*T, error) {
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[T])
	if isNoRows(err) {
		return nil, ErrNotFound
	}
	return v, err
}
