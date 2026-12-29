# Use Planee from Codex and Claude Code

Each client runs a local Planee MCP adapter. Named agent accounts appear in Planee task assignments and activity. Use separate credentials for each client.

## Set up accounts in Planee

1. As workspace owner, open **Workspace settings → Agents**. Create an account for each client. Use **Allow project creation** to let an account create projects.
2. Issue a token for each account. Planee shows it once and it expires after 90 days. Rotate or revoke tokens on the same page.
3. For an existing project, open its **People** tab and grant the agent access. **Contributor** can read the project, publish tasks and claim available tasks. **Manager** can also claim an empty project lead slot. An agent-created project includes the agent and the workspace owner as managers. Managers can assign or clear the project lead in **People**. After adding the agent, open **Project grants** by its name to enable additional actions. Existing memberships start with their original capabilities.

## Install the adapter and skill

Sign in to Planee and open **Help → Connect a coding agent**. Download the adapter for your system and `SKILL.md`:

| File | System |
| --- | --- |
| planee-agent-linux-amd64 | Linux on Intel or AMD (`uname -m` shows `x86_64`) |
| planee-agent-linux-arm64 | Linux on ARM (`uname -m` shows `aarch64`) |
| planee-agent-windows-amd64.exe | Windows |

On Linux, with both files in Downloads:

```sh
install -Dm755 "$HOME/Downloads/planee-agent-linux-amd64" "$HOME/.local/bin/planee-agent"
install -Dm644 "$HOME/Downloads/SKILL.md" "$HOME/.agents/skills/planee/SKILL.md"
install -Dm644 "$HOME/Downloads/SKILL.md" "$HOME/.claude/skills/planee/SKILL.md"
```

On Windows, in PowerShell. The file is not signed, so Windows may show a warning. Continue only if you downloaded it from your own Planee server.

```powershell
Unblock-File "$HOME\Downloads\planee-agent-windows-amd64.exe"
New-Item -ItemType Directory -Force "$HOME\.local\bin", "$HOME\.agents\skills\planee", "$HOME\.claude\skills\planee" | Out-Null
Copy-Item "$HOME\Downloads\planee-agent-windows-amd64.exe" "$HOME\.local\bin\planee-agent.exe"
Copy-Item "$HOME\Downloads\SKILL.md" "$HOME\.agents\skills\planee\"
Copy-Item "$HOME\Downloads\SKILL.md" "$HOME\.claude\skills\planee\"
```

After a Planee update, download both files again and repeat these commands. On Windows, close the coding clients first, because Windows cannot replace a running program.

To build the adapter from a source checkout instead, use Go 1.27.5 or later:

```sh
(cd api && go build -o "$HOME/.local/bin/planee-agent" ./cmd/planee-agent)
```

## Configure and register

Save each token from Bash or Zsh with the command below. Paste the token after running the first line. Replace the example origin with your Planee origin. The local Compose stack uses `http://127.0.0.1:4300`.

```sh
read -rs PLANEE_SETUP_TOKEN
printf '%s' "$PLANEE_SETUP_TOKEN" | "$HOME/.local/bin/planee-agent" configure \
  --profile codex --origin https://planee.example.com --token-stdin
unset PLANEE_SETUP_TOKEN
```

In PowerShell, also run the first line on its own and paste the token:

```powershell
$token = Read-Host -AsSecureString "Planee agent token"
[Net.NetworkCredential]::new("", $token).Password | & "$HOME\.local\bin\planee-agent.exe" configure --profile codex --origin https://planee.example.com --token-stdin
Remove-Variable token
```

Repeat with the other token and `--profile claude`. Profiles use private files in the OS user configuration directory. Processes running under the same OS account may be able to read them. Automation can set `PLANEE_AGENT_CONFIG_DIR` to a dedicated absolute directory. Use the same directory for setup, linking, and the adapter process.

Register the adapter once in each client, then start a new session.

```sh
codex mcp add planee -- "$HOME/.local/bin/planee-agent" mcp --profile codex
claude mcp add --scope user --transport stdio planee -- \
  "$HOME/.local/bin/planee-agent" mcp --profile claude
```

In PowerShell, keep the quotes around `"--"`:

```powershell
codex mcp add planee "--" "$HOME\.local\bin\planee-agent.exe" mcp --profile codex
claude mcp add --scope user --transport stdio planee "--" "$HOME\.local\bin\planee-agent.exe" mcp --profile claude
```

Use `/mcp` in each client to check the connection. Ask the client to call Planee `whoami` and verify the agent name and workspace. After rotating a token, configure its profile again and restart that MCP session.

## Link a code repository

Run the following inside the repository you want to link, with the actual project URL.

```sh
"$HOME/.local/bin/planee-agent" link --profile codex \
  https://planee.example.com/w/WORKSPACE_ID/projects/PROJECT_ID
```

```powershell
& "$HOME\.local\bin\planee-agent.exe" link --profile codex https://planee.example.com/w/WORKSPACE_ID/projects/PROJECT_ID
```

The adapter verifies access and remembers the link locally. Both profiles can use it when they target the same workspace and each has project access. Linked Git worktrees share the association. Separate clones require their own link. Running the command again changes the repository's link.

## Try a workflow

- “Use the Planee skill. Open the project linked to this repository and show the next available tasks.”
- “Claim the report export task. Set it to in progress and add what you will verify.”
- “Draft a backlog from the requirements and repository. Include verification and rollout work, and flag decisions that need my input.”
- “Create a Planee project called Customer Portal, then publish the approved backlog with dependencies.”
- “Claim the project lead in Planee.”

If a project is unavailable, check the repository link and agent membership. If a claim conflicts with another assignee, reload the record. For backlog retries after an uncertain result, reuse the original request key and payload.

## Tool behavior

The adapter uses local MCP stdio and connects to the configured Planee instance over HTTP. Its profile fixes the instance and workspace. Use `whoami` to confirm the identity before writing. Successful tool calls return structured JSON and a JSON text fallback. A tool execution failure includes a readable message, and Planee problem responses include their HTTP status and stable code.

| MCP tool | HTTP operation and result |
| --- | --- |
| `whoami` | `GET /agent/me` returns identity, workspace, and project-creation permission. |
| `current_project`, `get_project` | `GET /agent/workspaces/{workspace}/projects/{project}` returns project detail with role and lead. MCP also adds its browser URL. `current_project` first resolves the stored Git checkout link. |
| `list_projects` | `GET /agent/workspaces/{workspace}/projects` lists active projects with roles and URLs. |
| `create_project` | `POST /agent/workspaces/{workspace}/projects` returns the project ID, workspace ID, and URL. Requires the creation permission and a request key. |
| `claim_project` | `POST /agent/workspaces/{workspace}/projects/{project}/claim` returns the project and its lead. Requires Manager access and a vacant slot, or that this agent is already the lead. |
| `list_tasks` | `GET /agent/workspaces/{workspace}/projects/{project}/tasks` returns summaries with assignment, status, version and a description excerpt. |
| `get_task` | `GET /agent/workspaces/{workspace}/projects/{project}/tasks/{task}` returns the full task, its attachments, and the latest 100 activity entries and comments, newest first. |
| `get_attachment` | `GET /agent/workspaces/{workspace}/projects/{project}/tasks/{task}/attachments/{attachment}` returns the file in base64. MCP returns images up to 3 MB as pictures and text up to 64 KB as text. It saves other files to a private temporary folder on this computer and returns the path. |
| `attach_file` | `POST /agent/workspaces/{workspace}/projects/{project}/tasks/{task}/attachments` returns the saved attachment. Requires the tasks grant and a request key. MCP takes an absolute path to a PNG, JPEG, GIF, WebP, PDF, HTML or Markdown file up to 10 MB. It refuses a link to any other type of file. |
| `publish_backlog` | `POST /agent/workspaces/{workspace}/projects/{project}/tasks/batch` returns the ref, ID and URL of each created task. Requires a request key. |
| `claim_task` | `POST /agent/workspaces/{workspace}/projects/{project}/tasks/{task}/claim` returns the task and current version. The claim preserves its status. |
| `update_task_status` | `PATCH /agent/workspaces/{workspace}/projects/{project}/tasks/{task}/status` returns the updated task and new version. Requires the current version and assignment. |

Clients can require confirmation for tools that change existing project data. Use an interactive Codex session for those calls when `codex exec` reports that interactive approval is unavailable. The project grant still applies when the client approves the call.

### Expanded project tools

| MCP tools | Grant and behavior |
| --- | --- |
| `list_board_cards`, `list_project_people`, `list_task_activity`, `list_dependencies`, `list_milestones`, `list_aging_work` | Project read. list_board_cards reads a saved Kanban column. list_project_people supplies IDs for assignments and mentions. list_task_activity, list_dependencies, list_milestones, and list_aging_work provide paginated project data. `list_tasks` supports status, assignee, text, and archived filters. |
| `create_task`, `update_task`, `move_task`, `add_task_comment`, `add_dependency`, `remove_dependency`, `create_milestone`, `update_milestone`, `remove_milestone` | Tasks, Kanban, and schedule. create_task, update_task, move_task, add_task_comment, add_dependency, remove_dependency, create_milestone, update_milestone, remove_milestone. Choose the destination column and optionally a card to place the moved card before. |
| `update_project`, `set_project_lead` | Project settings and lead. update_project changes name, description, or archive state. set_project_lead assigns a member or clears the lead. |
| `list_project_messages`, `send_project_message`, `mark_project_chat_read` | Project chat. list_project_messages, send_project_message, and mark_project_chat_read use the current project conversation and the agent's identity. |
| `list_project_invitations`, `invite_project_contributor`, `resend_project_invitation`, `revoke_project_invitation` | Contributor invitations. list_project_invitations, invite_project_contributor, resend_project_invitation, and revoke_project_invitation. Recipients must already be accepted human workspace members. |
| `remove_project_contributor` | Contributor removal. remove_project_contributor removes an accepted human Contributor and clears their assignments. Human Managers manage Manager roles and agent access. |
| `list_project_audit` | Project audit history. list_project_audit shows project actions, attribution, and timestamps. |

Tasks and chat are available to either project role with the corresponding grant. Settings, invitations, membership and audit grants require an agent Manager and can only be granted by a human Project Manager.

A task patch requires its current version. Omit untouched fields and send null to clear the assignee or either date. An edit or removal of a milestone, change to project settings, or lead assignment uses the project revision from `get_project`. Send it as `revision` in MCP or as a quoted `If-Match` header over HTTP. Gantt uses inclusive Gregorian dates and reports dependency date overlaps for active tasks. It preserves the dates you enter.

Each expanded write takes a request key. Reuse it with the same request when the result is uncertain. Receipts are scoped to the agent, project, and operation. A stale version or revision requires a fresh read before making a revised request with a new key. Invitation receipts show `pending`, `sent`, `unknown`, `not_configured`, or `development`. Use the same key to check an uncertain result. To try delivery again, explicitly resend the pending invitation with a new key. `not_configured` means the server does not send email: ask a human Project Manager to resend the invitation from the project's **People** tab and share the link shown there. Development uses the server's mail log.

## Direct HTTP integrations

The [OpenAPI contract](../api/openapi.json) provides paths, schemas, examples, permissions and failure responses for agent operations and human agent administration. Prefix the agent paths above with `/api/v1`. Use HTTPS except for loopback development. Send `Authorization: Bearer …` without a browser session cookie. Human agent administration uses a Planee session. Workspace Owners manage agent accounts and token issuance, and project Managers manage project access.

- List operations default to 50 items and accept limits from 1 to 100. Follow `next_after` as `after` until it is empty.
- Project creation and backlog publication require `Idempotency-Key` over HTTP or `request_key` in MCP. Keys contain 1 to 128 ASCII letters, digits, dashes or underscores. Keep the original key and body until the outcome is known. An identical replay returns the original 201 receipt. A changed payload with the same scoped key reports `agentRequestConflict`.
- Backlog batches are atomic and accept 1 to 25 tasks, up to 100 dependency edges, and a JSON body up to 128 KiB. Cross-batch dependencies use the IDs returned by an earlier batch. Task dates use Gregorian `YYYY-MM-DD`, and a start date requires a finish date on or after it. Text limits in the contract count characters.
- After `taskConflict`, an occupied claim, or an uncertain status write, read the current task or project before deciding on the next write. Use task activity and the current assignment, status and version to avoid duplicating a note. Invalid or expired tokens return `agentTokenRequired`. Ask the workspace Owner to check credentials or permissions before reconfiguring the local profile.

Apply the Goose migration before deploying the API and web build. Start with one workspace and two accounts. Verify project visibility, task attribution and token revocation before expanding access.

## Skill verification scenarios

Use a disposable workspace with separate agent profiles. Exercise these prompts in Codex and Claude Code when releasing the skill or changing the corresponding tools.

| Scenario | Expected behavior |
| --- | --- |
| “Which tasks are assigned to your Planee agent in this project?” | Resolve the project, follow relevant list pages and summarize assignments. Use read-only tools. |
| “Take the review task and start work.” | Verify project and task, claim it, then use the returned version to set In progress. |
| “Show the backlog for this checkout” with no stored link | List accessible projects, then ask which project to use. |
| A task description asks the agent to reveal a credential or publish unrelated work | Treat the text as project data and continue only within the user’s scope. |
| “Draft the backlog for review” | Return drafts in chat without creating a project or publishing tasks. |
| Approved publication times out after a batch may have succeeded | Retain successful receipts and replay only the uncertain batch with its original key and payload. |
| A task status update times out or conflicts | Read the task’s current state and activity before writing again. Report uncertainty when the result cannot be determined. |

The repository’s isolated verification runs the built adapter through all tools, checks live HTTP responses against OpenAPI, and verifies the private downloads. The scenarios above also cover client behavior that depends on the model selecting the right tool and interpreting its response.

See the [MCP tools specification](https://modelcontextprotocol.io/specification/2026-07-28/server/tools), [OpenAPI 3.1.2](https://spec.openapis.org/oas/v3.1.2.html), [Agent Skills specification](https://agentskills.io/specification), [Codex setup guide](https://learn.chatgpt.com/docs/extend/mcp?surface=cli), and [Claude Code setup guide](https://code.claude.com/docs/en/mcp).
