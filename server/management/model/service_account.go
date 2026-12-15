package model

import "time"

// ServiceAccount is a company member for machines: it never logs in and calls
// the API with its tokens ("Authorization: Bearer goff_sat_…"). It is always a
// plain company member and joins teams through the team members routes, by Email.
type ServiceAccount struct {
	ID        string    `db:"id" json:"id"`
	CompanyID string    `db:"company_id" json:"companyId"`
	Name      string    `db:"name" json:"name"`
	Email     string    `db:"email" json:"email" example:"kgx-3f9a1c2b@service-accounts.invalid"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
}

// ServiceAccountEmailDomain is reserved (RFC 2606), so no identity provider
// can log a person in as a service account.
const ServiceAccountEmailDomain = "service-accounts.invalid"

type CreateServiceAccountRequest struct {
	Name string `json:"name" validate:"required" example:"kgx"`
}

// ServiceAccountTokenPrefix starts every service account token.
const ServiceAccountTokenPrefix = "goff_sat_"

// MaxServiceAccountTokenDays caps how long a token can live when it expires.
const MaxServiceAccountTokenDays = 365

// ServiceAccountToken is a token of a service account. Only its hash is
// stored: Token is set once, in the response that creates it.
type ServiceAccountToken struct {
	ID               string     `db:"id" json:"id"`
	ServiceAccountID string     `db:"user_id" json:"serviceAccountId"`
	Label            string     `db:"label" json:"label"`
	Token            string     `db:"-" json:"token,omitempty" example:"goff_sat_4f9c…"`
	TokenEnd         string     `db:"token_end" json:"tokenEnd" example:"9c2b7"`
	CreatedBy        *string    `db:"created_by" json:"createdBy,omitempty"`
	CreatedAt        time.Time  `db:"created_at" json:"createdAt"`
	ExpiresAt        *time.Time `db:"expires_at" json:"expiresAt,omitempty"`
}

type CreateServiceAccountTokenRequest struct {
	Label string `json:"label" validate:"required" example:"kgx-prod"`
	// ExpiresInDays is 0 (the default) for a token that never expires.
	ExpiresInDays int `json:"expiresInDays,omitempty" minimum:"0" maximum:"365" example:"90"`
}
