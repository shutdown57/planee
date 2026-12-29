# Planee Help Center coverage

Use this inventory when changing a user-facing workflow, role, control, or integration. Update the linked English and Persian procedures in the same change. Match the on-screen labels in each language and check the procedure with the role it describes, including failure or recovery behavior where it affects what the reader should do.

All articles, article data, and downloads require a valid Planee session. Sign-in, invitation, and reset pages provide inline instructions for their own recovery actions.

## Workflow inventory

| Workflow and audience | Owning source | Help in English and Persian | Verification |
| --- | --- | --- | --- |
| Sign in, choose a language before sign-in, recover from incorrect credentials, sign out | `web/app/pages/login.vue`, `web/app/components/SidebarAccountMenu.vue` | [Sign-in](/help/account#sign-in) | Help, Settings, Auth integration |
| Sign in with a company account, connect it to an existing account, sign out everywhere | `web/app/pages/login.vue`, `web/app/pages/settings.vue`, `web/app/composables/useCompanyAccount.ts`, `api/internal/app/sso.go` | [Sign-in](/help/account#sign-in) | Company sign-in, SSO integration |
| Accept workspace and project invitations, handle existing or wrong accounts, replace invalid links | `web/app/pages/invite.vue`, `api/internal/app/members.go` | [Join](/help/account#join) | Help, Workspace, Auth integration |
| Request a reset, handle delayed mail, replace a used or expired link, choose a new password | `web/app/pages/reset.vue`, `web/app/pages/login.vue`, `api/internal/app/auth.go` | [Password reset](/help/account#reset) | Help, Auth integration |
| Switch language, appearance, and calendar, and retain browser preferences | `web/app/pages/settings.vue`, `web/app/components/LanguageSwitcher.vue` | [Settings](/help/account#settings) | Settings, Localization |
| Choose the workspace that opens after sign-in, and recover when it is deleted or access is lost | `web/app/pages/settings.vue`, `web/app/composables/usePlanee.ts`, `api/internal/app/members.go` | [Settings](/help/account#settings), [Workspace](/help/projects#workspace) | Settings, Default workspace integration |
| Download the certificate of a server without a public one, check it, and trust it on Windows and Linux | `web/app/pages/help/[[topic]].vue`, `web/help/commands.ts`, `docs/offline.md` | [Certificate](/help/account#certificate) | Help |
| Select or create a workspace, or recover from empty workspace or project access | `web/app/pages/index.vue`, `web/app/layouts/default.vue`, `web/app/pages/w/[workspace]/index.vue` | [Workspace](/help/projects#workspace), [Join](/help/account#join), [Missing access](/help/permissions#missing) | Workspace, My Tasks, Platform Admin |
| View daily human and agent task activity in accessible workspace projects | `web/app/components/WorkspaceActivity.vue`, `api/queries/activity.sql` | [Workspace](/help/projects#workspace) | Workspace activity |
| Create a project as workspace Owner or Admin and assign a practice task | `web/app/pages/w/[workspace]/index.vue`, `web/app/components/TaskSheet.vue` | [Prepare](/help/first-project#prepare), [Create](/help/first-project#create), [Assign](/help/first-project#assign), [Verify](/help/first-project#verify) | Workspace |
| Join an existing project as a Contributor, find and update an assignment, verify activity | `web/app/components/AssignedTasksList.vue`, `web/app/components/TaskSheet.vue` | [Prepare](/help/first-task#prepare), [Find](/help/first-task#find), [Update](/help/first-task#update), [Verify](/help/first-task#verify) | Workspace |
| Choose a project tab, apply or reset assignee, priority, and label filters, find archived tasks | `web/app/pages/w/[workspace]/projects/[project].vue` | [Views and filters](/help/projects#views), [Restore](/help/tasks#restore) | Workspace, Help, Project integration |
| Edit a project, archive or restore it as Manager, understand read-only behavior | `web/app/pages/w/[workspace]/projects/[project].vue`, `api/internal/app/projects.go` | [Project settings and archive](/help/projects#archive) | Workspace, Project integration |
| Find active work by age, interpret unknown age and active periods, refresh or retry | `web/app/components/AgingWorkList.vue`, `api/queries/aging.sql` | [Aging work](/help/projects#aging) | Aging work, Aging integration |
| Create and edit tasks, dates, assignment, priority, status, labels, and archived state, and delete a task as Manager | `web/app/components/TaskSheet.vue` | [Task details](/help/tasks#details), [Archive and restore](/help/tasks#restore) | Workspace, Project integration |
| Reorder or move tasks with pointer or keyboard | `web/app/components/TaskBoard.vue` | [Kanban](/help/tasks#board) | Workspace, Project integration |
| Attach files to a task, open or download them, and delete them as the uploader or a Manager | `web/app/components/TaskAttachments.vue`, `api/internal/app/attachments.go` | [Attachments](/help/tasks#attachments) | Attachments, Attachments integration |
| Comment, mention teammates, inspect activity, recover from conflicting edits | `web/app/components/TaskSheet.vue` | [Comments and activity](/help/tasks#discussion), [Conflicting edits](/help/tasks#conflicts) | Workspace, Help, Project integration |
| Review workspace and account-wide assignments, date groups, missing assignments, and task drawer | `web/app/pages/my-tasks.vue`, `web/app/pages/w/[workspace]/my-tasks.vue`, `web/app/components/AssignedTasksList.vue` | [My Tasks](/help/find-work#my-tasks), [Task links](/help/find-work#links) | My Tasks, Workspace |
| Search accessible tasks by title or description and share a task link | `web/app/layouts/default.vue`, `api/queries/projects.sql` | [Search](/help/find-work#search), [Share a task](/help/find-work#links) | Help, Workspace, Project integration |
| Schedule inclusive calendar dates, change scales, find unscheduled tasks, use both calendars | `web/app/components/ProjectGantt.client.vue`, `web/app/components/CalendarDateInput.vue` | [Schedule dates](/help/schedule#dates) | Workspace, Localization |
| Add and remove dependencies, create and edit milestones, diagnose and resolve scheduling conflicts | `web/app/components/ProjectGantt.client.vue`, `api/internal/app/projects.go` | [Dependencies](/help/schedule#dependency), [Milestones](/help/schedule#milestone), [Schedule conflicts](/help/schedule#conflicts) | Workspace, Localization, Project integration |
| Use project chat and direct messages, read history, recover failed delivery and lost access | `web/app/pages/w/[workspace]/messages.vue`, `web/app/components/ChatThread.vue` | [Project chat](/help/messages#project-chat), [Direct messages](/help/messages#direct), [Delivery](/help/messages#delivery) | Workspace, Project integration |
| Open and mark notifications read, load older items, refresh after disconnect | `web/app/pages/inbox.vue`, `api/internal/app/realtime.go` | [Notifications](/help/inbox#read), [Live update recovery](/help/inbox#reconnect) | Workspace, Redesign, Project integration |
| Invite workspace and project members, resend and revoke invitations, change roles, remove access, inspect audit history | `web/app/components/MembershipPanel.vue`, `api/internal/app/members.go` | [Invite](/help/people#invite), [Membership and audit](/help/people#manage), [Roles](/help/permissions#roles) | Workspace, Project integration |
| Rename or delete a workspace, transfer ownership, recover a project without a Manager | `web/app/pages/w/[workspace]/people.vue`, `api/internal/app/members.go` | [Workspace settings](/help/people#workspace-settings), [Ownership and manager recovery](/help/people#recovery) | Project integration, Platform Admin |
| Assign, clear, or claim a project lead and understand the distinction from access | `web/app/pages/w/[workspace]/projects/[project].vue`, `api/internal/app/agent_admin.go`, `api/internal/app/agent_routes.go` | [Project lead](/help/people#lead), [Role limits](/help/permissions#roles) | Agents, Agent integration |
| Grant and revoke Platform Admin from the host and diagnose permission boundaries | `api/cmd/planee/main.go`, `api/internal/authz/policy.go`, `api/internal/app/platform_admin.go` | [Role reference](/help/permissions#roles), [Platform Admin](/help/permissions#platform), [Missing controls](/help/permissions#missing) | Platform Admin |
| Search accounts, invite people to an existing or new workspace, suspend, reactivate, sign out, reset passwords, and review these actions as Platform Admin | `web/app/pages/users.vue`, `api/internal/app/user_admin.go` | [Manage users](/help/permissions#users) | User management |
| Set the public address, company sign-in, and trusted proxies as Platform Admin, sign in again before saving, recover from wrong settings | `web/app/pages/system.vue`, `api/internal/app/system_settings.go`, `api/cmd/planee/main.go` | [System settings](/help/permissions#system) | System settings |
| Provision agents, change project-creation permission, grant project access, issue, rotate, revoke, or replace tokens | `web/app/components/WorkspaceAgents.vue`, `api/internal/app/agent_admin.go` | [Provisioning](/help/agents#provision), [Tokens](/help/agents#credentials) | Agents, Agent integration |
| Download and install the CLI for Linux or Windows, register MCP in Codex or Claude Code, configure profiles, link repositories, try a task, diagnose access | `docs/agents.md`, `api/cmd/planee-agent/main.go`, `web/help/commands.ts` | [Install](/help/agents#install), [Configure](/help/agents#configure), [Connect](/help/agents#connect), [Link](/help/agents#link), [First task](/help/agents#try), [Troubleshoot](/help/agents#troubleshoot) | Help, Agent integration |
| Install or update the Planee skill, claim and report work, draft and publish a backlog | `skills/planee/SKILL.md` | [Install](/help/skill#install), [Workflow](/help/skill#workflow), [Backlog](/help/skill#backlog), [Prompts](/help/skill#examples) | Help, Agent integration |
| Look up MCP tools, direct HTTP requests, batch and version limits, and safe retries | `api/internal/agentclient/mcp.go`, `api/openapi.json` | [MCP tools](/help/agent-reference#tools), [HTTP](/help/agent-reference#http), [Limits](/help/agent-reference#limits), [Retries](/help/agent-reference#retries) | Help, Agent integration |
| Browse Help, search and switch language, follow screen links, download reference files | `web/app/pages/help/[[topic]].vue` | Help Center entry point | Help |

## OpenAPI operations

The OpenAPI download supplies exact methods, schemas, limits, and errors. Group each operation under the Help procedure that explains its user-visible behavior. Operation IDs below are checked against the downloadable contract.

| Help | Operation IDs |
| --- | --- |
| [Sign-in](/help/account#sign-in) and [password reset](/help/account#reset) | `login` `logout` `me` `forgot` `reset` `ssoStatus` `ssoLogin` `ssoConnect` `ssoCallback` `ssoBackchannelLogout` |
| [Accept an invitation](/help/account#join) | `inviteInfo` `acceptInvite` |
| [Settings](/help/account#settings) | `setDefaultWorkspace` |
| [Workspaces and projects](/help/projects#workspace) and [project settings](/help/projects#archive) | `workspaces` `createWorkspace` `projects` `createProject` `project` `updateProject` `projectRevision` |
| [Workspace activity](/help/projects#workspace) | `workspaceActivity`, `workspaceMyActivity` (personal activity API) |
| [My Tasks](/help/find-work#my-tasks), [search](/help/find-work#search), and [aging](/help/projects#aging) | `myTasks` `workspaceMyTasks` `search` `agingWork` |
| [Tasks](/help/tasks#details), [Kanban](/help/tasks#board), and [comments](/help/tasks#discussion) | `tasks` `createTask` `task` `updateTask` `deleteTask` `moveTask` `addComment` |
| [Dependencies](/help/schedule#dependency) and [milestones](/help/schedule#milestone) | `addDependency` `removeDependency` `createMilestone` `updateMilestone` `removeMilestone` |
| [Notifications](/help/inbox#read), [reconnect](/help/inbox#reconnect), and [messages](/help/messages#direct) | `notifications` `readNotification` `events` `chatSocket` `conversations` `directChat` `history` `readChat` |
| [Invitations](/help/people#invite) | `listInvitations` `invite` `resendInvite` `revokeInvite` `p_listInvitations` `p_invite` `p_resendInvite` `p_revokeInvite` |
| [Membership and audit](/help/people#manage) | `workspacePeople` `updateWorkspaceMember` `removeWorkspaceMember` `workspaceAudit` `projectPeople` `updateProjectMember` `removeProjectMember` `projectAudit` |
| [Workspace settings](/help/people#workspace-settings), [recovery](/help/people#recovery), and [lead](/help/people#lead) | `updateWorkspace` `deleteWorkspace` `transferWorkspace` `recoveryProjects` `recoverProject` `setProjectLead` |
| [User management](/help/permissions#users) | `adminUsers` `suspendUser` `reactivateUser` `signOutUser` `resetUserPassword` `adminCreateWorkspace` `adminAudit` |
| [System settings](/help/permissions#system) | `systemSettings` `savePublicAddress` `saveCompanySignIn` `saveTrustedProxies` |
| [Agent provisioning](/help/agents#provision) and [tokens](/help/agents#credentials) | `workspaceAgents` `createAgent` `updateAgent` `issueAgentToken` `revokeAgentToken` `availableProjectAgents` `grantProjectAgent` `setProjectAgentGrants` |
| [Agent HTTP API](/help/agent-reference#http) | `agentMe` `agentProjects` `agentCreateProject` `agentProject` `agentClaimProject` `agentTasks` `agentBatchCreate` `agentTask` `agentClaimTask` `agentTaskStatus` |
| [Task attachments](/help/tasks#attachments) | `uploadAttachment` `openAttachment` `deleteAttachment` |
| [Agent attachments](/help/agent-reference#tools) | `agentAttachment` `agentAttachFile` |
| [Agent tasks, Kanban and activity](/help/agent-reference#tools) | `agentListProjectPeople` `agentBoardCards` `agentListTaskActivity` `agentCreateTask` `agentEditTask` `agentMoveTask` `agentAddTaskComment` `agentListAgingWork` |
| [Agent Gantt scheduling](/help/agent-reference#tools) | `agentListDependencies` `agentAddDependency` `agentRemoveDependency` `agentListMilestones` `agentCreateMilestone` `agentUpdateMilestone` `agentRemoveMilestone` |
| [Agent project settings, lead and audit](/help/agent-reference#tools) | `agentEditProject` `agentSetProjectLead` `agentListProjectAudit` |
| [Agent project chat](/help/agent-reference#tools) | `agentChatHistory` `agentSendChat` `agentMarkChatRead` |
| [Agent Contributor access](/help/agent-reference#tools) | `agentListInvites` `agentCreateInvite` `agentResendInvite` `agentRevokeInvite` `agentRemoveContributor` |

## Verification

- **Browser evidence** lives in `web/tests/help.spec.ts`, `web/tests/workspace.spec.ts`, `web/tests/aging.spec.ts`, `web/tests/attachments.spec.ts`, `web/tests/my-tasks.spec.ts`, `web/tests/settings.spec.ts`, `web/tests/localization.spec.ts`, `web/tests/redesign.spec.ts`, `web/tests/users.spec.ts`, `web/tests/company.spec.ts`, `web/tests/system.spec.ts`, and `web/tests/agents.spec.ts`.
- **Integration evidence** lives in `api/internal/app/integration_test.go`, `api/internal/app/aging_test.go`, `api/internal/app/attachments_test.go`, `api/internal/app/aging_migration_test.go`, `api/internal/app/my_tasks_test.go`, `api/internal/app/platform_admin_test.go`, `api/internal/app/user_admin_test.go`, `api/internal/app/sso_test.go`, `api/internal/app/system_settings_test.go`, and `api/internal/app/agents_test.go`. Review the translated procedure and exercise the changed actions and recovery states even when existing tests cover only part of the workflow.
- **Agent contract evidence** includes the built stdio workflow in `api/internal/app/agent_stdio_test.go` and schema checks in `api/internal/agentapi/contract_test.go`. The [agent setup and verification guide](agents.md) lists the client skill scenarios.
- Run `npm --prefix web run test:help` for bilingual structure, internal links, screen links, routes, and integration inventory checks. Run `make verify` for generated output, private downloads, role workflows, and browser accessibility in the isolated stack.
- Use task-focused, numbered instructions, role prerequisites, and a result the reader can verify. Keep onboarding exercises, support procedures, and lookup material easy to find. [Diátaxis](https://diataxis.fr/), [Google’s procedure guidelines](https://developers.google.com/style/procedures), [W3C WCAG 2.2](https://www.w3.org/TR/WCAG22/), [GitLab documentation workflow](https://docs.gitlab.com/development/documentation/workflow/)

## Expanded agent project workflow

| Human workflow | Agent coverage and grant | Verification |
| --- | --- | --- |
| Task list, search, detail, activity, create, edit, assignment, archive, restore | Task read tools and `create_task`, `update_task`; tasks grant for writes | HTTP contract, built adapter, task-sheet browser workflow |
| Kanban status and rank | `list_board_cards`, `move_task`; tasks grant for moves | Built adapter checks persisted anchor order, browser observes changes |
| Gantt dates, dependencies, milestones | Task edits and dependency and milestone tools; tasks grant for writes | Built adapter checks nullable dates, stale revisions, and cycles; browser observes chart updates |
| Task comments and mentions | `add_task_comment`; tasks grant | Built adapter checks attribution and replay |
| Task attachments | `get_task`, `get_attachment`; `attach_file` with the tasks grant. Deleting stays with people | Built adapter checks upload, replay, reading, and links to other files |
| Project chat and read state | Project message tools; chat grant | Built adapter, browser message delivery |
| Aging, settings, archive, lead, audit | Aging read tool; separate settings and audit grants | Built adapter checks archive and restore, lead, audit |
| Project Contributor invitations and access removal | Invitations and membership grants independently | Built adapter checks membership, replay, revocation, and delivery |
| Role and agent authorization management | Human Project Manager manages agent grants, agent membership, and human Manager roles | Browser grant controls and server permission checks |
| Workspace setup, token administration and private DMs | Existing human workflow | Existing authorization and workspace tests |
