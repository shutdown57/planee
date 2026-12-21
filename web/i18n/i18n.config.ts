const date: Intl.DateTimeFormatOptions = { month: 'short', day: 'numeric', timeZone: 'UTC' }
const timestamp: Intl.DateTimeFormatOptions = { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }

export default defineI18nConfig(() => ({
  fallbackLocale: 'en',
  datetimeFormats: {
    en: { date, timestamp },
    fa: {
      date: { ...date, calendar: 'persian', numberingSystem: 'arabext' },
      timestamp: { ...timestamp, calendar: 'persian', numberingSystem: 'arabext' },
    },
  },
  numberFormats: {
    en: { count: { maximumFractionDigits: 0 } },
    fa: { count: { maximumFractionDigits: 0, numberingSystem: 'arabext' } },
  },
}))
