import tailwindcss from '@tailwindcss/vite'

export default defineNuxtConfig({
  ssr: false,
  components: [{ path: '~/components', ignore: ['ui/**'] }],
  css: ['~/assets/css/main.css'],
  vite: { plugins: [tailwindcss()] },
  compatibilityDate: '2026-12-20',
  modules: ['@nuxtjs/i18n', '@nuxtjs/color-mode'],
  colorMode: {
    preference: 'light',
    fallback: 'light',
    classSuffix: '',
    storage: 'localStorage',
    storageKey: 'planee_theme',
    disableTransition: true,
  },
  app: {
    head: {
      htmlAttrs: { lang: 'en', dir: 'ltr' },
      title: 'Planee',
      noscript: [{
        tagPosition: 'bodyOpen',
        innerHTML: '<main class="mx-auto max-w-md space-y-3 p-6"><h1 class="page-title">Planee</h1><p>Enable JavaScript to open your workspace.</p><p lang="fa" dir="rtl">برای باز کردن فضای کاری، جاوااسکریپت را فعال کنید.</p></main>',
      }],
    },
  },
  i18n: {
    defaultLocale: 'en',
    strategy: 'no_prefix',
    detectBrowserLanguage: { useCookie: true, cookieKey: 'planee_locale' },
    locales: [
      { code: 'en', language: 'en-US', name: 'English', dir: 'ltr', file: 'en.json' },
      { code: 'fa', language: 'fa-IR', name: 'فارسی', dir: 'rtl', file: 'fa.json' },
    ],
  },
})
