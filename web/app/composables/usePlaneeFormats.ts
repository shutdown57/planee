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
  return {
    dateLabel: (value: string) => date.value.format(new Date(value)),
    timestampLabel: (value: string) => timestamp.value.format(new Date(value)),
    taskTimestampLabel: (value: string) => taskTimestamp.value.format(new Date(value)),
  }
}
