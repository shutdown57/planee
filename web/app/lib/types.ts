export interface User { id: string; email: string; name: string }
export interface SessionUser extends User { platform_admin: boolean; sso_connected?: boolean; default_workspace_id?: string | null }
export interface Account extends SessionUser { suspended_at: string | null; last_sign_in_at: string | null; workspaces: string[] }
export interface AccountPage { items: Account[]; next_after: string }
export interface PlatformEvent { id: number; actor_name: string | null; action: string; subject: string; created_at: string }
export interface SystemSettings {
  version: number
  installation_address: string
  public_address: string
  recent_sign_in: boolean
  trusted_proxies: string[]
  sso: {
    enabled: boolean; issuer: string; client_id: string; secret_saved: boolean; key_available: boolean
    redirect_url: string; logout_url: string; connected: number; without_password: number
  }
}
export const projectAgentGrants = ['tasks', 'settings', 'chat', 'invitations', 'membership', 'audit'] as const
export type ProjectAgentGrant = typeof projectAgentGrants[number]
export interface Person extends User { role: string; kind?: 'human' | 'agent'; agent_grants?: ProjectAgentGrant[] | null }
export interface Workspace { id: string; name: string; role: 'owner' | 'admin' | 'member' | null }
export interface Project {
  id: string
  name: string
  workspace_id: string
  description: string
  archived: boolean
  lead_id: string | null
  revision?: number
  role?: 'manager' | 'contributor'
}
export interface Task {
  id: string
  project_id: string
  project_name?: string
  workspace_id?: string
  title: string
  description: string
  status: 'todo' | 'progress' | 'blocked' | 'done'
  priority: 'none' | 'low' | 'medium' | 'high'
  assignee_id: string | null
  labels: string[]
  start_date: string | null
  finish_date: string | null
  created_at: string | null
  completed_at: string | null
  rank: number
  version: number
  archived: boolean
}
export interface AssignedTask extends Task {
  project_name: string
  workspace_id: string
  workspace_name: string
}
export interface Dependency { predecessor_id: string; successor_id: string }
export interface Milestone { id: string; title: string; date: string }
export interface ProjectTasks { tasks: Task[]; dependencies: Dependency[]; milestones: Milestone[] }
export interface AgingWork {
  as_of: string
  tasks: {
    id: string
    title: string
    status: 'progress' | 'blocked'
    assignee_id: string | null
    started_at: string | null
  }[]
}
export interface TaskEntry { id: number; actor_name: string; kind: 'activity' | 'comment'; body: string; created_at: string }
export interface Attachment { id: string; name: string; media_type: string; size: number; created_by: string; actor_name: string; created_at: string }
export interface Notification {
  sequence: number
  kind: string
  body: string
  link: string
  project_id: string | null
  workspace_id: string
  conversation_id: string | null
  read_at: string | null
  created_at: string
}
export interface NotificationPage { items: Notification[]; cursor: number; next_before: number }
export interface Conversation { id: string; title: string; project_id: string | null; unread: boolean }
export interface Message {
  conversation_id: string
  sequence: number
  client_id: string
  sender_id: string
  sender_name: string
  body: string
  created_at: string
}
export interface Invitation { id: string; email: string; role: string; expires_at: string }
export interface InvitationResult { id: string; email_sent: boolean; invitation_link?: string }

export const stages = [
  { id: 'todo', color: 'slate' },
  { id: 'progress', color: 'blue' },
  { id: 'blocked', color: 'amber' },
  { id: 'done', color: 'green' },
] as const

export const priorities = ['none', 'low', 'medium', 'high'] as const

export function todayCalendarDate() {
  const now = new Date()
  return [now.getFullYear(), now.getMonth() + 1, now.getDate()].map(value => String(value).padStart(2, '0')).join('-')
}

export function projectPath(wid: string, pid: string) {
  return `/w/${wid}/projects/${pid}`
}
