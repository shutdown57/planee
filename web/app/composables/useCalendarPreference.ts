const choices = ['auto', 'gregory', 'persian'] as const
type CalendarPreference = typeof choices[number]

export function useCalendarPreference() {
  const { locale, localeProperties } = useI18n()
  const cookie = useCookie<CalendarPreference>('planee_calendar', {
    default: () => 'auto',
    maxAge: 365 * 24 * 60 * 60,
    sameSite: 'lax',
  })
  const preference = useState<CalendarPreference>('planee-calendar', () =>
    choices.includes(cookie.value) ? cookie.value : 'auto',
  )
  const calendar = computed(() => preference.value === 'auto'
    ? (locale.value === 'fa' ? 'persian' : 'gregory')
    : preference.value,
  )
  const dateLocale = computed(() => localeProperties.value.language ?? (locale.value === 'fa' ? 'fa-IR' : 'en-US'))
  const numberingSystem = computed(() => locale.value === 'fa' ? 'arabext' : 'latn')

  function setCalendar(value: unknown) {
    const choice = choices.find(item => item === value)
    if (choice) preference.value = cookie.value = choice
  }

  return { preference: readonly(preference), calendar, dateLocale, numberingSystem, setCalendar }
}
