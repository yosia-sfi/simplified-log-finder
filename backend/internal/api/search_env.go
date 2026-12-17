package api

import (
	"github.com/labstack/echo/v4"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
)

// authorizeAnyEnvironment allows a call that does not name an Environment when the caller has
// membership of at least one Environment of the Project. It is used only by endpoints that never
// touch a Source (filters/validate), so there is no queried Environment to authorize. A denial is
// audited like every other, and reveals nothing about the Project (Req 3.4).
func (d Deps) authorizeAnyEnvironment(c echo.Context, project, action string) (bool, error) {
	ctx := c.Request().Context()
	uid := sess(c).UserID
	projects, err := d.GrantAdmin.ProjectsFor(ctx, uid)
	if err != nil {
		return false, err
	}
	for _, pv := range projects {
		if pv.Code == project && len(pv.Environments) > 0 {
			return true, nil
		}
	}
	d.record(ctx, audit.Event{Actor: uid, Action: "access.denied", Project: project,
		Detail: map[string]any{"action": action}})
	return false, nil
}
