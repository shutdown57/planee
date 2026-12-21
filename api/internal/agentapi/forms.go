// Package agentapi defines the HTTP requests shared by the API and MCP adapter.
package agentapi

const MaxBatch = 25
const MaxBody = 128 << 10

type ProjectForm struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type BatchForm struct {
	Tasks []TaskDraft `json:"tasks" jsonschema:"One to 25 tasks; use unique ref values within this batch"`
	Edges []Edge      `json:"dependencies,omitempty" jsonschema:"Optional finish-to-start dependencies"`
}

type TaskDraft struct {
	Ref         string   `json:"ref" jsonschema:"Unique reference within this batch (letters, digits, dash or underscore; at most 64 bytes)"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty" jsonschema:"Work to do and concrete acceptance criteria"`
	Priority    string   `json:"priority,omitempty" jsonschema:"none, low, medium or high"`
	Labels      []string `json:"labels,omitempty"`
	StartDate   *string  `json:"start_date,omitempty" jsonschema:"ISO calendar date YYYY-MM-DD"`
	FinishDate  *string  `json:"finish_date,omitempty" jsonschema:"ISO calendar date YYYY-MM-DD"`
}

type TaskReference struct {
	Ref    string `json:"ref,omitempty" jsonschema:"A task ref from this batch; supply exactly one of ref and task_id"`
	TaskID string `json:"task_id,omitempty" jsonschema:"An existing active task ID within this project"`
}

type Edge struct {
	Predecessor TaskReference `json:"predecessor"`
	Successor   TaskReference `json:"successor"`
}

type StatusForm struct {
	Status  string `json:"status" jsonschema:"todo, progress, blocked or done"`
	Version int32  `json:"version" jsonschema:"Current task version from Planee"`
	Note    string `json:"note,omitempty" jsonschema:"Progress, verification, or what is blocking the work"`
}

type Identity struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	WorkspaceID    string `json:"workspace_id"`
	WorkspaceName  string `json:"workspace_name"`
	CreateProjects bool   `json:"create_projects"`
}
