<script setup lang="ts">
import { ArrowDownToLine, CircleHelp, Search } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
import { projectPath } from '~/lib/types'
import { helpAssets, helpGroups, helpPath, helpResourcePath, helpTopics, isHelpTopic, type HelpDocument, type HelpTopic, type HelpBlock } from '~/help/catalog'
import { searchHelp } from '~/help/search'

definePageMeta({ layout: false })

const { t, locale, n } = useI18n()
const route = useRoute()
const router = useRouter()
const { user, workspaces, loadSession } = usePlanee()

const helpDocument = shallowRef<HelpDocument>()
const content = computed(() => helpDocument.value?.articles)
const failure = ref(false)
let pending: AbortController | undefined
const topic = computed(() => isHelpTopic(route.params.topic) ? route.params.topic : undefined)
const unknown = computed(() => Boolean(route.params.topic) && !topic.value)
const article = computed(() => topic.value ? content.value?.[topic.value] : undefined)
const topicMeta = computed(() => topic.value ? helpTopics[topic.value] : undefined)
const sections = computed<[string, { title: string; blocks: readonly HelpBlock[] }][]>(() =>
  article.value ? Object.entries(article.value.sections) : [],
)
const grouped = helpGroups.map(group => ({
  group,
  topics: (Object.keys(helpTopics) as HelpTopic[]).filter(id => helpTopics[id].group === group),
}))
const query = computed(() => typeof route.query.q === 'string' ? route.query.q.trim().slice(0, 160) : '')
const draft = ref(query.value)
const results = computed(() => content.value ? searchHelp(content.value, query.value) : [])
const heading = ref<HTMLElement>()

watch(query, value => { draft.value = value })
useHead(() => ({ title: (article.value?.title || t('help.title')) + ' | Planee' }))

async function search() {
  const value = draft.value.trim().slice(0, 160)
  if (!value) { await router.push('/help'); return }
  await router.push({ path: '/help', query: { q: value } })
}

async function focusLocation() {
  await nextTick()
  const target = sections.value.some(([id]) => '#' + id === route.hash)
    ? document.getElementById(route.hash.slice(1))
    : heading.value
  target?.focus({ preventScroll: true })
  target?.scrollIntoView({ block: 'start' })
}

function clearDocument() {
  pending?.abort()
  pending = undefined
  helpDocument.value = undefined
  failure.value = false
}

async function loadHelp() {
  clearDocument()
  if (!user.value) return
  const request = new AbortController()
  pending = request
  try {
    const language = locale.value === 'fa' ? 'fa' : 'en'
    const response = await fetch(helpResourcePath + language + '.json', {
      credentials: 'same-origin',
      cache: 'no-store',
      signal: request.signal,
    })
    if (request.signal.aborted) return
    if (response.status === 401) {
      await loadSession()
      if (!request.signal.aborted && !user.value) await router.replace('/login')
      else if (!request.signal.aborted) failure.value = true
      return
    }
    if (!response.ok) throw new Error('Help request failed')
    const document: HelpDocument = await response.json()
    if (request.signal.aborted) return
    helpDocument.value = document
    if (route.hash) await focusLocation()
  } catch {
    if (!request.signal.aborted) failure.value = true
  } finally {
    if (pending === request) pending = undefined
  }
}

function restore(event: PageTransitionEvent) {
  if (event.persisted && !pending) void loadHelp()
}

function recheckVisible() {
  if (document.visibilityState === 'visible' && !pending) void loadHelp()
}

onMounted(() => {
  void loadHelp()
  window.addEventListener('pagehide', clearDocument)
  window.addEventListener('pageshow', restore)
  document.addEventListener('visibilitychange', recheckVisible)
})
onBeforeUnmount(() => {
  clearDocument()
  window.removeEventListener('pagehide', clearDocument)
  window.removeEventListener('pageshow', restore)
  document.removeEventListener('visibilitychange', recheckVisible)
})
watch([locale, () => user.value?.id], () => { void loadHelp() })
watch([() => route.path, () => route.hash], () => { void focusLocation() }, { flush: 'post' })

const destination = computed(() => {
  const meta = topicMeta.value
  if (!user.value || !meta || !('destination' in meta)) return
  switch (meta.destination) {
    case 'settings': return '/settings'
    case 'my-tasks': {
      const previous = router.options.history.state.back
      const match = typeof previous === 'string' && /^\/w\/([a-f0-9]{32})\/my-tasks(?:[?#]|$)/.exec(previous)
      return match && workspaces.value.some(item => item.id === match[1]) ? `/w/${match[1]}/my-tasks` : '/my-tasks'
    }
    case 'inbox': return '/inbox'
  }
  // Dynamic project destinations are only possible from a trusted workspace/project route.
  const previous = router.options.history.state.back
  const match = typeof previous === 'string' && /^\/w\/([\w-]+)(?:\/projects\/([\w-]+))?(?=[/?#]|$)/.exec(previous)
  const workspace = (match ? workspaces.value.find(item => item.id === match[1]) : undefined) ?? workspaces.value[0]
  if (!workspace) return
  const base = '/w/' + workspace.id
  switch (meta.destination) {
    case 'workspace': return base
    case 'people': return base + '/people'
    case 'agents': return workspace.role === 'owner' ? base + '/people#agents' : undefined
    case 'messages': return workspace.role ? base + '/messages' : undefined
    case 'project': case 'gantt': {
      if (!match || match[1] !== workspace.id || !match[2]) return base
      return projectPath(workspace.id, match[2]) + (meta.destination === 'gantt' ? '?view=gantt' : '')
    }
  }
})
</script>

<template>
  <div class="help-canvas min-h-dvh text-foreground">
    <a href="#help-main" class="sr-only focus:not-sr-only focus:absolute focus:start-3 focus:top-3 focus:z-10 focus:rounded-lg focus:bg-background focus:p-2">{{ $t('help.skip') }}</a>
    <header class="frosted-chrome border-b">
      <div class="mx-auto flex min-h-14 max-w-6xl flex-wrap items-center gap-x-4 gap-y-1 px-4 py-1.5 sm:px-8">
        <NuxtLink to="/help" class="brand inline-flex min-h-10 items-center gap-2 rounded-sm text-sm focus-visible:outline-ring">
          <span class="brand-mark"><CircleHelp :size="18" aria-hidden="true" /></span>
          <span>{{ $t('help.title') }}</span>
        </NuxtLink>
        <div class="flex flex-1 items-center justify-end gap-1 sm:gap-2">
          <Button as-child variant="ghost" size="sm"><NuxtLink to="/">{{ $t('help.backToApp') }}</NuxtLink></Button>
          <LanguageSwitcher />
        </div>
      </div>
    </header>

    <main id="help-main" tabindex="-1" class="mx-auto w-full max-w-6xl px-4 pb-14 pt-7 sm:px-8 sm:pt-10">
      <div v-if="failure" class="space-y-3">
        <FeedbackAlert>{{ $t('errors.generic') }}</FeedbackAlert>
        <Button type="button" variant="outline" @click="loadHelp">{{ $t('ui.tryAgain') }}</Button>
      </div>
      <p v-else-if="!helpDocument || !content" class="text-muted-foreground" role="status">{{ $t('ui.loadingPlanee') }}</p>
      <template v-else>
      <div v-if="article || unknown" class="mb-4">
        <NuxtLink to="/help" class="text-sm font-medium text-primary underline underline-offset-4">{{ $t('help.allTopics') }}</NuxtLink>
      </div>
      <div v-if="!article" class="mb-6 max-w-2xl">
        <h1 ref="heading" tabindex="-1" class="page-title">{{ $t(unknown ? 'help.notFound' : 'help.title') }}</h1>
        <p class="mt-2 leading-relaxed text-muted-foreground">{{ $t(unknown ? 'help.notFoundBody' : 'help.intro') }}</p>
      </div>
      <form class="mb-8 flex max-w-2xl items-center gap-2" :aria-label="$t('help.search')" role="search" @submit.prevent="search">
        <Input v-model="draft" type="search" dir="auto" maxlength="160" :aria-label="$t('help.search')" :placeholder="$t('help.searchPlaceholder')" class="min-w-0" />
        <Button type="submit"><Search :size="16" aria-hidden="true" />{{ $t('ui.search') }}</Button>
      </form>

      <div v-if="article && topicMeta" class="grid min-w-0 gap-8 lg:grid-cols-[minmax(0,1fr)_13rem]">
        <article class="min-w-0 max-w-3xl">
          <div class="mb-6 border-b pb-6">
            <p class="mb-2 text-sm font-medium text-muted-foreground">{{ $t('help.kind.' + topicMeta.kind) }}</p>
            <h1 ref="heading" tabindex="-1" class="page-title">{{ article.title }}</h1>
            <p class="mt-3 leading-relaxed text-muted-foreground">{{ article.summary }}</p>
            <Button v-if="destination" as-child variant="outline" class="mt-4"><NuxtLink :to="destination">{{ $t('help.openScreen') }}</NuxtLink></Button>
          </div>

          <details class="mb-7 rounded-lg border px-4 py-3 lg:hidden">
            <summary class="cursor-pointer font-medium">{{ $t('help.onThisPage') }}</summary>
            <ul class="mt-3 space-y-2 text-sm">
              <li v-for="[id, section] in sections" :key="id"><NuxtLink :to="{ hash: '#' + id }" class="text-primary underline underline-offset-4">{{ section.title }}</NuxtLink></li>
            </ul>
          </details>

          <section v-for="[id, section] in sections" :key="id" class="mb-9 space-y-3">
            <h2 :id="id" tabindex="-1" class="scroll-mt-4 text-xl font-semibold">{{ section.title }}</h2>
            <template v-for="(block, index) in section.blocks" :key="index">
              <p v-if="'text' in block" class="leading-relaxed"><HelpInline :text="block.text" /></p>
              <ol v-else-if="'steps' in block" class="list-decimal space-y-2 ps-6 leading-relaxed">
                <li v-for="step in block.steps" :key="step"><HelpInline :text="step" /></li>
              </ol>
              <ul v-else-if="'list' in block" class="list-disc space-y-2 ps-6 leading-relaxed">
                <li v-for="item in block.list" :key="item"><HelpInline :text="item" /></li>
              </ul>
              <HelpCode v-else-if="'command' in block" :text="helpDocument.commands[block.command]" />
              <HelpCode v-else-if="'prompt' in block" :text="block.prompt" prompt />
              <p v-else-if="'asset' in block">
                <a :href="helpResourcePath + helpAssets[block.asset]" :download="helpAssets[block.asset]" class="inline-flex items-center gap-2 rounded-sm font-medium text-primary underline underline-offset-4">
                  <ArrowDownToLine :size="16" aria-hidden="true" />{{ $t('help.download', { file: isolate(helpAssets[block.asset]) }) }}
                </a>
              </p>
              <p v-else-if="'link' in block"><NuxtLink :to="block.link.target" class="font-medium text-primary underline underline-offset-4">{{ block.link.label }}</NuxtLink></p>
              <div v-else-if="'table' in block" class="overflow-auto rounded-lg border">
                <table class="w-full border-collapse text-start text-sm" :aria-label="section.title">
                  <thead class="bg-muted"><tr><th v-for="cell in block.table.headings" :key="cell" scope="col" class="p-3 text-start">{{ cell }}</th></tr></thead>
                  <tbody>
                    <tr v-for="row in block.table.rows" :key="row[0]" class="border-t align-top">
                      <th scope="row" class="w-1/3 p-3 text-start font-medium"><HelpInline :text="row[0]!" /></th>
                      <td v-for="cell in row.slice(1)" :key="cell" class="p-3 leading-relaxed"><HelpInline :text="cell" /></td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </template>
          </section>

          <nav class="border-t pt-5" :aria-label="$t('help.related')">
            <h2 class="text-base font-semibold">{{ $t('help.related') }}</h2>
            <ul class="mt-2 space-y-2">
              <li v-for="related in topicMeta.related" :key="related"><NuxtLink :to="helpPath(related)" class="text-primary underline underline-offset-4">{{ content[related].title }}</NuxtLink></li>
            </ul>
          </nav>
        </article>
        <nav class="sticky top-5 hidden self-start border-s ps-4 lg:block" :aria-label="$t('help.onThisPage')">
          <h2 class="mb-3 text-sm font-semibold">{{ $t('help.onThisPage') }}</h2>
          <ul class="space-y-2 text-sm">
            <li v-for="[id, section] in sections" :key="id"><NuxtLink :to="{ hash: '#' + id }" class="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline" :aria-current="route.hash === '#' + id ? 'location' : undefined">{{ section.title }}</NuxtLink></li>
          </ul>
        </nav>
      </div>

      <section v-else-if="query" class="max-w-2xl" aria-labelledby="help-results-heading">
        <h2 id="help-results-heading" class="text-lg font-semibold">{{ $t('help.results') }}</h2>
        <p role="status" class="my-2 text-sm text-muted-foreground">{{ results.length ? $t('help.resultCount', { count: n(results.length, 'count') }) : $t('help.noResults') }}</p>
        <ul v-if="results.length" class="divide-y rounded-lg border">
          <li v-for="result in results" :key="result.topic">
            <NuxtLink :to="result.href" class="block p-4 hover:bg-muted/50 focus-visible:bg-muted/50">
              <span class="block font-medium text-primary underline underline-offset-4">{{ result.title }}</span>
              <span v-if="result.section" class="mt-1 block text-sm font-medium">{{ result.section }}</span>
              <span class="mt-1 block text-sm text-muted-foreground">{{ result.summary }}</span>
            </NuxtLink>
          </li>
        </ul>
        <NuxtLink to="/help" class="mt-4 inline-block text-sm text-primary underline underline-offset-4">{{ $t('help.allTopics') }}</NuxtLink>
      </section>

      <div v-else-if="!unknown" class="grid gap-x-9 gap-y-7 md:grid-cols-2">
        <section v-for="{ group, topics } in grouped" :key="group" class="min-w-0">
          <h2 class="mb-2 text-lg font-semibold">{{ $t('help.group.' + group) }}</h2>
          <ul class="divide-y rounded-lg border bg-card">
            <li v-for="id in topics" :key="id">
              <NuxtLink :to="helpPath(id)" class="block p-4 hover:bg-muted/50 focus-visible:bg-muted/50">
                <span class="block font-medium text-primary underline underline-offset-4">{{ content[id].title }}</span>
                <span class="mt-1 block text-sm leading-relaxed text-muted-foreground">{{ content[id].summary }}</span>
              </NuxtLink>
            </li>
          </ul>
        </section>
      </div>
      </template>
    </main>
  </div>
</template>
