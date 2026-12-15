package handler

import (
	"github.com/gofeatureflag/flag-management-system/server/management/api/middleware"
	"github.com/gofeatureflag/flag-management-system/server/management/model"
	"github.com/gofeatureflag/flag-management-system/server/management/service"
	"github.com/labstack/echo/v5"
)

// ServiceAccountHandler serves a company's service accounts and their tokens
// (company admin, enforced by the route's RBAC middleware).
type ServiceAccountHandler struct {
	svc *service.ServiceAccountService
}

func NewServiceAccountHandler(svc *service.ServiceAccountService) *ServiceAccountHandler {
	return &ServiceAccountHandler{svc: svc}
}

// List godoc
// @Summary List the service accounts of a company (company admin)
// @Tags    service-accounts
// @Produce json
// @Param   companyId path string true "company id"
// @Success 200 {object} model.APIResponse{data=[]model.ServiceAccount}
// @Failure 401 {object} model.APIResponse "no valid session"
// @Failure 403 {object} model.APIResponse
// @Failure 404 {object} model.APIResponse "not found, or a malformed id"
// @Router  /companies/{companyId}/service-accounts [get]
func (h *ServiceAccountHandler) List(c *echo.Context) error {
	items, err := h.svc.List(c.Request().Context(), c.Param("companyId"))
	if err != nil {
		return writeServiceError(c, err, "failed to list service accounts")
	}
	return ok(c, items)
}

// Create godoc
// @Summary Create a service account, a company member that calls the API with tokens (company admin)
// @Description Add it to teams with POST /teams/{teamId}/members and its email, like any member.
// @Tags    service-accounts
// @Accept  json
// @Produce json
// @Param   companyId path string                            true "company id"
// @Param   body      body model.CreateServiceAccountRequest true "service account"
// @Success 201 {object} model.APIResponse{data=model.ServiceAccount}
// @Failure 400 {object} model.APIResponse
// @Failure 401 {object} model.APIResponse "no valid session"
// @Failure 403 {object} model.APIResponse
// @Failure 404 {object} model.APIResponse
// @Failure 413 {object} model.APIResponse "body larger than 256 KiB"
// @Router  /companies/{companyId}/service-accounts [post]
func (h *ServiceAccountHandler) Create(c *echo.Context) error {
	var req model.CreateServiceAccountRequest
	if err := c.Bind(&req); err != nil {
		return bindError(c, err)
	}
	claims := middleware.MustClaims(c)
	sa, err := h.svc.Create(c.Request().Context(), claims.UserID, c.Param("companyId"), &req)
	if err != nil {
		return writeServiceError(c, err, "failed to create service account")
	}
	return created(c, sa)
}

// Delete godoc
// @Summary Delete a service account with its tokens and team memberships (company admin)
// @Tags    service-accounts
// @Produce json
// @Param   companyId path string true "company id"
// @Param   id        path string true "service account id"
// @Success 204 "No Content"
// @Failure 401 {object} model.APIResponse "no valid session"
// @Failure 403 {object} model.APIResponse
// @Failure 404 {object} model.APIResponse
// @Router  /companies/{companyId}/service-accounts/{id} [delete]
func (h *ServiceAccountHandler) Delete(c *echo.Context) error {
	claims := middleware.MustClaims(c)
	if err := h.svc.Delete(c.Request().Context(), claims.UserID, c.Param("companyId"), c.Param("id")); err != nil {
		return writeServiceError(c, err, "failed to delete service account")
	}
	return noContent(c)
}

// ListTokens godoc
// @Summary List the tokens of a service account, without the tokens themselves (company admin)
// @Tags    service-accounts
// @Produce json
// @Param   companyId path string true "company id"
// @Param   id        path string true "service account id"
// @Success 200 {object} model.APIResponse{data=[]model.ServiceAccountToken}
// @Failure 401 {object} model.APIResponse "no valid session"
// @Failure 403 {object} model.APIResponse
// @Failure 404 {object} model.APIResponse "not found, or a malformed id"
// @Router  /companies/{companyId}/service-accounts/{id}/tokens [get]
func (h *ServiceAccountHandler) ListTokens(c *echo.Context) error {
	items, err := h.svc.ListTokens(c.Request().Context(), c.Param("companyId"), c.Param("id"))
	if err != nil {
		return writeServiceError(c, err, "failed to list service account tokens")
	}
	return ok(c, items)
}

// CreateToken godoc
// @Summary Create a token for a service account (company admin)
// @Description The response is the only time the token is shown: only its hash is stored.
// @Description Send it as `Authorization: Bearer <token>` to any /api/v1 route.
// @Tags    service-accounts
// @Accept  json
// @Produce json
// @Param   companyId path string                                 true "company id"
// @Param   id        path string                                 true "service account id"
// @Param   body      body model.CreateServiceAccountTokenRequest true "token"
// @Success 201 {object} model.APIResponse{data=model.ServiceAccountToken}
// @Failure 400 {object} model.APIResponse
// @Failure 401 {object} model.APIResponse "no valid session"
// @Failure 403 {object} model.APIResponse
// @Failure 404 {object} model.APIResponse
// @Failure 413 {object} model.APIResponse "body larger than 256 KiB"
// @Router  /companies/{companyId}/service-accounts/{id}/tokens [post]
func (h *ServiceAccountHandler) CreateToken(c *echo.Context) error {
	var req model.CreateServiceAccountTokenRequest
	if err := c.Bind(&req); err != nil {
		return bindError(c, err)
	}
	claims := middleware.MustClaims(c)
	t, err := h.svc.CreateToken(c.Request().Context(), claims.UserID, c.Param("companyId"), c.Param("id"), &req)
	if err != nil {
		return writeServiceError(c, err, "failed to create service account token")
	}
	return created(c, t)
}

// DeleteToken godoc
// @Summary Revoke a service account token, effective on its next request (company admin)
// @Tags    service-accounts
// @Produce json
// @Param   companyId path string true "company id"
// @Param   id        path string true "service account id"
// @Param   tokenId   path string true "token id"
// @Success 204 "No Content"
// @Failure 401 {object} model.APIResponse "no valid session"
// @Failure 403 {object} model.APIResponse
// @Failure 404 {object} model.APIResponse
// @Router  /companies/{companyId}/service-accounts/{id}/tokens/{tokenId} [delete]
func (h *ServiceAccountHandler) DeleteToken(c *echo.Context) error {
	claims := middleware.MustClaims(c)
	err := h.svc.DeleteToken(c.Request().Context(), claims.UserID,
		c.Param("companyId"), c.Param("id"), c.Param("tokenId"))
	if err != nil {
		return writeServiceError(c, err, "failed to delete service account token")
	}
	return noContent(c)
}
