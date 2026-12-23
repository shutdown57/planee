import { getDayOfWeek, parseDate } from '@internationalized/date'
import { toPersianDate } from '~/lib/persianDate'

export function activityCalendar(isoToday: string, calendar: 'gregory' | 'persian') {
  const today = calendar === 'persian' ? toPersianDate(isoToday) : parseDate(isoToday)
  const end = today.add({ days: 1 })
  const start = end.subtract({ years: 1 })
  const weekLocale = calendar === 'persian' ? 'fa-IR' : 'en-US'
  const firstRow = getDayOfWeek(start, weekLocale)
  const rows = Array.from({ length: 7 }, () => [] as { week: number; date: string }[])
  const months: { week: number; date: string }[] = []
  const dates: string[] = []
  let previousMonth = 0

  for (let date = start; date.compare(end) < 0; date = date.add({ days: 1 })) {
    const key = date.toString()
    const offset = firstRow + dates.length
    const week = Math.floor(offset / 7)
    rows[offset % 7]!.push({ week, date: key })
    if (date.month !== previousMonth) {
      months.push({ week, date: key })
      previousMonth = date.month
    }
    dates.push(key)
  }
  // A short opening month can share a column with the first full month label.
  const monthLabels = months[1] && months[1].week < 3 ? months.slice(1) : months
  return {
    from: start.toString(),
    to: end.toString(),
    dates,
    rows,
    months: monthLabels,
    weeks: Math.ceil((firstRow + dates.length) / 7),
    firstRow,
  }
}

export function activityLevel(count: number) {
  return count === 0 ? 0 : count === 1 ? 1 : count <= 3 ? 2 : count <= 7 ? 3 : 4
}
