import { CalendarDate, GregorianCalendar, PersianCalendar, parseDate, toCalendar } from '@internationalized/date'

const persian = new PersianCalendar()
const gregorian = new GregorianCalendar()

export function toPersianDate(iso: string) {
  return toCalendar(parseDate(iso), persian)
}

export function persianDateText(iso: string, language: string) {
  const digits = new Intl.NumberFormat(language, { useGrouping: false, minimumIntegerDigits: 2 })
  const { year, month, day } = toPersianDate(iso)
  return [year, month, day].map(part => digits.format(part)).join('/')
}

export function parsePersianDate(value: string): string | undefined {
  const latin = value.trim().replace(/[۰-۹٠-٩]/g, digit => String(digit.charCodeAt(0) & 0x0f))
  const match = /^(\d{1,4})[/-](\d{1,2})[/-](\d{1,2})$/.exec(latin)
  if (!match) return
  const year = Number(match[1]), month = Number(match[2]), day = Number(match[3])
  const date = new CalendarDate(persian, year, month, day)
  if (date.year !== year || date.month !== month || date.day !== day) return
  const iso = toCalendar(date, gregorian).toString()
  if (!/^\d{4}-\d{2}-\d{2}$/.test(iso)) return
  return iso
}

export function fromPersianDate(date: CalendarDate): string {
  return toCalendar(date, gregorian).toString()
}
