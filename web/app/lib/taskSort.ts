import { priorities, type Task } from './types'

export const taskSortFields = ['title', 'dueDate', 'priority'] as const
export const sortDirections = ['asc', 'desc'] as const
export type SortDirection = typeof sortDirections[number]
export type TaskSort = 'default' | `${typeof taskSortFields[number]}-${SortDirection}`

export function sortTasks<T extends Task>(tasks: T[], sort: TaskSort, locale: string): T[] {
  if (sort === 'default') return tasks

  const [field, direction] = sort.split('-')
  const sign = direction === 'asc' ? 1 : -1
  const collator = field === 'title' ? new Intl.Collator(locale) : undefined
  return [...tasks].sort((a, b) => {
    let order = 0
    if (collator) {
      order = collator.compare(a.title, b.title)
    } else if (field === 'dueDate') {
      if (Boolean(a.finish_date) !== Boolean(b.finish_date)) return a.finish_date ? -1 : 1
      if (a.finish_date && b.finish_date) order = compareStrings(a.finish_date, b.finish_date)
    } else {
      if ((a.priority === 'none') !== (b.priority === 'none')) return a.priority === 'none' ? 1 : -1
      order = priorities.indexOf(a.priority) - priorities.indexOf(b.priority)
    }
    return order * sign || compareStrings(a.id, b.id)
  })
}

export function compareStrings(a: string, b: string): number {
  if (a < b) return -1
  return a === b ? 0 : 1
}
