import tailwindcss from '@tailwindcss/vite'
import type { Plugin } from 'vite'

const ganttChunkLimit = 1_150_000

function enforceChunkBudgets(): Plugin {
  return {
    name: 'planee-chunk-budgets',
    apply: 'build',
    generateBundle: {
      order: 'post',
      async handler(_, bundle) {
        const chunks = Object.values(bundle).filter(output => output.type === 'chunk')
        const ganttChunks = chunks.filter(chunk => Object.keys(chunk.modules).some(id => id.includes('/node_modules/dhtmlx-gantt/')))
        for (const chunk of chunks) {
          const bytes = new TextEncoder().encode(chunk.code)
          const size = bytes.byteLength
          if (ganttChunks.includes(chunk)) {
            const compressed = new Blob([bytes]).stream().pipeThrough(new CompressionStream('gzip'))
            const gzipSize = (await new Response(compressed).arrayBuffer()).byteLength
            if (size > ganttChunkLimit || gzipSize > 300_000) {
              this.error(`${chunk.fileName} exceeds the Gantt budget (${size} bytes minified, ${gzipSize} bytes gzip).`)
            }
            if (chunk.isEntry || chunks.some(other => !ganttChunks.includes(other) && other.imports.includes(chunk.fileName))) {
              this.error(`${chunk.fileName} must be loaded on demand when the Gantt view opens.`)
            }
          } else if (size > 500_000) {
            this.error(`${chunk.fileName} exceeds the 500 kB JavaScript budget (${size} bytes).`)
          }
        }
      },
    },
  }
}

// The Gantt stylesheet loads its font from Google. Planee must work without internet access.
function removeRemoteFonts(): Plugin {
  return {
    name: 'planee-remove-remote-fonts',
    enforce: 'pre',
    transform(code, id) {
      if (id.includes('/dhtmlxgantt.css')) return { code: code.replace(/@font-face\s*\{[^}]*fonts\.gstatic\.com[^}]*\}/g, ''), map: null }
    },
  }
}

export default defineNuxtConfig({
  ssr: false,
  components: [{ path: '~/components', ignore: ['ui/**'] }],
  css: ['~/assets/css/main.css'],
  vite: {
    plugins: [removeRemoteFonts(), tailwindcss()],
    build: {
      // Profile slow Nuxt resolver callbacks separately from build correctness checks.
      rolldownOptions: { checks: { bundlerTimings: false } },
    },
  },
  hooks: {
    'vite:extendConfig'(config, { isClient }) {
      // Nuxt 4.7.1 still emits Vite's deprecated option. Remove after nuxt/nuxt#37334 is fixed.
      const cssSourcemap = config.css?.devSourcemap
      if (config.css && cssSourcemap !== undefined) {
        delete config.css.devSourcemap
        const sourcemap = config.dev?.sourcemap
        Object.assign(config, { dev: {
          ...config.dev,
          sourcemap: {
            ...(typeof sourcemap === 'boolean' ? { js: sourcemap } : sourcemap),
            css: cssSourcemap,
          },
        } })
      }
      if (isClient) {
        // Vite has one threshold. The plugin enforces a separate limit for every other chunk.
        Object.assign(config, {
          build: { ...config.build, chunkSizeWarningLimit: ganttChunkLimit / 1000 },
          plugins: [...(config.plugins ?? []), enforceChunkBudgets()],
        })
      }
    },
  },
  // Caddy serves these build-time copies.
  nitro: { compressPublicAssets: { gzip: true, brotli: true } },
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
