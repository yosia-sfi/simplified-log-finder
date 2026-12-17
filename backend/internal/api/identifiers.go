package api

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/access"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/identifier"
)

// NewIdentifierService wires an identifier Store to the audit log, reusing the binding auditAdapter.
func NewIdentifierService(s identifier.Store, l *audit.Log) *identifier.Service {
	return identifier.NewService(s, auditAdapter{l})
}

// mountIdentifiers registers the Identifier_Mapping admin endpoints (contract A4). Identifiers are
// per-Project business configuration, so they are gated by the business_admin role (ActAdminBusiness,
// see internal/access/authorize.go), not access_admin.
func (d Deps) mountIdentifiers(admin *echo.Group) {
	admin.GET("/projects/:p/identifiers", d.listIdentifiers)
	admin.POST("/projects/:p/identifiers", d.createIdentifier)
	admin.PATCH("/projects/:p/identifiers/:id", d.patchIdentifier)
}

func (d Deps) identifierAdmin(c echo.Context) (string, bool, error) {
	p := c.Param("p")
	ok, err := d.authorize(c, access.ActAdminBusiness, p, "")
	return p, ok, err
}

func identifierError(c echo.Context, err error) error {
	var inv *identifier.InvalidError
	if errors.As(err, &inv) {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_input", inv.Msg, map[string]any{"field": inv.Field})
	}
	if errors.Is(err, identifier.ErrNotFound) {
		return errJSON(c, http.StatusNotFound, "not_found", "Not found.")
	}
	return err
}

func (d Deps) listIdentifiers(c echo.Context) error {
	p, ok, err := d.identifierAdmin(c)
	if err != nil {
		return err
	}
	if !ok {
		return denied(c)
	}
	out, err := d.Identifiers.List(c.Request().Context(), p)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

func (d Deps) createIdentifier(c echo.Context) error {
	p, ok, err := d.identifierAdmin(c)
	if err != nil {
		return err
	}
	if !ok {
		return denied(c)
	}
	var in identifier.Identifier
	if err := c.Bind(&in); err != nil {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_input", "Request body is not valid.", map[string]any{"field": "body"})
	}
	out, err := d.Identifiers.Create(c.Request().Context(), sess(c).UserID, p, in)
	if err != nil {
		return identifierError(c, err)
	}
	return c.JSON(http.StatusCreated, out)
}

type patchIdentifierReq struct {
	Label       *string `json:"label"`
	LokiLabel   *string `json:"loki_label"`
	ValueFormat *string `json:"value_format"`
}

func (d Deps) patchIdentifier(c echo.Context) error {
	p, ok, err := d.identifierAdmin(c)
	if err != nil {
		return err
	}
	if !ok {
		return denied(c)
	}
	var r patchIdentifierReq
	if err := c.Bind(&r); err != nil {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_input", "Request body is not valid.", map[string]any{"field": "body"})
	}
	out, err := d.Identifiers.Update(c.Request().Context(), sess(c).UserID, p, c.Param("id"),
		identifier.Patch{Label: r.Label, LokiLabel: r.LokiLabel, ValueFormat: r.ValueFormat})
	if err != nil {
		return identifierError(c, err)
	}
	return c.JSON(http.StatusOK, out)
}
