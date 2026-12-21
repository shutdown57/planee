package app

import (
	"time"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

type agingWorkResponse struct {
	AsOf  time.Time             `json:"as_of"`
	Tasks []db.ListAgingWorkRow `json:"tasks"`
}

func (a *App) agingWork(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	tasks, err := a.q.ListAgingWork(c.Context(), projectID(c))
	if err != nil {
		return err
	}
	return c.JSON(agingWorkResponse{AsOf: time.Now().UTC(), Tasks: tasks})
}
