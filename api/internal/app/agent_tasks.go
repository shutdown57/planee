package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"planee/api/internal/agentapi"
	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var draftReferencePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type taskReceipt struct {
	Ref string `json:"ref"`
	ID  string `json:"id"`
	URL string `json:"url"`
}

type backlogReceipt struct {
	Tasks []taskReceipt `json:"tasks"`
}

func (a *App) agentBatchCreate(c fiber.Ctx) error {
	var form agentapi.BatchForm
	if err := agentInput(c, &form); err != nil {
		return err
	}
	if len(form.Tasks) < 1 || len(form.Tasks) > agentapi.MaxBatch || len(form.Edges) > 100 {
		return problem(422, "agentBatchSize", "Send 1 to 25 tasks and up to 100 dependencies per batch")
	}
	key, err := agentRequestKey(c)
	if err != nil {
		return err
	}
	// Read before the transaction, which already holds a database connection.
	origin := a.origin(c.Context())
	var payload json.RawMessage
	err = a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		var err error
		c.Locals(skipProjectRevisionKey, true)
		payload, err = agentReceipt(ctx, q, db.GetAgentReceiptParams{
			AgentID: actor(c).ID, Operation: "tasks.batch", ScopeID: p.ID, RequestKey: key,
		}, form, func() (any, error) {
			result, err := a.insertBacklog(ctx, q, c, p, form, origin)
			if err != nil {
				return result, err
			}
			_, err = q.BumpProjectRevision(ctx, p.ID)
			return result, err
		})
		return err
	})
	if err != nil {
		return err
	}
	return c.Status(201).JSON(payload)
}

func (a *App) insertBacklog(ctx context.Context, q *db.Queries, c fiber.Ctx, p db.Project, batch agentapi.BatchForm, origin string) (backlogReceipt, error) {
	result := backlogReceipt{Tasks: make([]taskReceipt, 0, len(batch.Tasks))}
	refs := make(map[string]string, len(batch.Tasks))
	for _, draft := range batch.Tasks {
		if !draftReferencePattern.MatchString(draft.Ref) || refs[draft.Ref] != "" {
			return result, problem(422, "agentTaskRef", "Each task needs a unique reference of up to 64 letters, digits, dashes or underscores")
		}
		form, err := draftForm(draft)
		if err != nil {
			return result, err
		}
		task, err := a.insertTask(ctx, q, c, p, form)
		if err != nil {
			var invalid *codedProblem
			if errors.As(err, &invalid) && invalid.cause.Code == 422 {
				return result, problem(422, invalid.code, fmt.Sprintf("Task %s: %s", draft.Ref, invalid.Error()))
			}
			return result, err
		}
		refs[draft.Ref] = task.ID
		result.Tasks = append(result.Tasks, taskReceipt{draft.Ref, task.ID, origin + taskLink(p, task.ID)})
	}
	for _, edge := range batch.Edges {
		predecessor, successor := resolveDraftRef(refs, edge.Predecessor), resolveDraftRef(refs, edge.Successor)
		if predecessor == "" || successor == "" {
			return result, problem(422, "agentDependencyRef", "Use a batch ref or an existing task ID for each dependency endpoint")
		}
		err := insertDependency(ctx, q, db.AddDependencyParams{ProjectID: p.ID, PredecessorID: predecessor, SuccessorID: successor})
		if errors.Is(err, pgx.ErrNoRows) {
			return result, problem(422, "agentDependencyRef", "Dependency endpoints must belong to this project")
		}
		if err != nil {
			return result, err
		}
	}
	return result, a.audit(c, q, "agent.tasks.published", strconv.Itoa(len(result.Tasks)))
}

func draftForm(d agentapi.TaskDraft) (taskForm, error) {
	form := taskForm{Title: d.Title, Description: d.Description, Priority: d.Priority, Status: "todo", Labels: d.Labels}
	if form.Priority == "" {
		form.Priority = "none"
	}
	var err error
	form.Start, err = draftDate(d.StartDate)
	if err == nil {
		form.Finish, err = draftDate(d.FinishDate)
	}
	if err != nil {
		return form, problem(422, "dateOrder", fmt.Sprintf("Task %s needs ISO dates in YYYY-MM-DD format", d.Ref))
	}
	return form, nil
}

func draftDate(value *string) (pgtype.Date, error) {
	if value == nil {
		return pgtype.Date{}, nil
	}
	date, err := time.Parse(time.DateOnly, *value)
	return pgtype.Date{Time: date, Valid: err == nil}, err
}

func resolveDraftRef(refs map[string]string, target agentapi.TaskReference) string {
	switch {
	case target.Ref != "" && target.TaskID == "":
		return refs[target.Ref]
	case target.Ref == "" && planeeIDPattern.MatchString(target.TaskID):
		return target.TaskID
	default:
		return ""
	}
}

func (a *App) agentClaimTask(c fiber.Ctx) error {
	id, uid := c.Params("task"), actor(c).ID
	if !planeeIDPattern.MatchString(id) {
		return fiber.ErrNotFound
	}
	var result db.Task
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		old, err := q.GetTask(ctx, db.GetTaskParams{ProjectID: p.ID, ID: id})
		if err != nil {
			return err
		}
		if old.Archived {
			return problem(409, "agentTaskUnavailable", "Only active tasks can be claimed")
		}
		if old.AssigneeID != nil && *old.AssigneeID == uid {
			result = old
			return nil
		}
		result, err = q.ClaimAgentTask(ctx, db.ClaimAgentTaskParams{ProjectID: p.ID, ID: id, AssigneeID: &uid})
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(409, "agentTaskUnavailable", "Only unassigned, unfinished tasks can be claimed")
		}
		if err != nil {
			return err
		}
		return a.recordTaskChange(ctx, q, c, p, old, result)
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.JSON(result)
}

func (a *App) agentTaskStatus(c fiber.Ctx) error {
	id, uid := c.Params("task"), actor(c).ID
	if !planeeIDPattern.MatchString(id) {
		return fiber.ErrNotFound
	}
	var form agentapi.StatusForm
	if err := agentInput(c, &form); err != nil {
		return err
	}
	form.Note = strings.TrimSpace(form.Note)
	if !slices.Contains(statuses, form.Status) || form.Version < 1 {
		return problem(422, "agentTaskStatus", "Send a valid status and the current task version")
	}
	if utf8.RuneCountInString(form.Note) > 4000 {
		return problem(422, "commentLength", "Write a progress note up to 4,000 characters")
	}
	var result db.Task
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		old, err := q.GetTask(ctx, db.GetTaskParams{ProjectID: p.ID, ID: id})
		if err != nil {
			return err
		}
		if old.AssigneeID == nil || *old.AssigneeID != uid {
			return problem(403, "agentTaskNotAssigned", "The task is not assigned to this agent")
		}
		if old.Archived {
			return problem(409, "restoreToEdit", "Restore the task before changing its data")
		}
		result, err = q.UpdateAgentTaskStatus(ctx, db.UpdateAgentTaskStatusParams{
			ProjectID: p.ID, ID: id, AssigneeID: &uid, Status: form.Status, ExpectedVersion: form.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return staleTask()
		}
		if err != nil {
			return err
		}
		if err := a.recordTaskChange(ctx, q, c, p, old, result); err != nil {
			return err
		}
		if form.Note == "" {
			return nil
		}
		if err := a.entry(ctx, q, c, id, "comment", form.Note); err != nil {
			return err
		}
		if old.CreatedBy != uid {
			return a.taskNotice(ctx, q, p, result, []string{old.CreatedBy}, "comment", "New comment on "+result.Title)
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.JSON(result)
}
