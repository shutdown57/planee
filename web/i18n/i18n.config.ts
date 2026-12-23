export default defineI18nConfig(() => ({
  fallbackLocale: 'en',
  numberFormats: {
    en: { count: { maximumFractionDigits: 0 } },
    fa: { count: { maximumFractionDigits: 0, numberingSystem: 'arabext' } },
  },
}))
