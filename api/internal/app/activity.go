package app

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgtype"

	"planee/api/internal/db"
)

func (a *App) workspaceActivity(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	from, fromErr := time.Parse(time.DateOnly, c.Query("from"))
	to, toErr := time.Parse(time.DateOnly, c.Query("to"))
	if fromErr != nil || toErr != nil || from.Year() < 1 || !from.Before(to) || to.After(from.AddDate(0, 0, 366)) {
		return problem(422, "activityDateRange", "Enter a date range of 1 to 366 days")
	}
	zone := c.Query("tz")
	if zone == "" || len(zone) > 100 {
		return problem(422, "activityTimeZone", "Enter a valid time zone")
	}

	// Validate against the same time zone data used by the aggregation.
	ctx := c.Context()
	var knownZone bool
	err := a.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_timezone_names WHERE name = $1)", zone).Scan(&knownZone)
	if err != nil {
		return err
	}
	if !knownZone {
		return problem(422, "activityTimeZone", "Enter a valid time zone")
	}

	items, err := a.q.WorkspaceActivity(ctx, db.WorkspaceActivityParams{
		FromDate:    pgtype.Date{Time: from, Valid: true},
		ToDate:      pgtype.Date{Time: to, Valid: true},
		Zone:        zone,
		ActorID:     actor(c).ID,
		WorkspaceID: workspace(c),
	})
	if err != nil {
		return err
	}
	return c.JSON(items)
}
