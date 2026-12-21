package app

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

func agentPageSize(c fiber.Ctx) (int32, error) {
	size, err := strconv.Atoi(c.Query("limit", "50"))
	if err != nil || size < 1 || size > 100 {
		return 0, problem(422, "invalidAgentPage", "Use a page size from 1 to 100")
	}
	return int32(size), nil
}

func agentSequencePage(c fiber.Ctx) (int64, int32, error) {
	size, err := agentPageSize(c)
	if err != nil {
		return 0, 0, err
	}
	raw := c.Query("after")
	if raw == "" {
		return 0, size, nil
	}
	position, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || position < 1 {
		return 0, 0, problem(422, "invalidAgentPage", "Use the cursor from the previous page")
	}
	return position, size, nil
}

func (a *App) agentProjectPeople(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	after, size, err := agentPageArgs(c)
	if err != nil {
		return err
	}
	items, err := a.q.AgentPeoplePage(c.Context(), db.AgentPeoplePageParams{ProjectID: projectID(c), UserID: after, Limit: size + 1})
	if err != nil {
		return err
	}
	return agentPage(c, items, size, func(row db.AgentPeoplePageRow) string { return row.ID })
}

func (a *App) agentBoard(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	status := c.Query("status")
	if !slices.Contains(statuses, status) {
		return problem(422, "invalidStatus", "Choose a board column")
	}
	size, err := agentPageSize(c)
	if err != nil {
		return err
	}
	rank, id := int64(math.MinInt64), ""
	if raw := c.Query("after"); raw != "" {
		value, cardID, _ := strings.Cut(raw, ":")
		rank, err = strconv.ParseInt(value, 10, 64)
		if err != nil || !planeeIDPattern.MatchString(cardID) {
			return problem(422, "invalidAgentPage", "Use the cursor from the previous board page")
		}
		id = cardID
	}
	items, err := a.q.AgentBoardCards(c.Context(), db.AgentBoardCardsParams{ProjectID: projectID(c), Status: status, AfterRank: rank, AfterID: id, PageSize: size + 1})
	if err != nil {
		return err
	}
	return agentPage(c, items, size, func(row db.Task) string { return strconv.FormatInt(row.Rank, 10) + ":" + row.ID })
}

func (a *App) agentDependencies(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	size, err := agentPageSize(c)
	if err != nil {
		return err
	}
	left, right := "", ""
	if raw := c.Query("after"); raw != "" {
		left, right, _ = strings.Cut(raw, ":")
		if !planeeIDPattern.MatchString(left) || !planeeIDPattern.MatchString(right) {
			return problem(422, "invalidAgentPage", "Use the cursor from the previous dependency page")
		}
	}
	items, err := a.q.AgentDependencyPage(c.Context(), db.AgentDependencyPageParams{
		ProjectID: projectID(c), AfterPredecessor: left, AfterSuccessor: right, PageSize: size + 1,
	})
	if err != nil {
		return err
	}
	return agentPage(c, items, size, func(row db.AgentDependencyPageRow) string { return row.PredecessorID + ":" + row.SuccessorID })
}

func (a *App) agentMilestones(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	after, size, err := agentPageArgs(c)
	if err != nil {
		return err
	}
	items, err := a.q.AgentMilestonePage(c.Context(), db.AgentMilestonePageParams{ProjectID: projectID(c), ID: after, Limit: size + 1})
	if err != nil {
		return err
	}
	return agentPage(c, items, size, func(row db.Milestone) string { return row.ID })
}

func (a *App) agentAudit(c fiber.Ctx) error {
	after, size, err := agentSequencePage(c)
	if err != nil {
		return err
	}
	items, err := a.q.AgentAuditPage(c.Context(), db.AgentAuditPageParams{WorkspaceID: workspace(c), ProjectID: ptr(projectID(c)), BeforeID: after, PageSize: size + 1})
	if err != nil {
		return err
	}
	return agentPage(c, items, size, func(row db.AgentAuditPageRow) string { return strconv.FormatInt(row.ID, 10) })
}

func (a *App) agentInvitations(c fiber.Ctx) error {
	after, size, err := agentPageArgs(c)
	if err != nil {
		return err
	}
	items, err := a.q.AgentInvitationPage(c.Context(), db.AgentInvitationPageParams{WorkspaceID: workspace(c), ProjectID: ptr(projectID(c)), ID: after, Limit: size + 1})
	if err != nil {
		return err
	}
	return agentPage(c, items, size, func(row db.AgentInvitationPageRow) string { return row.ID })
}

func (a *App) agentTaskActivity(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	id := c.Params("task")
	if !planeeIDPattern.MatchString(id) {
		return fiber.ErrNotFound
	}
	if _, err := a.q.GetTask(c.Context(), db.GetTaskParams{ProjectID: projectID(c), ID: id}); err != nil {
		return err
	}
	after, size, err := agentSequencePage(c)
	if err != nil {
		return err
	}
	items, err := a.q.AgentTaskEntryPage(c.Context(), db.AgentTaskEntryPageParams{TaskID: id, BeforeID: after, PageSize: size + 1})
	if err != nil {
		return err
	}
	return agentPage(c, items, size, func(row db.AgentTaskEntryPageRow) string { return strconv.FormatInt(row.ID, 10) })
}

func (a *App) agentAgingWork(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	after, limit, err := agentPageArgs(c)
	if err != nil {
		return err
	}
	items, err := a.q.AgentAgingWork(c.Context(), db.AgentAgingWorkParams{ProjectID: projectID(c), AfterID: after, PageSize: limit + 1})
	if err != nil {
		return err
	}
	next := ""
	if len(items) > int(limit) {
		items = items[:limit]
		next = items[len(items)-1].ID
	}
	return c.JSON(fiber.Map{"as_of": time.Now().UTC(), "items": items, "next_after": next})
}
