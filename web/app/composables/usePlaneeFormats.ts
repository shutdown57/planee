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
  return {
    dateLabel: (value: string) => date.value.format(new Date(value)),
    timestampLabel: (value: string) => timestamp.value.format(new Date(value)),
  }
}
