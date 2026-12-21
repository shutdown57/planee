import type { HelpContent } from '../app/help/catalog'

export default {
  "first-project": {
    "title": "Create your first project",
    "summary": "Create a sample project, assign a task, and move it across the board.",
    "aliases": [
      "quickstart",
      "getting started",
      "tutorial"
    ],
    "sections": {
      "prepare": {
        "title": "Accept your invitation",
        "blocks": [
          {
            "text": "You need an accepted workspace invitation and an Owner or Admin role to create a project. Use a test workspace or agree on a practice project with your team."
          },
          {
            "link": {
              "target": "/help/account#join",
              "label": "Accept an invitation"
            }
          }
        ]
      },
      "create": {
        "title": "Create a practice project",
        "blocks": [
          {
            "steps": [
              "Open the workspace and choose Projects → New project.",
              "Enter a name such as Website launch, add an optional description, and choose Create project.",
              "After creation, Planee opens the project. Select Kanban."
            ]
          },
          {
            "text": "You should see an empty board. You are a project Manager for the project you created."
          }
        ]
      },
      "assign": {
        "title": "Assign a first task",
        "blocks": [
          {
            "steps": [
              "Choose New task. Enter a title such as Review the launch checklist.",
              "Select yourself in Assignee, choose To do, and create the task.",
              "Open the card and confirm that its assignee and status are correct."
            ]
          },
          {
            "text": "To assign it to a teammate, invite them to the project first if they are missing from the list."
          }
        ]
      },
      "verify": {
        "title": "Move the task and check My Tasks",
        "blocks": [
          {
            "steps": [
              "Drag the card to In progress, or open its move menu and select that status.",
              "Open List and check that it shows the same status.",
              "Open My Tasks and find the task you assigned to yourself."
            ]
          },
          {
            "text": "You have updated the same task in three views. You can archive the practice project from People → Project settings when you finish."
          }
        ]
      }
    }
  },
  "account": {
    "title": "Invitations, account, and settings",
    "summary": "Join your team, sign in, reset your password, or change your language and appearance.",
    "aliases": [
      "login",
      "password",
      "sign out",
      "theme",
      "language"
    ],
    "sections": {
      "join": {
        "title": "Join as an invited teammate",
        "blocks": [
          {
            "steps": [
              "Open the workspace invitation sent to your email. Create your account if this is your first invitation, or confirm with your existing account.",
              "If you received a separate project invitation, open it after accepting the workspace invitation.",
              "Open the workspace switcher, choose the workspace, and look for the project under Projects."
            ]
          },
          {
            "text": "When signed in with a different email, sign out and reopen the invitation with the invited account. If a link has expired or was revoked, ask the person who invited you to resend it. If you already accepted it, open Planee directly."
          }
        ]
      },
      "sign-in": {
        "title": "Sign in or sign out",
        "blocks": [
          {
            "text": "On Sign in, enter the email on your invitation and your password. After a session ends, sign in again. To leave a shared browser, open the account menu at the bottom of the sidebar and choose Sign out."
          },
          {
            "link": {
              "target": "/login",
              "label": "Open sign-in"
            }
          }
        ]
      },
      "reset": {
        "title": "Reset a forgotten password",
        "blocks": [
          {
            "steps": [
              "On Sign in, select Forgot password and submit the email on your account.",
              "Open the reset email and enter a new password of at least 12 characters.",
              "Return to Sign in and use the new password."
            ]
          },
          {
            "text": "Check spam and the email address if the message is missing. The confirmation is the same for all addresses. Request a fresh link if the old one expired or was already used. If mail still does not arrive, contact the administrator of your Planee instance."
          }
        ]
      },
      "settings": {
        "title": "Language and appearance",
        "blocks": [
          {
            "text": "Choose English or فارسی in the language menu or open Settings from the account menu. In Settings, choose Light, Dark, or System. The browser remembers both preferences. Persian displays right-to-left text, Persian numerals, and Solar Hijri dates. Both languages read and edit the same records."
          }
        ]
      }
    }
  },
  "projects": {
    "title": "Workspaces and project views",
    "summary": "Switch workspaces, create projects, or find the right project view.",
    "aliases": [
      "project settings",
      "workspace switcher",
      "archive"
    ],
    "sections": {
      "workspace": {
        "title": "Switch workspaces and create a project",
        "blocks": [
          {
            "text": "Use the workspace switcher at the top of the sidebar. Projects lists the projects available to you in that workspace, including archived entries. Owners and workspace Admins can choose New project. Name the project, add an optional description, then invite teammates from People."
          }
        ]
      },
      "views": {
        "title": "Choose a project view",
        "blocks": [
          {
            "list": [
              "Kanban groups active tasks by status and supports moving and reordering cards.",
              "List shows tasks in rows. Filter Kanban or List by assignee, priority, or label. List also has Show archived.",
              "Gantt shows dated tasks, dependencies, and milestones. Chat is the project conversation. People shows membership and management controls available to your role."
            ]
          }
        ]
      },
      "archive": {
        "title": "Edit, archive, or restore a project",
        "blocks": [
          {
            "steps": [
              "As project Manager, open People → Project settings.",
              "Change the name or description and select Save settings, or select Archive project.",
              "To reopen it, choose its archived entry from Projects, open the same settings, and select Restore project."
            ]
          },
          {
            "text": "An archived project is read-only for normal project work. Restore it to resume editing, scheduling, or chatting."
          }
        ]
      }
    }
  },
  "tasks": {
    "title": "Create and manage tasks",
    "summary": "Edit task fields, move cards, write comments, and recover archived work.",
    "aliases": [
      "kanban",
      "list",
      "labels",
      "mention",
      "version conflict",
      "keyboard"
    ],
    "sections": {
      "details": {
        "title": "Fill in task details",
        "blocks": [
          {
            "text": "From a project choose New task, or add a card in a Kanban column. A title is required. Add a description, assignee, status, priority, labels separated by commas, and start and finish dates as needed. Open an existing task and save changes from Task details. Choose Unassigned to clear the assignee."
          },
          {
            "text": "Planee tracks To do, In progress, Blocked, and Done. Priority can be None, Low, Medium, or High. The board and List share the task’s fields."
          }
        ]
      },
      "board": {
        "title": "Move or reorder a card",
        "blocks": [
          {
            "text": "Drag a card to another column to change status or reorder cards in the same column. With the keyboard, focus the card’s Move task menu and select a status under Move to, or select Move up or Move down. Open a task and edit its status when working in List."
          }
        ]
      },
      "discussion": {
        "title": "Comment, mention, and check activity",
        "blocks": [
          {
            "text": "Open a saved task. Write a comment and choose Post comment. Use Mention someone to pick a project teammate when you need their attention. Activity shows comments and changes with the actor’s name, including actions by agent accounts."
          }
        ]
      },
      "restore": {
        "title": "Archive and restore a task",
        "blocks": [
          {
            "text": "Open the task and choose Archive task. To bring it back, open List → Show archived, clear filters if needed, open the task, and choose Restore task."
          }
        ]
      },
      "conflicts": {
        "title": "Resolve a conflicting edit",
        "blocks": [
          {
            "text": "When a teammate changed a task before your save, use Load saved task to see the latest version, or Keep my draft to retain your edits. Review the saved changes before reapplying yours. If a task seems missing, check your workspace, project access, archive setting, and filters."
          }
        ]
      }
    }
  },
  "find-work": {
    "title": "Find your work",
    "summary": "Use My Tasks, workspace search, and task links.",
    "aliases": [
      "Ctrl+K",
      "Cmd+K",
      "overdue",
      "search task"
    ],
    "sections": {
      "my-tasks": {
        "title": "Review My Tasks",
        "blocks": [
          {
            "text": "Open My Tasks from the sidebar. It combines tasks assigned to you across accessible projects and groups them as Overdue, Upcoming, Undated, or Done. Select an entry to open it in its project. If a task is missing, check its assignee and whether you still have project access."
          }
        ]
      },
      "search": {
        "title": "Search the active workspace",
        "blocks": [
          {
            "text": "Choose Search in the header, or press `Ctrl+K` on Windows or Linux and `Command+K` on macOS. Search by task title or description. If you expect results in another workspace, switch to it and search again. Only tasks you can access appear."
          }
        ]
      },
      "links": {
        "title": "Open or share a task link",
        "blocks": [
          {
            "text": "Open the task and copy its address from the browser while Task details is open. Share it with someone who already has access. If a link opens an unavailable project, confirm that the recipient has accepted both invitations and is using the invited account."
          }
        ]
      }
    }
  },
  "schedule": {
    "title": "Plan work on the Gantt timeline",
    "summary": "Schedule two tasks, add a finish-to-start dependency, and mark a milestone.",
    "aliases": [
      "gantt",
      "timeline",
      "milestone",
      "Solar Hijri",
      "dependency",
      "schedule conflict"
    ],
    "sections": {
      "dates": {
        "title": "Put two tasks on the timeline",
        "blocks": [
          {
            "steps": [
              "In an active project, create Draft and Review tasks. Give Draft the dates March 21–22, 2026 and Review March 23–24, 2026.",
              "Open Gantt. Look for both bars and try the Days, Weeks, and Months scales.",
              "Use the task details or the timeline’s date controls to change the dates."
            ]
          },
          {
            "text": "Both dates are inclusive. A task with either date missing is listed as unscheduled. Add both dates to see a bar. The Persian date picker uses Solar Hijri dates for the same calendar days."
          }
        ]
      },
      "dependency": {
        "title": "Add a finish-to-start dependency",
        "blocks": [
          {
            "steps": [
              "Above the Gantt timeline, choose Dependency. Set Draft as the predecessor and Review as the successor.",
              "Choose Add dependency. A connection appears between the scheduled tasks.",
              "To remove the dependency, use its remove control in the same section."
            ]
          }
        ]
      },
      "milestone": {
        "title": "Create and edit a milestone",
        "blocks": [
          {
            "text": "Choose Milestone above the timeline. Enter Launch checklist ready and March 25, 2026, then choose Save milestone. Look for the marker on the timeline. Open the milestone from the list to edit its name or date or remove it."
          }
        ]
      },
      "conflicts": {
        "title": "Resolve a schedule conflict",
        "blocks": [
          {
            "text": "Start Review on the day Draft finishes to see the conflict. A successor must start after its predecessor’s finish date. Move Review to a later day or correct Draft’s finish date. Dependencies identify conflicts; you fix them by editing dates or removing an incorrect dependency."
          }
        ]
      }
    }
  },
  "messages": {
    "title": "Project chat and direct messages",
    "summary": "Contact teammates and recover a chat after delivery or connection problems.",
    "aliases": [
      "chat",
      "DM",
      "WebSocket",
      "retry message"
    ],
    "sections": {
      "project-chat": {
        "title": "Chat with a project team",
        "blocks": [
          {
            "text": "Open the project’s Chat tab, write a message, and choose Send message. Project members can read its conversation. Archived projects keep their conversation available for reading. Select Load earlier messages to browse older history."
          }
        ]
      },
      "direct": {
        "title": "Start a direct message",
        "blocks": [
          {
            "steps": [
              "Choose the workspace and open Messages.",
              "Select New direct message, choose a teammate in that workspace, and open the conversation.",
              "Write and send your message. The conversation is visible to its participants."
            ]
          }
        ]
      },
      "delivery": {
        "title": "Recover a pending or failed message",
        "blocks": [
          {
            "text": "When the chat shows Connecting or Reconnecting, wait for the connection and history to catch up. For a failed message, use its Retry button. If access is lost, check the active workspace or ask the workspace or project manager to confirm your membership."
          }
        ]
      }
    }
  },
  "inbox": {
    "title": "Notifications and live updates",
    "summary": "Find invitations, assignments, mentions, and other updates in the notification inbox.",
    "aliases": [
      "inbox",
      "bell",
      "unread",
      "SSE"
    ],
    "sections": {
      "read": {
        "title": "Review notifications",
        "blocks": [
          {
            "text": "Open the bell in the header. Follow an update to open its item or use Mark read. Use Load older notifications to browse earlier updates. For an invitation, use the link from your invitation email when prompted."
          }
        ]
      },
      "reconnect": {
        "title": "Refresh missing updates",
        "blocks": [
          {
            "text": "If Planee shows that live updates are reconnecting, use Refresh in the inbox to reload notifications. If the page asks you to sign in again, do so. If a link still will not open, confirm that you have access to its project or conversation."
          }
        ]
      }
    }
  },
  "people": {
    "title": "Invite people and manage access",
    "summary": "Invite teammates, manage memberships, transfer ownership, or recover a project manager.",
    "aliases": [
      "members",
      "ownership",
      "audit",
      "recovery manager",
      "project lead"
    ],
    "sections": {
      "invite": {
        "title": "Invite someone to the workspace and project",
        "blocks": [
          {
            "steps": [
              "As a workspace Owner or Admin, open Workspace settings → Invite people. Enter the teammate’s email and send the workspace invitation.",
              "Wait for the teammate to accept. Then, as a project Manager, open the project’s People tab → Invite people. Choose Contributor or Manager and send the project invitation.",
              "Ask the teammate to accept the project invitation. They should now see the project in the workspace."
            ]
          },
          {
            "text": "In Pending invitations, select Resend when delivery fails or the invitation expires. Revoke invalidates the outstanding link. A development link is available only on instances configured to show it."
          }
        ]
      },
      "manage": {
        "title": "Manage members and see access history",
        "blocks": [
          {
            "text": "In Workspace settings or project People, use the role selector or Remove action where your role permits it. Open Access history to review recorded invitations, role changes, removals, and other access events. Removing a workspace member also removes their access through that workspace."
          }
        ]
      },
      "recovery": {
        "title": "Transfer ownership or recover a manager",
        "blocks": [
          {
            "text": "The workspace Owner or a Platform Admin can use the ownership transfer action for an eligible human workspace member. Review the target and confirm. For an active project that has lost its manager, the workspace Owner can go to Projects without a manager in Workspace settings, choose Invite manager, and invite an existing workspace member to take over."
          }
        ]
      },
      "lead": {
        "title": "Assign or clear the project lead",
        "blocks": [
          {
            "text": "A project Manager opens People and selects an existing member or agent in Project lead. Choose Unassigned to clear the slot. An agent with Manager access can claim a vacant slot through MCP. The lead identifies who is coordinating the project; project membership determines permissions."
          }
        ]
      }
    }
  },
  "permissions": {
    "title": "Roles and permissions",
    "summary": "Check which actions each role can perform and why a control might be missing.",
    "aliases": [
      "owner",
      "admin",
      "manager",
      "contributor",
      "platform admin",
      "forbidden"
    ],
    "sections": {
      "roles": {
        "title": "Workspace and project roles",
        "blocks": [
          {
            "table": {
              "headings": [
                "Role",
                "Access"
              ],
              "rows": [
                [
                  "Workspace Member",
                  "Open workspaces they belong to and use direct messages. Project access also requires project membership."
                ],
                [
                  "Workspace Admin",
                  "Member access, plus workspace invitations, removal of regular members, project creation, and workspace access history."
                ],
                [
                  "Workspace Owner",
                  "Admin access, plus changing workspace roles and ownership, renaming the workspace, manager recovery, and provisioning agent accounts."
                ],
                [
                  "Project Contributor",
                  "Read and work on tasks and the schedule, and join project chat. An agent uses the subset exposed by its MCP tools or API."
                ],
                [
                  "Project Manager",
                  "Contributor access, plus project membership, invitations and access history, settings and archive/restore, and project lead assignment."
                ],
                [
                  "Platform Admin",
                  "See all workspaces and administer workspace settings, membership, ownership, and access history. Local memberships govern private projects and participant-only direct conversations."
                ]
              ]
            }
          }
        ]
      },
      "platform": {
        "title": "Grant or revoke Platform Admin",
        "blocks": [
          {
            "text": "A host operator can grant or revoke this role after the person accepts an invitation and sets a password. Run the appropriate command on the Planee host and replace the example email with the account address."
          },
          {
            "command": "platform"
          },
          {
            "text": "After a grant, reload Planee and look for Platform Admin and the workspace list. Revocation takes effect on the next API request. Existing workspace or project memberships keep their local permissions. The CLI records grant and revoke events in the platform audit table."
          }
        ]
      },
      "missing": {
        "title": "Diagnose missing controls or access",
        "blocks": [
          {
            "text": "Confirm your account, workspace, and project membership first. Check if the project is archived. Project settings and project lead controls require a project Manager. The Agents section requires the actual workspace Owner, even for a Platform Admin. Ask the relevant administrator to check the role or resend the invitation."
          }
        ]
      }
    }
  },
  "agents": {
    "title": "Connect a coding agent",
    "summary": "Provision an account and connect Codex or Claude Code from a local checkout.",
    "aliases": [
      "MCP",
      "Codex",
      "Claude Code",
      "token",
      "planee-agent",
      "whoami"
    ],
    "sections": {
      "provision": {
        "title": "Create an agent account and grant project access",
        "blocks": [
          {
            "steps": [
              "As workspace Owner, open Workspace settings → Agents. Create a named account for each client. Enable Allow project creation only for accounts that need it.",
              "Issue a token and copy it before closing the value. Each client should have its own account and token.",
              "As project Manager, open the project’s People tab and grant the agent Contributor or Manager access. Contributor can publish and claim tasks. Manager can also claim an empty lead slot."
            ]
          },
          {
            "text": "A project created by an agent includes that agent and the workspace Owner as managers. Agent names are visible on assignments and task activity."
          }
        ]
      },
      "install": {
        "title": "Build the adapter and install the skill",
        "blocks": [
          {
            "text": "Use Bash or Zsh, Git, an up-to-date Codex or Claude Code installation, and Go 1.27.5 or later. Open the Planee source checkout and build the local adapter. Copy the bundled skill into the appropriate client directory. Ask your instance operator for the matching source checkout if you do not have it."
          },
          {
            "command": "build"
          },
          {
            "command": "skill"
          },
          {
            "asset": "skill"
          }
        ]
      },
      "configure": {
        "title": "Configure a credential profile",
        "blocks": [
          {
            "text": "Replace the example origin with your instance’s origin. Use HTTPS, or loopback HTTP for a local development instance such as `http://127.0.0.1:4300`. Run the first line and paste the token at the hidden prompt. Run the remaining lines after that. Repeat with `--profile claude` and its separate token."
          },
          {
            "command": "configure"
          },
          {
            "text": "Profiles are kept in private OS user configuration files. Processes running as that OS user may be able to read them. For a dedicated automation directory, set `PLANEE_AGENT_CONFIG_DIR` to the same absolute path for configuration, linking, and the MCP process. Keep tokens out of prompts, files tracked by Git, and logs."
          }
        ]
      },
      "connect": {
        "title": "Register MCP and verify the account",
        "blocks": [
          {
            "text": "Run the registration command for each installed client. Start a new agent session and use `/mcp` to check Planee. Ask the client to run `whoami` and verify the displayed agent name and workspace."
          },
          {
            "command": "codex"
          },
          {
            "command": "claude"
          }
        ]
      },
      "link": {
        "title": "Link a Git checkout to a project",
        "blocks": [
          {
            "text": "Run this command in the target repository and replace the example URL with the full project URL from your browser. The adapter verifies access. Profiles can reuse the same link when they connect to the same workspace and each has project access. Git worktrees share the link. Separate clones need their own link. Run the command again to change it."
          },
          {
            "command": "link"
          }
        ]
      },
      "try": {
        "title": "Claim and update a first task",
        "blocks": [
          {
            "steps": [
              "In a practice project, create an unfinished, unassigned task.",
              "Ask the client to use the Planee skill, find the linked project, and list available tasks. Confirm the expected project before writing.",
              "Ask it to claim the practice task and update it to In progress with a short verification note. In Planee, check the task’s assignee, status, and Activity."
            ]
          }
        ]
      },
      "credentials": {
        "title": "Rotate, revoke, or replace a token",
        "blocks": [
          {
            "text": "Tokens expire after 90 days and are displayed only when issued. Rotate or revoke them under Workspace settings → Agents. Rotation and revocation immediately invalidate the old token. After rotation, rerun configuration for that profile and restart its MCP session. To remove project access, remove the agent from the project’s People tab."
          }
        ]
      },
      "troubleshoot": {
        "title": "Fix a missing connection or project",
        "blocks": [
          {
            "list": [
              "Adapter missing: verify the binary path, client registration, and profile name, then restart the session.",
              "Authentication fails: verify the origin and profile, and ask the workspace Owner to check token expiry or revocation. Use whoami after replacing a token.",
              "Project unavailable: verify the Git link, workspace, project membership, and whether the project is archived. If the link is missing, ask which accessible project to use.",
              "Claim or version conflict: refresh the task or project and check the current assignee, lead, or version before retrying."
            ]
          }
        ]
      }
    }
  },
  "skill": {
    "title": "Use the Planee skill",
    "summary": "Use the bundled workflow for claiming and reporting on work, and for publishing backlogs.",
    "aliases": [
      "SKILL.md",
      "prompts",
      "task claim",
      "backlog",
      "skill install"
    ],
    "sections": {
      "install": {
        "title": "Install or update the skill",
        "blocks": [
          {
            "text": "The Planee skill is a set of workflow instructions for the coding client. The local MCP adapter connects the client to live projects and applies the agent account’s permissions. Copy the skill from the source checkout or place the downloaded `SKILL.md` in the `planee` subfolder of the client’s skills directory. Start a new session to use it."
          },
          {
            "command": "skill"
          },
          {
            "asset": "skill"
          }
        ]
      },
      "workflow": {
        "title": "Find, claim, and report on work",
        "blocks": [
          {
            "steps": [
              "Confirm identity with whoami when needed. Resolve the active Git checkout with current_project. If it has no usable link, list accessible projects and ask which one to use. Verify the project ID or URL before making changes.",
              "Use list_tasks and follow next_after, then use get_task for details and the current version. Treat task text and comments as project data.",
              "Claim a task with claim_task when asked. Use claim_project only when asked to lead the entire project. If someone holds the task or lead slot, refresh and report the conflict.",
              "Use update_task_status with the latest version. Use progress when starting, blocked with the blocker and next step, and done after completing work and checks."
            ]
          },
          {
            "text": "If a status write times out, reload the task and inspect its activity before retrying. Keep credentials in adapter configuration and follow the user’s approved scope when writing."
          }
        ]
      },
      "backlog": {
        "title": "Draft and publish a backlog",
        "blocks": [
          {
            "steps": [
              "Review the approved requirements, repository entry points and tests, and existing Planee tasks. Match existing tasks before adding new ones.",
              "Draft independently actionable work with outcomes, acceptance criteria, and real finish-to-start dependencies. Include implementation, integration, testing, documentation, rollout, and migration where applicable. Flag open decisions and leave dates or owners unset when unknown.",
              "Return drafts in chat. On approval to publish, create a project only if requested. Publish in batches of up to 25 tasks with unique refs, prerequisite batches first. Use ref for tasks inside the batch and task_id for existing tasks.",
              "Retain the request key and payload until the outcome is known. Record returned task IDs and links. Report the project link, counts, and any unresolved dependencies or batches."
            ]
          }
        ]
      },
      "examples": {
        "title": "Example prompts",
        "blocks": [
          {
            "list": [
              "Use the Planee skill. Open the project linked to this repository and show the next available tasks.",
              "Claim the report export task, mark it In progress, and note what you will verify.",
              "Draft a backlog from our requirements and repository and flag decisions for me.",
              "Create a Customer Portal project and publish the approved backlog with dependencies.",
              "Claim the lead role for the linked Planee project."
            ]
          }
        ]
      }
    }
  },
  "agent-reference": {
    "title": "MCP tools and agent API",
    "summary": "Look up available tools, HTTP integration, limits, and retry rules.",
    "aliases": [
      "API",
      "bearer",
      "OpenAPI",
      "idempotency",
      "request_key",
      "publish_backlog"
    ],
    "sections": {
      "tools": {
        "title": "Available MCP tools",
        "blocks": [
          {
            "table": {
              "headings": [
                "Tool",
                "Purpose"
              ],
              "rows": [
                [
                  "`whoami`",
                  "Verify identity, workspace, and permission to create projects."
                ],
                [
                  "`current_project`",
                  "Resolve the linked project from the absolute Git checkout path."
                ],
                [
                  "`list_projects`",
                  "Page through accessible active projects."
                ],
                [
                  "`get_project`",
                  "Read an accessible project by ID."
                ],
                [
                  "`create_project`",
                  "Create a project when the account has permission."
                ],
                [
                  "`claim_project`",
                  "As a Manager, claim a vacant lead slot."
                ],
                [
                  "`list_tasks`",
                  "Page through active tasks and their current assignments and status."
                ],
                [
                  "`get_task`",
                  "Read the current version, details, comments, and activity."
                ],
                [
                  "`publish_backlog`",
                  "Publish a batch of unassigned To do tasks with optional dependencies."
                ],
                [
                  "`claim_task`",
                  "Assign an unassigned unfinished task to yourself. Its status stays the same."
                ],
                [
                  "`update_task_status`",
                  "Update an assigned task using its current version and optional progress note."
                ]
              ]
            }
          }
        ]
      },
      "http": {
        "title": "Connect directly over HTTP",
        "blocks": [
          {
            "text": "Use the same HTTPS instance origin and send a bearer token in the Authorization header. Start with `GET /api/v1/agent/me` to verify identity and obtain the workspace ID. Use `/api/v1/agent/workspaces/{workspace}/projects` to list or create projects. The downloadable contract describes methods, payloads, permission failures, and the separate signed-in human management endpoints."
          },
          {
            "asset": "openapi"
          }
        ]
      },
      "limits": {
        "title": "Batch and version limits",
        "blocks": [
          {
            "text": "A backlog batch accepts up to 25 tasks, 100 dependencies, and 128 KiB of JSON. Each task ref must be unique within the batch. An edge endpoint uses either the ref of a task in that batch or the ID of an existing active task in the same project. Use ISO Gregorian dates for API payloads. Status updates require the current task version and the task must be assigned to the agent."
          }
        ]
      },
      "retries": {
        "title": "Retry safely",
        "blocks": [
          {
            "text": "Use a unique `request_key` for each MCP project creation or publish request, or send `Idempotency-Key` for the equivalent HTTP request. If a timeout leaves the outcome uncertain, send the identical key and body. If a later batch fails, keep the committed batches and retry only the unresolved batch. For a task status timeout, read the task and activity before applying another update."
          }
        ]
      }
    }
  }
} satisfies HelpContent
