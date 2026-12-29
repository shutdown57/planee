import type { helpCommands } from '../../help/commands'

export const helpGroups = ['start', 'work', 'collaborate', 'access', 'automation'] as const

export const helpTopics = {
  'first-project': { group: 'start', kind: 'tutorial', sections: ['prepare', 'create', 'assign', 'verify'], related: ['first-task', 'people', 'tasks'], destination: 'workspace' },
  'first-task': { group: 'start', kind: 'tutorial', sections: ['prepare', 'find', 'update', 'verify'], related: ['find-work', 'tasks', 'permissions'], destination: 'my-tasks' },
  account: { group: 'start', kind: 'guide', sections: ['join', 'sign-in', 'reset', 'settings', 'certificate'], related: ['people', 'find-work'], destination: 'settings' },
  projects: { group: 'work', kind: 'guide', sections: ['workspace', 'views', 'aging', 'archive'], related: ['tasks', 'schedule'], destination: 'workspace' },
  tasks: { group: 'work', kind: 'guide', sections: ['details', 'board', 'discussion', 'attachments', 'restore', 'conflicts'], related: ['find-work', 'schedule'], destination: 'project' },
  'find-work': { group: 'work', kind: 'guide', sections: ['my-tasks', 'search', 'links'], related: ['tasks', 'inbox'], destination: 'my-tasks' },
  schedule: { group: 'collaborate', kind: 'tutorial', sections: ['dates', 'dependency', 'milestone', 'conflicts'], related: ['tasks', 'projects'], destination: 'gantt' },
  messages: { group: 'collaborate', kind: 'guide', sections: ['project-chat', 'direct', 'delivery'], related: ['inbox', 'people'], destination: 'messages' },
  inbox: { group: 'collaborate', kind: 'guide', sections: ['read', 'reconnect'], related: ['messages', 'find-work'], destination: 'inbox' },
  people: { group: 'access', kind: 'guide', sections: ['invite', 'manage', 'workspace-settings', 'recovery', 'lead'], related: ['permissions', 'first-project'], destination: 'people' },
  permissions: { group: 'access', kind: 'reference', sections: ['roles', 'platform', 'users', 'system', 'missing'], related: ['people', 'agents'], destination: 'people' },
  agents: { group: 'automation', kind: 'tutorial', sections: ['provision', 'install', 'configure', 'connect', 'link', 'try', 'credentials', 'troubleshoot'], related: ['skill', 'agent-reference'], destination: 'agents' },
  skill: { group: 'automation', kind: 'concept', sections: ['install', 'workflow', 'backlog', 'examples'], related: ['agents', 'agent-reference'] },
  'agent-reference': { group: 'automation', kind: 'reference', sections: ['tools', 'http', 'limits', 'retries'], related: ['agents', 'skill'] },
} as const

export type HelpTopic = keyof typeof helpTopics
export type HelpBlock =
  | { text: string }
  | { steps: readonly string[] }
  | { list: readonly string[] }
  | { command: keyof typeof helpCommands }
  | { prompt: string }
  | { asset: keyof typeof helpAssets }
  | { link: { target: string; label: string } }
  | { table: { headings: readonly string[]; rows: readonly (readonly string[])[] } }

export type HelpContent = {
  [Topic in HelpTopic]: {
    title: string
    summary: string
    aliases: readonly string[]
    sections: { [Section in typeof helpTopics[Topic]['sections'][number]]: {
      title: string
      blocks: readonly HelpBlock[]
    } }
  }
}

export const helpAssets = {
  skill: 'SKILL.md',
  openapi: 'openapi.json',
  // deployments/web.Dockerfile builds these.
  linuxAmd64: 'planee-agent-linux-amd64',
  linuxArm64: 'planee-agent-linux-arm64',
  windowsAmd64: 'planee-agent-windows-amd64.exe',
  // Caddy serves this from its own certificate authority, when it has one.
  certificate: 'planee-root-ca.crt',
} as const

export type HelpDocument = {
  articles: HelpContent
  commands: typeof helpCommands
}

export const helpResourcePath = '/_planee/help/'

export type HelpSection<T extends HelpTopic = HelpTopic> = typeof helpTopics[T]['sections'][number]

export function helpPath(topic: HelpTopic, section?: string) {
  return '/help/' + topic + (section ? '#' + section : '')
}

export function isHelpTopic(topic: unknown): topic is HelpTopic {
  return typeof topic === 'string' && Object.hasOwn(helpTopics, topic)
}
