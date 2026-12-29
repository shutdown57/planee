export function usePlaneeFormats() {
  const { calendar, dateLocale, numberingSystem } = useCalendarPreference()
  const date = computed(() => new Intl.DateTimeFormat(dateLocale.value, {
    calendar: calendar.value, numberingSystem: numberingSystem.value,
    month: 'short', day: 'numeric', timeZone: 'UTC',
  }))
  const timestamp = computed(() => new Intl.DateTimeFormat(dateLocale.value, {
    calendar: calendar.value, numberingSystem: numberingSystem.value,
    month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit',
  }))
  const taskTimestamp = computed(() => new Intl.DateTimeFormat(dateLocale.value, {
    calendar: calendar.value, numberingSystem: numberingSystem.value,
    year: 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit',
    timeZoneName: 'short',
  }))
  const fileSize = (bytes: number) => {
    const megabytes = bytes >= 1024 * 1024
    return new Intl.NumberFormat(dateLocale.value, {
      numberingSystem: numberingSystem.value, style: 'unit', unit: megabytes ? 'megabyte' : 'kilobyte', maximumFractionDigits: megabytes ? 1 : 0,
    }).format(megabytes ? bytes / 1024 / 1024 : Math.max(1, bytes / 1024))
  }
  return {
    fileSize,
    dateLabel: (value: string) => date.value.format(new Date(value)),
    timestampLabel: (value: string) => timestamp.value.format(new Date(value)),
    taskTimestampLabel: (value: string) => taskTimestamp.value.format(new Date(value)),
  }
}
