<script setup lang="ts">
import { ArrowDownToLine, ChevronDown, ChevronRight, CircleHelp, Search } from '@lucide/vue'
import { Breadcrumb, BreadcrumbItem, BreadcrumbLink, BreadcrumbList, BreadcrumbPage, BreadcrumbSeparator } from '~/components/ui/breadcrumb'
import { Button } from '~/components/ui/button'
import { Card } from '~/components/ui/card'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '~/components/ui/collapsible'
import { Input } from '~/components/ui/input'
import { Skeleton } from '~/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '~/components/ui/table'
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
  id: 'help-group-' + group,
  topics: (Object.keys(helpTopics) as HelpTopic[]).filter(id => helpTopics[id].group === group),
}))
const query = computed(() => typeof route.query.q === 'string' ? route.query.q.trim().slice(0, 160) : '')
const draft = ref(query.value)
const results = computed(() => content.value ? searchHelp(content.value, query.value) : [])
const heading = ref<HTMLElement>()
const contentsOpen = ref(false)
const topicsOpen = ref(false)

watch(query, value => { draft.value = value })
watch(() => route.path, () => { contentsOpen.value = false; topicsOpen.value = false })
useHead(() => ({ title: (article.value?.title || t('help.title')) + ' | Planee' }))

async function search() {
  const value = draft.value.trim().slice(0, 160)
  if (!value) { await router.push('/help'); return }
  await router.push({ path: '/help', query: { q: value } })
}

async function focusLocation() {
  await nextTick()
  const id = route.hash.slice(1)
  const knownSection = sections.value.some(([sectionId]) => sectionId === id)
  const knownGroup = route.path === '/help' && !query.value && grouped.some(group => group.id === id)
  const target = (knownSection || knownGroup ? document.getElementById(id) : undefined) ?? heading.value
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
    <a href="#help-main" class="sr-only focus:not-sr-only focus:absolute focus:start-3 focus:top-3 focus:z-30 focus:rounded-lg focus:bg-background focus:p-2">{{ $t('help.skip') }}</a>
    <header class="frosted-chrome z-20 border-b sm:sticky sm:top-0">
      <div class="help-frame flex min-h-14 flex-wrap items-center gap-x-4 gap-y-1 py-2">
        <Button as-child variant="ghost" class="min-h-11 px-1 text-base font-semibold">
          <NuxtLink to="/help">
            <span class="brand-mark"><CircleHelp :size="18" aria-hidden="true" /></span>
            <span>{{ $t('help.title') }}</span>
          </NuxtLink>
        </Button>
        <div class="ms-auto flex items-center gap-1 sm:gap-2">
          <Button as-child variant="ghost" size="sm" class="min-h-11"><NuxtLink to="/">{{ $t('help.backToApp') }}</NuxtLink></Button>
          <LanguageSwitcher non-modal />
        </div>
      </div>
    </header>

    <main id="help-main" tabindex="-1" class="help-frame py-7 sm:py-10">
      <div v-if="failure" class="max-w-2xl space-y-3">
        <FeedbackAlert>{{ $t('errors.generic') }}</FeedbackAlert>
        <Button type="button" variant="outline" @click="loadHelp">{{ $t('ui.tryAgain') }}</Button>
      </div>
      <div v-else-if="!helpDocument || !content" class="max-w-2xl space-y-3" role="status">
        <p class="text-sm text-muted-foreground">{{ $t('ui.loadingPlanee') }}</p>
        <Skeleton class="h-9 w-52 max-w-full animate-none" />
        <Skeleton class="h-4 w-96 max-w-full animate-none" />
      </div>

      <template v-else>
        <Breadcrumb v-if="article || unknown" :aria-label="$t('help.help')" class="mb-5">
          <BreadcrumbList>
            <BreadcrumbItem><BreadcrumbLink as-child><NuxtLink to="/help">{{ $t('help.allTopics') }}</NuxtLink></BreadcrumbLink></BreadcrumbItem>
            <template v-if="topicMeta">
              <BreadcrumbSeparator />
              <BreadcrumbItem>
                <BreadcrumbLink as-child><NuxtLink :to="{ path: '/help', hash: '#help-group-' + topicMeta.group }">{{ $t('help.group.' + topicMeta.group) }}</NuxtLink></BreadcrumbLink>
              </BreadcrumbItem>
              <BreadcrumbSeparator />
              <BreadcrumbItem><BreadcrumbPage>{{ article?.title }}</BreadcrumbPage></BreadcrumbItem>
            </template>
          </BreadcrumbList>
        </Breadcrumb>

        <div class="help-intro">
          <div class="min-w-0">
            <h1 ref="heading" tabindex="-1" class="page-title">
              {{ article?.title ?? $t(unknown ? 'help.notFound' : 'help.title') }}
            </h1>
            <p class="mt-3 max-w-[64ch] leading-relaxed text-muted-foreground">
              {{ article?.summary ?? $t(unknown ? 'help.notFoundBody' : 'help.intro') }}
            </p>
            <div v-if="topicMeta" class="mt-4 flex flex-wrap items-center gap-3">
              <span class="text-sm text-muted-foreground">{{ $t('help.kind.' + topicMeta.kind) }}</span>
              <Button v-if="destination" as-child variant="outline" class="min-h-11">
                <NuxtLink :to="destination">{{ $t('help.openScreen') }}</NuxtLink>
              </Button>
            </div>
          </div>
          <form class="flex min-w-0 items-center gap-2" :aria-label="$t('help.search')" role="search" @submit.prevent="search">
            <Input v-model="draft" type="search" dir="auto" maxlength="160" :aria-label="$t('help.search')" :aria-description="$t('help.searchPlaceholder')" :placeholder="$t('help.searchArticles')" class="h-11 min-w-0" />
            <Button type="submit" class="min-h-11 disabled:bg-muted disabled:text-muted-foreground disabled:opacity-100" :disabled="route.path === '/help' && !query && !draft.trim()"><Search :size="16" aria-hidden="true" />{{ $t('ui.search') }}</Button>
          </form>
        </div>

        <div v-if="article && topicMeta" class="help-article-layout">
          <article class="min-w-0">
            <Collapsible v-model:open="contentsOpen" class="group mb-7 overflow-clip rounded-lg border bg-card lg:hidden">
              <CollapsibleTrigger as-child>
                <Button variant="ghost" class="h-auto min-h-11 w-full justify-between whitespace-normal px-4 text-start">
                  {{ $t('help.onThisPage') }}<ChevronDown class="help-disclosure-icon" aria-hidden="true" />
                </Button>
              </CollapsibleTrigger>
              <CollapsibleContent class="help-disclosure-content" data-motion="fade">
                <nav :aria-label="$t('help.onThisPage')" class="px-2 pb-2">
                  <ul>
                    <li v-for="[id, section] in sections" :key="id">
                      <Button as-child variant="ghost" class="help-menu-link">
                        <NuxtLink :to="{ hash: '#' + id }" :aria-current="route.hash === '#' + id ? 'location' : undefined" @click="contentsOpen = false">{{ section.title }}</NuxtLink>
                      </Button>
                    </li>
                  </ul>
                </nav>
              </CollapsibleContent>
            </Collapsible>

            <section v-for="[id, section] in sections" :key="id" class="help-article-section">
              <h2 :id="id" tabindex="-1" class="help-anchor text-xl font-semibold">{{ section.title }}</h2>
              <template v-for="(block, index) in section.blocks" :key="index">
                <p v-if="'text' in block" class="leading-relaxed"><HelpInline :text="block.text" /></p>
                <ol v-else-if="'steps' in block" class="help-steps">
                  <li v-for="step in block.steps" :key="step"><HelpInline :text="step" /></li>
                </ol>
                <ul v-else-if="'list' in block" class="list-disc space-y-2 ps-6 leading-relaxed">
                  <li v-for="item in block.list" :key="item"><HelpInline :text="item" /></li>
                </ul>
                <HelpCode v-else-if="'command' in block" :text="helpDocument.commands[block.command]" :shell="block.command.startsWith('windows') ? 'PowerShell' : 'Bash / Zsh'" />
                <HelpCode v-else-if="'prompt' in block" :text="block.prompt" prompt />
                <p v-else-if="'asset' in block">
                  <Button as-child variant="outline" class="min-h-11 max-w-full whitespace-normal text-start">
                    <a :href="helpResourcePath + helpAssets[block.asset]" :download="helpAssets[block.asset]">
                      <ArrowDownToLine :size="16" aria-hidden="true" />{{ $t('help.download', { file: isolate(helpAssets[block.asset]) }) }}
                    </a>
                  </Button>
                </p>
                <p v-else-if="'link' in block">
                  <NuxtLink :to="block.link.target" class="rounded-sm font-medium text-primary underline underline-offset-4">{{ block.link.label }}</NuxtLink>
                </p>
                <Card v-else-if="'table' in block" class="min-w-0 py-0 shadow-none">
                  <Table class="min-w-[28rem]" :aria-label="section.title" :scroll-label="section.title">
                    <TableHeader class="bg-muted">
                      <TableRow><TableHead v-for="cell in block.table.headings" :key="cell" class="p-3">{{ cell }}</TableHead></TableRow>
                    </TableHeader>
                    <TableBody>
                      <TableRow v-for="row in block.table.rows" :key="row[0]" class="align-top">
                        <TableHead scope="row" class="w-1/3 p-3 align-top"><HelpInline :text="row[0]!" /></TableHead>
                        <TableCell v-for="cell in row.slice(1)" :key="cell" class="p-3 align-top leading-relaxed"><HelpInline :text="cell" /></TableCell>
                      </TableRow>
                    </TableBody>
                  </Table>
                </Card>
              </template>
            </section>

            <nav class="border-t pt-5" :aria-label="$t('help.related')">
              <h2 class="mb-3 text-base font-semibold">{{ $t('help.related') }}</h2>
              <Card as="ul" class="divide-y gap-0 py-0 shadow-none">
                <li v-for="related in topicMeta.related" :key="related">
                  <Button as-child variant="ghost" class="help-menu-link justify-between px-4">
                    <NuxtLink :to="helpPath(related)">
                      <span>{{ content[related].title }}</span><ChevronRight class="rtl:rotate-180" aria-hidden="true" />
                    </NuxtLink>
                  </Button>
                </li>
              </Card>
            </nav>
          </article>

          <nav class="help-contents-rail" :aria-label="$t('help.onThisPage')">
            <h2 class="mb-2 px-3 text-sm font-semibold">{{ $t('help.onThisPage') }}</h2>
            <ul>
              <li v-for="[id, section] in sections" :key="id">
                <Button as-child variant="ghost" class="help-menu-link">
                  <NuxtLink :to="{ hash: '#' + id }" :aria-current="route.hash === '#' + id ? 'location' : undefined">{{ section.title }}</NuxtLink>
                </Button>
              </li>
            </ul>
          </nav>
        </div>

        <div v-else-if="!unknown || query" class="help-topic-layout">
          <Collapsible v-model:open="topicsOpen" class="help-topic-menu group">
            <CollapsibleTrigger as-child>
              <Button variant="ghost" class="min-h-11 w-full justify-between px-4 lg:hidden">
                {{ $t('help.allTopics') }}<ChevronDown class="help-disclosure-icon" aria-hidden="true" />
              </Button>
            </CollapsibleTrigger>
            <CollapsibleContent force-mount class="help-disclosure-content help-topic-menu-content" data-motion="fade">
              <nav :aria-label="$t('help.allTopics')" class="p-2 lg:p-3">
                <h2 class="mb-2 hidden px-3 text-sm font-semibold lg:block">{{ $t('help.allTopics') }}</h2>
                <ul>
                  <li v-for="{ group, id } in grouped" :key="group">
                    <Button as-child variant="ghost" class="help-menu-link">
                      <NuxtLink :to="{ path: '/help', query: {}, hash: '#' + id }" :aria-current="route.hash === '#' + id ? 'location' : undefined" @click="topicsOpen = false">
                        {{ $t('help.group.' + group) }}
                      </NuxtLink>
                    </Button>
                  </li>
                </ul>
              </nav>
            </CollapsibleContent>
          </Collapsible>

          <section v-if="query" class="min-w-0" aria-labelledby="help-results-heading">
            <h2 id="help-results-heading" class="text-xl font-semibold">{{ $t('help.results') }}</h2>
            <p role="status" class="mt-2 mb-4 text-sm text-muted-foreground">{{ results.length ? $t('help.resultCount', { count: n(results.length, 'count') }) : $t('help.noResults') }}</p>
            <Card v-if="results.length" as="ul" class="divide-y gap-0 py-0 shadow-none">
              <li v-for="result in results" :key="result.topic">
                <Button as-child variant="ghost" class="help-topic-link">
                  <NuxtLink :to="result.href">
                    <span class="min-w-0">
                      <span class="block font-semibold text-foreground">{{ result.title }}</span>
                      <span v-if="result.section" class="mt-1 block text-primary">{{ result.section }}</span>
                      <span class="mt-1 block font-normal leading-relaxed text-muted-foreground">{{ result.summary }}</span>
                    </span>
                    <ChevronRight class="mt-1 rtl:rotate-180" aria-hidden="true" />
                  </NuxtLink>
                </Button>
              </li>
            </Card>
            <Button as-child variant="link" class="mt-3 px-0"><NuxtLink to="/help">{{ $t('help.allTopics') }}</NuxtLink></Button>
          </section>

          <div v-else class="min-w-0 space-y-7">
            <section v-for="{ group, id, topics } in grouped" :key="group" class="min-w-0">
              <h2 :id="id" tabindex="-1" class="help-anchor mb-3 text-lg font-semibold">{{ $t('help.group.' + group) }}</h2>
              <Card as="ul" class="divide-y gap-0 py-0 shadow-none">
                <li v-for="item in topics" :key="item">
                  <Button as-child variant="ghost" class="help-topic-link">
                    <NuxtLink :to="helpPath(item)">
                      <span class="min-w-0">
                        <span class="block font-semibold text-foreground">{{ content[item].title }}</span>
                        <span class="mt-1 block font-normal leading-relaxed text-muted-foreground">{{ content[item].summary }}</span>
                      </span>
                      <ChevronRight class="mt-1 rtl:rotate-180" aria-hidden="true" />
                    </NuxtLink>
                  </Button>
                </li>
              </Card>
            </section>
          </div>
        </div>
      </template>
    </main>
  </div>
</template>

<style scoped>
.help-frame {
  inline-size: 100%;
  max-inline-size: 76rem;
  margin-inline: auto;
  padding-inline: var(--page-gutter);
}

.help-intro {
  display: grid;
  gap: 1rem 2rem;
  align-items: end;
  margin-block-end: 1.75rem;
  padding-block-end: 1.5rem;
  border-block-end: 1px solid var(--border);
}

.help-anchor,
.page-title {
  scroll-margin-block-start: 1rem;
}

.help-article-layout,
.help-topic-layout {
  display: grid;
  min-inline-size: 0;
  gap: 1rem 2rem;
}

.help-article-section {
  display: grid;
  gap: 1rem;
  min-inline-size: 0;
  margin-block-end: 2rem;
  padding-block-end: 2rem;
  border-block-end: 1px solid var(--border);
  overflow-wrap: anywhere;
}

.help-article-section:last-of-type {
  margin-block-end: 0;
  border-block-end: 0;
}

.help-steps {
  list-style-type: decimal;
  padding-inline: 2.5rem 1rem;
  border-inline-start: 2px solid var(--ring);
  border-radius: var(--radius-sm);
  background: var(--card);
  line-height: 1.6;
}

.help-steps > li {
  padding-block: 0.75rem;
  padding-inline-start: 0.25rem;
}

.help-steps > li + li {
  border-block-start: 1px solid var(--border);
}

.help-steps > li::marker {
  color: var(--primary);
  font-weight: 600;
}

.help-menu-link {
  justify-content: flex-start;
  inline-size: 100%;
  block-size: auto;
  min-block-size: 2.75rem;
  padding-inline: 0.75rem;
  padding-block: 0.5rem;
  text-align: start;
  white-space: normal;
  overflow-wrap: anywhere;
}

.help-menu-link[aria-current='location'] {
  background: var(--accent);
  color: var(--accent-foreground);
}

.help-topic-link {
  inline-size: 100%;
  block-size: auto;
  min-block-size: 2.75rem;
  justify-content: space-between;
  align-items: flex-start;
  padding-block: 0.875rem;
  padding-inline: 1rem;
  text-align: start;
  white-space: normal;
  overflow-wrap: anywhere;
}

.help-topic-menu {
  min-inline-size: 0;
  align-self: start;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--card);
}

.help-topic-menu-content[data-state='closed'] {
  display: none;
}

.help-contents-rail {
  display: none;
}

.help-disclosure-content[data-state='open'] {
  animation: help-content-appear var(--motion-disclosure) var(--motion-ease-out);
}

.help-disclosure-icon {
  transition: transform var(--motion-disclosure) var(--motion-ease-out);
}

[data-state='open'] > .help-disclosure-icon {
  transform: rotate(180deg);
}

@keyframes help-content-appear {
  from { opacity: 0; }
  to { opacity: 1; }
}

@media (min-width: 40rem) {
  .help-anchor,
  .page-title {
    scroll-margin-block-start: 5.5rem;
  }
}

@media (min-width: 64rem) {
  .help-intro {
    grid-template-columns: minmax(0, 1fr) minmax(20rem, 28rem);
  }

  .help-article-layout {
    grid-template-columns: minmax(0, 48rem) minmax(19rem, 1fr);
  }

  .help-topic-layout {
    grid-template-columns: 16rem minmax(0, 1fr);
  }

  .help-contents-rail,
  .help-topic-menu {
    position: sticky;
    inset-block-start: 5rem;
    align-self: start;
  }

  .help-contents-rail {
    display: block;
    border-inline-start: 1px solid var(--border);
    padding-inline-start: 0.5rem;
  }

  .help-topic-menu-content[data-state='closed'] {
    display: block;
  }
}

@media (prefers-reduced-motion: reduce) {
  .help-disclosure-icon {
    transition: none;
  }
}
</style>
