import { priorities, type Task } from './types'

export const taskSortFields = ['title', 'dueDate', 'priority'] as const
export const sortDirections = ['asc', 'desc'] as const
export type SortDirection = typeof sortDirections[number]
export type TaskSort = 'default' | `${typeof taskSortFields[number]}-${SortDirection}`
export const boardDateFields = ['createdDate', 'dueDate', 'completionDate'] as const
type BoardDateField = typeof boardDateFields[number]
export type BoardColumnSort = 'default' | `${BoardDateField}-${SortDirection}`
export type BoardColumnSorts = Partial<Record<Task['status'], BoardColumnSort>>

const boardDateKeys = {
  createdDate: 'created_at',
  dueDate: 'finish_date',
  completionDate: 'completed_at',
} as const

export function sortBoardColumn(tasks: Task[], sort: BoardColumnSort): Task[] {
  if (sort === 'default') return tasks

  const [field, direction] = sort.split('-') as [BoardDateField, SortDirection]
  const sign = direction === 'asc' ? 1 : -1
  const dates = tasks.map(task => {
    const value = task[boardDateKeys[field]]
    const milliseconds = value ? Date.parse(value) : NaN
    // Keep PostgreSQL's sub-millisecond precision when two task instants share a millisecond.
    const fraction = value?.match(/T\d{2}:\d{2}:\d{2}\.(\d+)/)?.[1]
    const micros = fraction?.padEnd(6, '0').slice(3, 6) ?? '0'
    return { task, instant: Number.isFinite(milliseconds) ? milliseconds * 1000 + Number(micros) : Infinity }
  })
  return dates.sort((a, b) => {
    if (a.instant === b.instant) return 0
    if (a.instant === Infinity) return 1
    if (b.instant === Infinity) return -1
    return (a.instant - b.instant) * sign
  }).map(item => item.task)
}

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
