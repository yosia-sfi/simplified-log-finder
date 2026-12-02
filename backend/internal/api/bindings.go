package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/access"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/binding"
)

// auditAdapter lets the binding service write to the audit log.
type auditAdapter struct{ log *audit.Log }

func (a auditAdapter) Record(ctx context.Context, actor, action, project, env string, detail map[string]any) error {
	if a.log == nil {
		return nil
	}
	return a.log.Record(ctx, audit.Event{Actor: actor, Action: action, Project: project, Environment: env, Detail: detail})
}

// NewBindingService wires a Store to the audit log.
func NewBindingService(s binding.Store, l *audit.Log) *binding.Service {
	return binding.NewService(s, auditAdapter{l})
}

func (d Deps) mountBindings(admin *echo.Group) {
	admin.GET("/projects/:p/bindings", d.listBindings)
	admin.POST("/projects/:p/bindings", d.createBinding)
	admin.PATCH("/projects/:p/bindings/:id", d.patchBinding)
}

func (d Deps) bindingAdmin(c echo.Context) (string, bool, error) {
	p := c.Param("p")
	ok, err := d.authorize(c, access.ActAdminAccess, p, "")
	return p, ok, err
}

func (d Deps) listBindings(c echo.Context) error {
	p, ok, err := d.bindingAdmin(c)
	if err != nil {
		return err
	}
	if !ok {
		return denied(c)
	}
	out, err := d.Bindings.List(c.Request().Context(), p)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, out)
}

func bindingError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, binding.ErrInvalid):
		return errJSON(c, http.StatusUnprocessableEntity, "invalid_binding", err.Error())
	case errors.Is(err, binding.ErrNotApprove):
		return errJSON(c, http.StatusUnprocessableEntity, "approval_required", err.Error())
	case errors.Is(err, binding.ErrNotFound):
		return errJSON(c, http.StatusNotFound, "not_found", "Not found.")
	}
	return err
}

func (d Deps) createBinding(c echo.Context) error {
	p, ok, err := d.bindingAdmin(c)
	if err != nil {
		return err
	}
	if !ok {
		return denied(c)
	}
	var b binding.Binding
	if err := c.Bind(&b); err != nil {
		return errJSON(c, http.StatusUnprocessableEntity, "invalid_binding", "Request body is not valid.")
	}
	out, err := d.Bindings.Create(c.Request().Context(), sess(c).UserID, p, b)
	if err != nil {
		return bindingError(c, err)
	}
	return c.JSON(http.StatusCreated, out)
}

type patchBindingReq struct {
	Endpoint     *string         `json:"endpoint"`
	AuthType     *string         `json:"auth_type"`
	SecretRef    *string         `json:"secret_ref"`
	Selectors    json.RawMessage `json:"selectors"`
	Limits       json.RawMessage `json:"limits"`
	ApprovedBy   *string         `json:"approved_by_devops"`
	ApprovedLead *string         `json:"approved_by_lead"`
	Enabled      *bool           `json:"enabled"`
}

func (d Deps) patchBinding(c echo.Context) error {
	p, ok, err := d.bindingAdmin(c)
	if err != nil {
		return err
	}
	if !ok {
		return denied(c)
	}
	var r patchBindingReq
	if err := c.Bind(&r); err != nil {
		return errJSON(c, http.StatusUnprocessableEntity, "invalid_binding", "Request body is not valid.")
	}
	out, err := d.Bindings.Update(c.Request().Context(), sess(c).UserID, p, c.Param("id"), binding.Patch{
		Endpoint: r.Endpoint, AuthType: r.AuthType, SecretRef: r.SecretRef, Selectors: r.Selectors, Limits: r.Limits,
		ApprovedBy: r.ApprovedBy, ApprovedLead: r.ApprovedLead, Enabled: r.Enabled,
	})
	if err != nil {
		return bindingError(c, err)
	}
	return c.JSON(http.StatusOK, out)
}
