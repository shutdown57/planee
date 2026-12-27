package app

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgtype"

	"planee/api/internal/db"
)

func (a *App) workspaceActivity(c fiber.Ctx) error {
	params, err := a.activityParams(c)
	if err != nil {
		return err
	}
	items, err := a.q.WorkspaceActivity(c.Context(), params)
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) visibleWorkspaceActivity(c fiber.Ctx) error {
	params, err := a.activityParams(c)
	if err != nil {
		return err
	}
	items, err := a.q.VisibleWorkspaceActivity(c.Context(), db.VisibleWorkspaceActivityParams{
		FromDate: params.FromDate, ToDate: params.ToDate, Zone: params.Zone,
		ViewerID: params.ActorID, WorkspaceID: params.WorkspaceID,
	})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) activityParams(c fiber.Ctx) (db.WorkspaceActivityParams, error) {
	if _, err := a.require(c, "read"); err != nil {
		return db.WorkspaceActivityParams{}, err
	}
	from, fromErr := time.Parse(time.DateOnly, c.Query("from"))
	to, toErr := time.Parse(time.DateOnly, c.Query("to"))
	if fromErr != nil || toErr != nil || from.Year() < 1 || !from.Before(to) || to.After(from.AddDate(0, 0, 366)) {
		return db.WorkspaceActivityParams{}, problem(422, "activityDateRange", "Enter a date range of 1 to 366 days")
	}
	zone := c.Query("tz")
	if zone == "" || len(zone) > 100 {
		return db.WorkspaceActivityParams{}, problem(422, "activityTimeZone", "Enter a valid time zone")
	}

	// Validate against the same time zone data used by the aggregation.
	ctx := c.Context()
	var knownZone bool
	err := a.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_timezone_names WHERE name = $1)", zone).Scan(&knownZone)
	if err != nil {
		return db.WorkspaceActivityParams{}, err
	}
	if !knownZone {
		return db.WorkspaceActivityParams{}, problem(422, "activityTimeZone", "Enter a valid time zone")
	}

	return db.WorkspaceActivityParams{
		FromDate:    pgtype.Date{Time: from, Valid: true},
		ToDate:      pgtype.Date{Time: to, Valid: true},
		Zone:        zone,
		ActorID:     actor(c).ID,
		WorkspaceID: workspace(c),
	}, nil
}
