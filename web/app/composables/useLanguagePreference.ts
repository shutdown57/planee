export function useLanguagePreference() {
  const { locale, locales, loadLocaleMessages, setLocale, te } = useI18n()
  const changing = useState('planee-changing-language', () => false)
  const failed = ref(false)

  async function change(value: unknown) {
    const language = locales.value.find(item => item.code === value)
    if (!language || changing.value) return
    failed.value = false
    if (language.code === locale.value) return
    changing.value = true
    try {
      await loadLocaleMessages(language.code)
      // Nuxt i18n can report a failed download without rejecting the locale change.
      if (!te('ui.language', language.code)) {
        failed.value = true
        return
      }
      await setLocale(language.code)
    } catch {
      failed.value = true
    } finally {
      changing.value = false
    }
  }

  return { locale, locales, changing, failed, change }
}
