import type { Notification } from '~/lib/types'

const noticePrefixes: Partial<Record<string, [prefix: string, key: string]>> = {
  assignment: ['You were assigned to ', 'notice.assignment'],
  task_updated: ['Updated ', 'notice.taskUpdated'],
  mention: ['You were mentioned on ', 'notice.mention'],
  comment: ['New comment on ', 'notice.comment'],
}
const activityKeys: Partial<Record<string, string>> = {
  'Created the task': 'activity.created',
  'Restored the task': 'activity.restored',
  'Archived the task': 'activity.archived',
}
const statusKeys: Partial<Record<string, string>> = {
  'To do': 'todo',
  'In progress': 'progress',
  Blocked: 'blocked',
  Done: 'done',
}

export function useSystemMessages() {
  const { t, localeProperties } = useI18n()

  function notificationText({ body, kind }: Notification): string {
    if (kind === 'invitation') return t('notice.invitation')
    if (kind === 'chat') return t(body === 'New direct message' ? 'notice.directChat' : 'notice.projectChat')
    if (kind === 'invitation_accepted') {
      const suffix = ' accepted your invitation'
      if (body.endsWith(suffix)) return t('notice.invitationAccepted', { name: isolate(body.slice(0, -suffix.length)) })
    }
    // Previously stored notices contain an English sentence with the original
    // title. Use the event kind to extract the title without modifying it.
    const format = noticePrefixes[kind]
    if (format && body.startsWith(format[0])) return t(format[1], { name: isolate(body.slice(format[0].length)) })
    return t('notice.update')
  }

  function activityText(body: string): string {
    const key = activityKeys[body]
    if (key) return t(key)
    for (const [prefix, activity] of [['Attached ', 'attached'], ['Deleted attachment ', 'attachmentDeleted']] as const) {
      if (body.startsWith(prefix)) return t('activity.' + activity, { name: isolate(body.slice(prefix.length)) })
    }
    if (!body.startsWith('Changed ')) return t('activity.update')
    const fields = body.slice('Changed '.length).split(', ').flatMap(field => {
      const detailKey = { assignee: 'assignee', schedule: 'schedule', 'task details': 'taskDetails', 'board position': 'boardPosition' }[field]
      if (detailKey) return [t('activity.' + detailKey)]
      const status = statusKeys[field.replace(/^status to /, '')]
      return status ? [t('activity.status', { status: t('status.' + status) })] : []
    })
    if (!fields.length) return t('activity.update')
    const list = new Intl.ListFormat(localeProperties.value.language).format(fields)
    return t('activity.changed', { fields: list })
  }

  return { notificationText, activityText }
}
