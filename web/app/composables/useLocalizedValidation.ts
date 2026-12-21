export function useLocalizedValidation() {
  const { t, n, locale } = useI18n()
  const localized = new Set<HTMLInputElement | HTMLTextAreaElement>()

  function clear(event: Event) {
    const field = event.target
    if ((field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) && localized.delete(field)) {
      field.setCustomValidity('')
    }
  }

  function validate(event: Event) {
    const field = event.target
    if (locale.value !== 'fa' || !(field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement)) return
    const validity = field.validity
    if (validity.customError) return
    const message = validity.valueMissing ? t('validation.required')
      : validity.typeMismatch && field.type === 'email' ? t('errors.invalidEmail')
        : validity.tooShort ? t('validation.minLength', { count: n(field.minLength, 'count') })
          : t('validation.invalid')
    field.setCustomValidity(message)
    localized.add(field)
  }

  function reset() {
    for (const field of localized) field.setCustomValidity('')
    localized.clear()
  }

  onMounted(() => {
    document.addEventListener('invalid', validate, true)
    document.addEventListener('input', clear, true)
  })
  watch(locale, reset)
  onBeforeUnmount(() => {
    reset()
    document.removeEventListener('invalid', validate, true)
    document.removeEventListener('input', clear, true)
  })
}
