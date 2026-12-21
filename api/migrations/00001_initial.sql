-- +goose Up
CREATE TABLE users (
    id text PRIMARY KEY,
    email text NOT NULL UNIQUE,
    name text NOT NULL CHECK (name <> ''),
    password_hash text NOT NULL,
    event_counter bigint NOT NULL DEFAULT 0
);
CREATE TABLE workspaces (
    id text PRIMARY KEY,
    name text NOT NULL CHECK (name <> '')
);
CREATE TABLE workspace_members (
    workspace_id text NOT NULL REFERENCES workspaces(id),
    user_id text NOT NULL REFERENCES users(id),
    role text NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
    PRIMARY KEY (workspace_id, user_id)
);
CREATE UNIQUE INDEX workspace_one_owner ON workspace_members(workspace_id) WHERE role = 'owner';
CREATE TABLE projects (
    id text PRIMARY KEY,
    workspace_id text NOT NULL REFERENCES workspaces(id),
    name text NOT NULL CHECK (name <> ''),
    description text NOT NULL DEFAULT '',
    archived boolean NOT NULL DEFAULT false,
    UNIQUE (id, workspace_id)
);
CREATE TABLE project_members (
    project_id text NOT NULL,
    workspace_id text NOT NULL,
    user_id text NOT NULL,
    role text NOT NULL CHECK (role IN ('manager', 'contributor')),
    PRIMARY KEY (project_id, user_id),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects(id, workspace_id),
    FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members(workspace_id, user_id) ON DELETE CASCADE
);
CREATE INDEX project_members_by_user ON project_members(user_id, project_id);
CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_by_user ON sessions(user_id);
CREATE TABLE invitations (
    id text PRIMARY KEY,
    workspace_id text NOT NULL REFERENCES workspaces(id),
    project_id text,
    email text NOT NULL,
    role text NOT NULL,
    token_hash text NOT NULL UNIQUE,
    created_by text REFERENCES users(id),
    expires_at timestamptz NOT NULL,
    accepted_at timestamptz,
    revoked_at timestamptz,
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects(id, workspace_id),
    CHECK ((project_id IS NULL AND role IN ('owner', 'member')) OR
           (project_id IS NOT NULL AND role IN ('manager', 'contributor')))
);
CREATE UNIQUE INDEX one_pending_invitation ON invitations(workspace_id, coalesce(project_id, ''), email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;
CREATE TABLE password_resets (
    token_hash text PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id),
    expires_at timestamptz NOT NULL
);
CREATE INDEX resets_by_user ON password_resets(user_id);
CREATE TABLE audit_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    workspace_id text NOT NULL REFERENCES workspaces(id),
    project_id text,
    actor_id text REFERENCES users(id),
    action text NOT NULL,
    subject text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects(id, workspace_id)
);
CREATE TABLE tasks (
    id text PRIMARY KEY,
    project_id text NOT NULL REFERENCES projects(id),
    created_by text NOT NULL REFERENCES users(id),
    title text NOT NULL CHECK (title <> ''),
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'progress', 'blocked', 'done')),
    priority text NOT NULL DEFAULT 'none' CHECK (priority IN ('none', 'low', 'medium', 'high')),
    assignee_id text,
    labels text[] NOT NULL DEFAULT '{}',
    start_date date,
    finish_date date,
    rank bigint NOT NULL DEFAULT 0,
    version integer NOT NULL DEFAULT 1,
    archived boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, project_id),
    CHECK (start_date IS NULL OR (finish_date IS NOT NULL AND start_date <= finish_date)),
    FOREIGN KEY (project_id, assignee_id) REFERENCES project_members(project_id, user_id)
);
CREATE INDEX tasks_board ON tasks(project_id, status, rank, id) WHERE NOT archived;
CREATE INDEX tasks_assigned ON tasks(assignee_id, finish_date) WHERE NOT archived;
CREATE TABLE milestones (
    id text PRIMARY KEY,
    project_id text NOT NULL REFERENCES projects(id),
    title text NOT NULL CHECK (title <> ''),
    date date NOT NULL
);
CREATE TABLE dependencies (
    project_id text NOT NULL REFERENCES projects(id),
    predecessor_id text NOT NULL,
    successor_id text NOT NULL,
    PRIMARY KEY (project_id, predecessor_id, successor_id),
    FOREIGN KEY (predecessor_id, project_id) REFERENCES tasks(id, project_id),
    FOREIGN KEY (successor_id, project_id) REFERENCES tasks(id, project_id),
    CHECK (predecessor_id <> successor_id)
);
CREATE TABLE task_entries (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id text NOT NULL REFERENCES tasks(id),
    actor_id text NOT NULL REFERENCES users(id),
    kind text NOT NULL CHECK (kind IN ('comment', 'activity')),
    body text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX task_entries_by_task ON task_entries(task_id, id);
CREATE TABLE conversations (
    id text PRIMARY KEY,
    workspace_id text NOT NULL REFERENCES workspaces(id),
    project_id text UNIQUE,
    participant_a text REFERENCES users(id),
    participant_b text REFERENCES users(id),
    sequence bigint NOT NULL DEFAULT 0,
    CHECK (
      (project_id IS NOT NULL AND participant_a IS NULL AND participant_b IS NULL)
      OR (project_id IS NULL AND participant_a IS NOT NULL AND participant_b IS NOT NULL AND participant_a < participant_b)
    ),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects(id, workspace_id),
    UNIQUE (workspace_id, participant_a, participant_b)
);
CREATE TABLE messages (
    conversation_id text NOT NULL REFERENCES conversations(id),
    sequence bigint NOT NULL,
    sender_id text NOT NULL REFERENCES users(id),
    client_id text NOT NULL,
    body text NOT NULL CHECK (body <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (conversation_id, sequence),
    UNIQUE (conversation_id, sender_id, client_id)
);
CREATE TABLE conversation_reads (
    conversation_id text NOT NULL REFERENCES conversations(id),
    user_id text NOT NULL REFERENCES users(id),
    sequence bigint NOT NULL,
    PRIMARY KEY (conversation_id, user_id)
);
CREATE TABLE notifications (
    user_id text NOT NULL REFERENCES users(id),
    sequence bigint NOT NULL,
    workspace_id text NOT NULL REFERENCES workspaces(id),
    project_id text,
    conversation_id text REFERENCES conversations(id),
    kind text NOT NULL,
    body text NOT NULL,
    link text NOT NULL,
    read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, sequence),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects(id, workspace_id)
);
CREATE TABLE outbox (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    topic text NOT NULL
);
-- +goose Down
DROP TABLE outbox, notifications, conversation_reads, messages, conversations, task_entries,
    dependencies, milestones, tasks, audit_events, password_resets, invitations, sessions,
    project_members, projects, workspace_members, workspaces, users;
