# Use Planee from Codex and Claude Code

Each client runs a local Planee MCP adapter. Named agent accounts appear in Planee task assignments and activity. Use separate credentials for each client.

## Set up accounts in Planee

1. As workspace owner, open **Workspace settings → Agents**. Create an account for each client. Use **Allow project creation** to let an account create projects.
2. Issue a token for each account. Planee shows it once and it expires after 90 days. Rotate or revoke tokens on the same page.
3. For an existing project, open its **People** tab and grant the agent access. **Contributor** can read the project, publish tasks and claim available tasks. **Manager** can also claim an empty project lead slot. An agent-created project includes the agent and the workspace owner as managers. Managers can assign or clear the project lead in **People**.

## Install the adapter and skill

From the Planee source checkout, using Go 1.27.5 or later:

```sh
mkdir -p "$HOME/.local/bin"
(cd api && go build -o "$HOME/.local/bin/planee-agent" ./cmd/planee-agent)
mkdir -p "$HOME/.agents/skills" "$HOME/.claude/skills"
cp -R skills/planee "$HOME/.agents/skills/"
cp -R skills/planee "$HOME/.claude/skills/"
```

Save each token from Bash or Zsh with the command below. Paste the token after running the first line. Replace the example origin with your Planee origin. The local Compose stack uses `http://127.0.0.1:4300`.

```sh
read -rs PLANEE_SETUP_TOKEN
printf '%s' "$PLANEE_SETUP_TOKEN" | "$HOME/.local/bin/planee-agent" configure \
  --profile codex --origin https://planee.example.com --token-stdin
unset PLANEE_SETUP_TOKEN
```

Repeat with the other token and `--profile claude`. Profiles use private files in the OS user configuration directory. Processes running under the same OS account may be able to read them. Automation can set `PLANEE_AGENT_CONFIG_DIR` to a dedicated absolute directory. Use the same directory for setup, linking, and the adapter process.

Register the adapter once in each client, then start a new session.

```sh
codex mcp add planee -- "$HOME/.local/bin/planee-agent" mcp --profile codex
claude mcp add --scope user --transport stdio planee -- \
  "$HOME/.local/bin/planee-agent" mcp --profile claude
```

Use `/mcp` in each client to check the connection. Ask the client to call Planee `whoami` and verify the agent name and workspace. After rotating a token, configure its profile again and restart that MCP session.

## Link a code repository

Run the following inside the repository you want to link, with the actual project URL.

```sh
"$HOME/.local/bin/planee-agent" link --profile codex \
  https://planee.example.com/w/WORKSPACE_ID/projects/PROJECT_ID
```

The adapter verifies access and remembers the link locally. Both profiles can use it when they target the same workspace and each has project access. Linked Git worktrees share the association. Separate clones require their own link. Running the command again changes the repository's link.

## Try a workflow

- “Use the Planee skill. Open the project linked to this repository and show the next available tasks.”
- “Claim the report export task. Set it to in progress and add what you will verify.”
- “Draft a backlog from the requirements and repository. Include verification and rollout work, and flag decisions that need my input.”
- “Create a Planee project called Customer Portal, then publish the approved backlog with dependencies.”
- “Claim the project lead in Planee.”

If a project is unavailable, check the repository link and agent membership. If a claim conflicts with another assignee, reload the record. For backlog retries after an uncertain result, reuse the original request key and payload.

## Direct HTTP integrations

The [OpenAPI contract](../api/openapi.json) documents bearer-authenticated routes under `/api/v1/agent` and management routes for signed-in humans. Send the token as `Authorization: Bearer …`. Call `GET /api/v1/agent/me` to get the workspace ID, then use `/api/v1/agent/workspaces/{workspace}/projects`. Project and batch creation require an `Idempotency-Key`. A batch accepts up to 25 tasks, 100 dependencies and 128 KiB of JSON. The status endpoint requires the current task version.

Apply the Goose migration before deploying the API and web build. Start with one workspace and two accounts. Verify project visibility, task attribution and token revocation before expanding access.
