// Package agentapi defines the HTTP requests shared by the API and MCP adapter.
package agentapi

const MaxBatch = 25
const MaxBody = 128 << 10

type ProjectForm struct {
	Name        string `json:"name" jsonschema:"Nonblank project name up to 120 UTF-8 bytes after trimming"`
	Description string `json:"description,omitempty" jsonschema:"Optional project description up to 4,000 UTF-8 bytes"`
}

type BatchForm struct {
	Tasks []TaskDraft `json:"tasks" jsonschema:"One to 25 tasks; use unique ref values within this batch"`
	Edges []Edge      `json:"dependencies,omitempty" jsonschema:"Up to 100 optional finish-to-start dependencies in this project"`
}

type TaskDraft struct {
	Ref         string   `json:"ref" jsonschema:"Unique reference within this batch (letters, digits, dash or underscore; at most 64 bytes)"`
	Title       string   `json:"title" jsonschema:"Nonblank task title up to 200 UTF-8 bytes after trimming"`
	Description string   `json:"description,omitempty" jsonschema:"Work and acceptance criteria, up to 12,000 UTF-8 bytes"`
	Priority    string   `json:"priority,omitempty" jsonschema:"none, low, medium or high"`
	Labels      []string `json:"labels,omitempty" jsonschema:"At most 12 labels, up to 40 UTF-8 bytes each after trimming"`
	StartDate   *string  `json:"start_date,omitempty" jsonschema:"Gregorian YYYY-MM-DD from 1900 through 2200; requires finish_date"`
	FinishDate  *string  `json:"finish_date,omitempty" jsonschema:"Gregorian YYYY-MM-DD from 1900 through 2200; on or after start_date if set"`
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
	Note    string `json:"note,omitempty" jsonschema:"Progress, verification, or a blocker; up to 4,000 UTF-8 bytes after trimming"`
}

type Identity struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	WorkspaceID    string `json:"workspace_id"`
	WorkspaceName  string `json:"workspace_name"`
	CreateProjects bool   `json:"create_projects"`
}
