# Planee Help Center coverage

Use this inventory when shipping a change to a user-facing route, permission, or integration. Update the linked article in English and Persian in the same change and exercise the changed procedure with the role it describes. Verify actual UI labels and expected results. A valid Planee session is required for help pages, article data, and downloads.

| App surface or capability | Owning source | Help in both languages |
| --- | --- | --- |
| Home, workspace selection, empty access | `web/app/pages/index.vue` | [Projects and workspaces](/help/projects#workspace), [Join](/help/account#join) |
| Sign-in, wrong credentials, forgot password | `web/app/pages/login.vue` | [Sign-in](/help/account#sign-in), [Password reset](/help/account#reset) |
| Workspace and project invitation, existing accounts, wrong account and expired links | `web/app/pages/invite.vue` | [Join](/help/account#join) |
| Password change through a recovery link | `web/app/pages/reset.vue` | [Password reset](/help/account#reset) |
| Language, appearance, persistence, sign-out | `web/app/pages/settings.vue` | [Settings](/help/account#settings), [Sign-out](/help/account#sign-in) |
| All assignments, due-date groups, task links | `web/app/pages/my-tasks.vue` | [My Tasks](/help/find-work#my-tasks), [Task links](/help/find-work#links) |
| Notifications, older items, read status, reconnect | `web/app/pages/inbox.vue` | [Notifications](/help/inbox#read), [Reconnect](/help/inbox#reconnect) |
| Project creation, project index, archived projects | `web/app/pages/w/[workspace]/index.vue` | [First project](/help/first-project#create), [Archive](/help/projects#archive) |
| Workspace settings, membership, audit, ownership transfer and manager recovery, agent administration | `web/app/pages/w/[workspace]/people.vue` | [People](/help/people#manage), [Recovery](/help/people#recovery), [Agent provisioning](/help/agents#provision), [Credentials](/help/agents#credentials) |
| Direct messages and participant access | `web/app/pages/w/[workspace]/messages.vue` | [Direct messages](/help/messages#direct), [Delivery](/help/messages#delivery) |
| Project views, filters, project chat and People tab, settings and project lead | `web/app/pages/w/[workspace]/projects/[project].vue` | [Views and filters](/help/projects#views), [Chat](/help/messages#project-chat), [Invitations](/help/people#invite), [Lead](/help/people#lead), [Archive](/help/projects#archive) |
| Task creation, fields, assignment, archive and restore, comments, mentions, activity and version conflict | `web/app/components/TaskSheet.vue` | [Task details](/help/tasks#details), [Discussion](/help/tasks#discussion), [Restore](/help/tasks#restore), [Conflicts](/help/tasks#conflicts) |
| Kanban status and ordering with pointer or keyboard | `web/app/components/TaskBoard.vue` | [Board](/help/tasks#board) |
| Inclusive dates, scales, unscheduled tasks, dependency and milestone lifecycle, calendar and conflicts | `web/app/components/ProjectGantt.client.vue` | [Dates](/help/schedule#dates), [Dependencies](/help/schedule#dependency), [Milestones](/help/schedule#milestone), [Conflicts](/help/schedule#conflicts) |
| Active workspace navigation and task search by title or description | `web/app/layouts/default.vue` | [Workspace](/help/projects#workspace), [Search](/help/find-work#search) |
| Workspace and project permissions, platform administration and private access | `api/internal/authz/policy.go`, `api/internal/app/platform_admin.go` | [Roles](/help/permissions#roles), [Platform Admin](/help/permissions#platform), [Missing controls](/help/permissions#missing) |
| Agent CLI install, token profiles, connections, repository linking and task claim | `docs/agents.md`, `api/cmd/planee-agent/main.go` | [Agent tutorial](/help/agents#install), [Profile](/help/agents#configure), [First task](/help/agents#try), [Troubleshooting](/help/agents#troubleshoot) |
| Planee skill workflow, drafting, publishing, and sample prompts | `skills/planee/SKILL.md` | [Install](/help/skill#install), [Workflow](/help/skill#workflow), [Backlog](/help/skill#backlog), [Prompts](/help/skill#examples) |
| MCP tool catalog, bearer HTTP API, batch and retries | `api/internal/agentclient/mcp.go`, `api/openapi.json` | [Tools](/help/agent-reference#tools), [HTTP](/help/agent-reference#http), [Limits](/help/agent-reference#limits), [Retries](/help/agent-reference#retries) |

Run `npm --prefix web run test:help` for bilingual content, route and MCP inventory checks. After generating the static site, run `npm --prefix web run test:help -- --build` to verify private build output and check that the public build contains no articles, commands, or help downloads. Run the Playwright help suite against the generated app to check navigation, session failures, localization, search, and accessibility.
