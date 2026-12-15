package service_test

import (
	"strings"
	"testing"

	"github.com/gofeatureflag/flag-management-system/server/management/internal/testutil"
	"github.com/gofeatureflag/flag-management-system/server/management/model"
	"github.com/gofeatureflag/flag-management-system/server/management/repository"
	"github.com/gofeatureflag/flag-management-system/server/management/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceAccountService(t *testing.T) {
	db := testutil.StartPostgres(t)
	svc := service.NewServiceAccountService(repository.NewServiceAccountRepo(db), repository.NewAuditRepo(db))
	ctx := t.Context()
	acme := testutil.SeedCompany(t, db, "Acme")
	other := testutil.SeedCompany(t, db, "Other")
	admin := testutil.SeedUser(t, db, "admin@acme.com", "Admin", false)

	_, err := svc.Create(ctx, admin.ID, acme.ID, &model.CreateServiceAccountRequest{Name: "  "})
	assert.Equal(t, []string{"name"}, validationFields(t, err))

	sa, err := svc.Create(ctx, admin.ID, acme.ID, &model.CreateServiceAccountRequest{Name: " KGX Scheduler! "})
	require.NoError(t, err)
	assert.Equal(t, "KGX Scheduler!", sa.Name)
	assert.Regexp(t, `^kgx-scheduler-[0-9a-f]{8}@service-accounts\.invalid$`, sa.Email)
	assert.Equal(t, 1, auditCount(t, db, model.AuditActionCreate, model.AuditTargetServiceAccount))

	tokenTests := []struct {
		name       string
		company    string
		req        model.CreateServiceAccountTokenRequest
		wantFields []string
		wantErr    error
	}{
		{"label required", acme.ID, model.CreateServiceAccountTokenRequest{}, []string{"label"}, nil},
		{"negative expiry", acme.ID, model.CreateServiceAccountTokenRequest{Label: "x", ExpiresInDays: -1},
			[]string{"expiresInDays"}, nil},
		{"expiry over a year", acme.ID, model.CreateServiceAccountTokenRequest{Label: "x", ExpiresInDays: 366},
			[]string{"expiresInDays"}, nil},
		{"other company's account", other.ID, model.CreateServiceAccountTokenRequest{Label: "x"}, nil, service.ErrNotFound},
	}
	for _, tt := range tokenTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.CreateToken(ctx, admin.ID, tt.company, sa.ID, &tt.req)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			assert.Equal(t, tt.wantFields, validationFields(t, err))
		})
	}

	tok, err := svc.CreateToken(ctx, admin.ID, acme.ID, sa.ID,
		&model.CreateServiceAccountTokenRequest{Label: "prod", ExpiresInDays: 30})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(tok.Token, model.ServiceAccountTokenPrefix))
	assert.Equal(t, tok.Token[len(tok.Token)-5:], tok.TokenEnd)
	require.NotNil(t, tok.ExpiresAt)
	assertLastAudit(t, db, model.AuditTargetServiceAccountToken, tok.ID, "",
		`{"label":"prod","serviceAccountId":"`+sa.ID+`"}`)

	claims, err := svc.Authenticate(ctx, tok.Token)
	require.NoError(t, err)
	assert.Equal(t, sa.ID, claims.UserID)

	_, err = db.Pool.Exec(ctx, `UPDATE service_account_tokens SET expires_at = NOW() - INTERVAL '1 second'`)
	require.NoError(t, err)
	_, err = svc.Authenticate(ctx, tok.Token)
	assert.ErrorIs(t, err, service.ErrUnauthenticated, "expired")

	list, err := svc.ListTokens(ctx, acme.ID, sa.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Empty(t, list[0].Token)
	list, err = svc.ListTokens(ctx, other.ID, sa.ID)
	require.NoError(t, err)
	assert.Empty(t, list, "scoped to the company")

	assert.ErrorIs(t, svc.DeleteToken(ctx, admin.ID, other.ID, sa.ID, tok.ID), service.ErrNotFound)
	require.NoError(t, svc.DeleteToken(ctx, admin.ID, acme.ID, sa.ID, tok.ID))
	assert.ErrorIs(t, svc.DeleteToken(ctx, admin.ID, acme.ID, sa.ID, tok.ID), service.ErrNotFound)

	assert.ErrorIs(t, svc.Delete(ctx, admin.ID, other.ID, sa.ID), service.ErrNotFound)
	assert.ErrorIs(t, svc.Delete(ctx, admin.ID, acme.ID, admin.ID), service.ErrNotFound, "a person is no service account")
	require.NoError(t, svc.Delete(ctx, admin.ID, acme.ID, sa.ID))
	accounts, err := svc.List(ctx, acme.ID)
	require.NoError(t, err)
	assert.Empty(t, accounts)
}

func FuzzServiceAccountAuthenticate(f *testing.F) {
	for _, seed := range []string{"", "goff_sat_", "goff_sat_abc", "goff_rp_abc", "Bearer goff_sat_x"} {
		f.Add(seed)
	}
	svc := service.NewServiceAccountService(nil, nil)
	f.Fuzz(func(t *testing.T, token string) {
		if service.IsServiceAccountToken(token) {
			t.Skip("a well-prefixed token needs the DB")
		}
		_, err := svc.Authenticate(t.Context(), token)
		assert.ErrorIs(t, err, service.ErrUnauthenticated)
	})
}
