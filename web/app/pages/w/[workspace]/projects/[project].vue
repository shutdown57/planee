<script setup lang="ts">
import { Card, CardContent, CardHeader } from '~/components/ui/card'
import { Field, FieldLabel } from '~/components/ui/field'
import { Archive, ChartGantt, Clock, FolderKanban, LayoutGrid, List, MessageSquare, Plus, Users } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Badge } from '~/components/ui/badge'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs'
import { Input } from '~/components/ui/input'
import { Textarea } from '~/components/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'
import { Skeleton } from '~/components/ui/skeleton'
import { sortDirections, sortTasks, type BoardColumnSorts, type SortDirection, type TaskSort } from '~/lib/taskSort'
import { priorities, stages, type Person, type Project, type ProjectTasks, type Task, type Conversation } from '~/lib/types'

const { dateLabel } = usePlaneeFormats()
const { locale } = useI18n()
const route = useRoute()
const router = useRouter()
const { notifications, projectVersion } = usePlanee()
const wid = computed(() => String(route.params.workspace))
const pid = computed(() => String(route.params.project))
const base = computed(() => `/workspaces/${wid.value}/projects/${pid.value}`)
const project = ref<Project>()
const people = ref<Person[]>([])
const lead = computed(() => people.value.find(person => person.id === project.value?.lead_id))
const leadBusy = ref(false)
const model = ref<ProjectTasks>({tasks:[], dependencies:[], milestones:[]})
const agingRevision = ref(0)
const loading = ref(true)
const attempt = ref(0)
const failure = ref('')
const error = ref('')
const assignee = ref('all')
const priority = ref('all')
const label = ref('all')
const labels = computed(() => [...new Set(model.value.tasks.flatMap(task => task.labels))].sort())
const showArchived = ref(false)
const listSort = ref<TaskSort>('default')
const boardSort = ref<'default' | SortDirection>('default')
const columnSorts = ref<BoardColumnSorts>({})
watch(base, () => {
  listSort.value = 'default'
  boardSort.value = 'default'
  columnSorts.value = {}
})
const creating = ref(false)
const creationStatus = ref<Task['status']>('todo')
const editId = computed(() => typeof route.query.task === 'string' ? route.query.task : undefined)
const activeView = computed(() => {
  const view = route.query.view
  return view === 'gantt' || view === 'list' || view === 'aging' || view === 'chat' || view === 'people' ? view : 'board'
})
const boundedView = computed(() => activeView.value === 'board' || activeView.value === 'gantt' || activeView.value === 'list')
const helpTopic = computed(() => ({
  gantt: 'schedule', chat: 'messages', people: 'people', list: 'tasks', board: 'tasks', aging: 'projects',
} as const)[activeView.value])
const helpSection = computed(() => ({
  gantt: 'dates', chat: 'project-chat', people: 'invite', list: 'details', board: 'board', aging: 'aging',
} as const)[activeView.value])
const chatId = ref('')
const chatStatus = ref<'loading' | 'ready' | 'unavailable' | 'failed'>('loading')
const chatError = ref('')
const chatAttempt = ref(0)
const settings = reactive({ name:'', description:'', archived:false })
const matching = computed(() => model.value.tasks.filter(task =>
  (assignee.value === 'all' || (task.assignee_id || 'none') === assignee.value)
  && (priority.value === 'all' || task.priority === priority.value)
  && (label.value === 'all' || task.labels.includes(label.value.slice('label:'.length)))))
const boardTasks = computed(() => matching.value.filter(task => !task.archived))
const listTasks = computed(() => sortTasks(
  matching.value.filter(task => task.archived === showArchived.value), listSort.value, locale.value,
))
const readonly = computed(() => Boolean(project.value?.archived))
const observedRevision = ref<number>()
const settingsRevision = ref<number>()
const settingsStale = ref(false)
const settingsBusy = ref(false)
const settingsError = ref('')
let settingsSave: AbortController | undefined
let revisionCheck: AbortController | undefined
let revisionTimer: ReturnType<typeof setInterval> | undefined
let loadOrder = 0
let appliedLoad = 0

function adoptSettings(detail: Project) {
  Object.assign(settings, { name:detail.name, description:detail.description, archived:detail.archived })
  settingsRevision.value = detail.revision
  settingsStale.value = false
}

function applyProject(detail: Project, background: boolean) {
  const previous = project.value
  const dirty = previous && (settings.name !== previous.name || settings.description !== previous.description)
  const changed = previous && (previous.name !== detail.name || previous.description !== detail.description || previous.archived !== detail.archived)
  if (!background || !dirty) adoptSettings(detail)
  else if (changed) settingsStale.value = true
  else if (!settingsStale.value) settingsRevision.value = detail.revision
  project.value = detail
}

function isOlderProject(detail: Project) {
  const revision = project.value?.revision
  return revision !== undefined && (detail.revision === undefined || detail.revision < revision)
}

async function reconcileProject() {
  if (document.visibilityState !== 'visible' || loading.value || !project.value || revisionCheck) return
  const path = base.value
  const check = new AbortController()
  revisionCheck = check
  try {
    const latest = await api<{ revision: number }>(path + '/revision', { signal: check.signal })
    if (path !== base.value || check.signal.aborted || latest.revision === observedRevision.value) return
    await load(path, check.signal, true)
    if (path === base.value && !check.signal.aborted) agingRevision.value++
  } catch (err) {
    if (path !== base.value || check.signal.aborted) return
    if (err instanceof RequestError && [401, 403, 404].includes(err.status)) {
      failure.value = errorKey(err)
      project.value = undefined
      model.value = { tasks:[], dependencies:[], milestones:[] }
      people.value = []
    }
  } finally { if (revisionCheck === check) revisionCheck = undefined }
}

onMounted(() => {
  revisionTimer = setInterval(() => void reconcileProject(), 10_000)
  document.addEventListener('visibilitychange', reconcileProject)
  window.addEventListener('focus', reconcileProject)
})
onBeforeUnmount(() => {
  clearInterval(revisionTimer)
  revisionCheck?.abort()
  settingsSave?.abort()
  document.removeEventListener('visibilitychange', reconcileProject)
  window.removeEventListener('focus', reconcileProject)
})

function changeView(view: unknown) {
  if (typeof view === 'string') void router.replace({ query:{ ...route.query, view:view === 'board' ? undefined : view } })
}

async function load(path: string, signal?: AbortSignal, background = false) {
  const order = ++loadOrder
  const detail = await api<Project>(path, { signal })
  const [work, members] = await Promise.all([
    api<ProjectTasks>(path + '/tasks', { signal }), api<Person[]>(path + '/people', { signal }),
  ])
  if (signal?.aborted || path !== base.value || order < appliedLoad || isOlderProject(detail)) return
  appliedLoad = order
  applyProject(detail, background)
  observedRevision.value = detail.revision
  model.value = work
  people.value = members
}
watch([base, attempt], async ([path], _, onCleanup) => {
  revisionCheck?.abort()
  revisionCheck = undefined
  settingsSave?.abort()
  settingsSave = undefined
  settingsBusy.value = false
  settingsError.value = ''
  observedRevision.value = undefined
  const abort = new AbortController()
  onCleanup(() => abort.abort())
  loading.value = true
  project.value = undefined
  failure.value = ''
  chatId.value = ''
  creating.value = false
  showArchived.value = false
  assignee.value = 'all'; priority.value = 'all'; label.value = 'all'
  try { await load(path, abort.signal) }
  catch (e) { if (!abort.signal.aborted) failure.value = errorKey(e) }
  finally { if (!abort.signal.aborted) loading.value = false }
}, { immediate:true })

watch([activeView, base, chatAttempt], async ([view, path], _, onCleanup) => {
  chatId.value = ''
  chatStatus.value = 'loading'
  chatError.value = ''
  if (view !== 'chat') return

  const abort = new AbortController()
  onCleanup(() => abort.abort())
  try {
    const result = await api<Conversation[]>(`/workspaces/${wid.value}/chats`, { signal: abort.signal })
    if (abort.signal.aborted || path !== base.value) return
    chatId.value = result.find(item => item.project_id === pid.value)?.id || ''
    chatStatus.value = chatId.value ? 'ready' : 'unavailable'
  } catch (e) {
    if (abort.signal.aborted || path !== base.value) return
    chatError.value = errorKey(e)
    chatStatus.value = 'failed'
  }
}, { immediate: true })

watch(() => notifications.value[0], (item) => {
  if (item?.project_id !== pid.value || item.kind === 'chat' || loading.value) return
  if (item.kind === 'invitation_accepted') void loadPeople()
  else void refresh()
})

async function refresh() {
  if (activeView.value === 'aging') agingRevision.value++
  const path = base.value
  try { await load(path, undefined, true) }
  catch (e) { if (path === base.value) error.value = errorKey(e) }
}
async function loadPeople() {
  const path = base.value
  try {
    const updated = await api<Person[]>(path + '/people')
    if (path === base.value) people.value = updated
  } catch (e) { error.value = errorKey(e) }
}
async function refreshPeopleAndLead() {
  const path = base.value
  try {
    const [detail, members] = await Promise.all([api<Project>(path), api<Person[]>(path + '/people')])
    if (path !== base.value) return
    if (project.value && !isOlderProject(detail)) applyProject(detail, true)
    people.value = members
  } catch (err) { error.value = errorKey(err) }
}
async function saveLead(value: unknown) {
  if (typeof value !== 'string' || !project.value || leadBusy.value) return
  const path = base.value
  leadBusy.value = true
  error.value = ''
  try {
    const result = await api<Project>(path + '/lead', { method: 'PUT', headers: projectRevisionHeader(project.value.revision), body: { lead_id: value === 'none' ? null : value } })
    if (path === base.value && project.value && !isOlderProject(result)) applyProject({ ...result, role: project.value.role }, true)
  } catch (err) {
    if (path === base.value) { error.value = errorKey(err); void reconcileProject() }
  }
  finally { leadBusy.value = false }
}
function create(status: Task['status'] = 'todo') {
  creationStatus.value = status
  creating.value = true
  void loadPeople()
}
function edit(id: string) {
  creating.value = false
  void loadPeople()
  void router.replace({ query:{ ...route.query, task:id } })
}
function closeTask() {
  creating.value = false
  if (route.query.task) void router.replace({ query:{ ...route.query, task:undefined } })
}
async function mutate(path: string, method: string, body: unknown) {
  error.value = ''
  try { await api(base.value + path, { method, body }); await refresh() }
  catch (e) { error.value = errorKey(e); await refresh() }
}
function move(task: Task, status: Task['status'], before?: string) {
  return mutate('/tasks/' + task.id + '/move', 'POST', { status, before_id:before, version:task.version })
}
function patchDates(task: Task, start: string, finish: string) {
  const { title, description, status, priority, assignee_id, labels, archived, version } = task
  return mutate('/tasks/' + task.id, 'PUT', {
    title, description, status, priority, assignee_id, labels, archived, version, start_date:start, finish_date:finish,
  })
}
async function saveSettings(archived = settings.archived) {
  if (!project.value || settingsStale.value || settingsBusy.value) return
  const path = base.value
  const save = new AbortController()
  settingsSave = save
  settingsBusy.value = true
  settingsError.value = ''
  try {
    const result = await api<Project>(path, {
      method: 'PATCH', headers: projectRevisionHeader(settingsRevision.value), body: { ...settings, archived }, signal: save.signal,
    })
    if (save.signal.aborted || path !== base.value || !project.value) return
    if (!isOlderProject(result)) project.value = { ...result, role: project.value.role }
    adoptSettings(project.value)
    projectVersion.value++
  } catch (err) {
    if (save.signal.aborted || path !== base.value) return
    settingsError.value = errorKey(err)
    if (settingsError.value === 'errors.projectConflict' || settingsError.value === 'errors.projectRevisionRequired') {
      try {
        await load(path, save.signal, true)
        if (!save.signal.aborted && path === base.value && !settingsStale.value && settingsError.value === 'errors.projectConflict') {
          settingsError.value = 'errors.projectChangedRetry'
        }
      }
      catch { /* Keep the save error visible. The next revision check can retry the refresh. */ }
    }
  } finally {
    if (settingsSave === save) {
      settingsSave = undefined
      settingsBusy.value = false
    }
  }
}
</script>

<template>
  <div class="page-content project-page" :data-bounded="boundedView ? '' : undefined">
    <div v-if="loading" class="space-y-4" role="status">
      <span class="sr-only">{{ $t('ui.loadingProject') }}</span>
      <Skeleton class="h-8 w-full max-w-64" />
      <Skeleton class="h-10 w-full max-w-md" />
      <div aria-hidden="true" class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Skeleton v-for="lane in 4" :key="lane" class="h-40" />
      </div>
    </div>
    <LoadFailure v-else-if="failure" :error="failure" @retry="attempt++" />
    <template v-else-if="project">
      <header class="page-heading project-heading">
        <div class="min-w-0 space-y-1.5">
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <h1 class="page-title break-words"><bdi>{{ project.name }}</bdi></h1>
            <Badge v-if="project.archived" variant="secondary"><Archive aria-hidden="true" />{{ $t('ui.archived') }}</Badge>
          </div>
          <p v-if="project.description" class="page-subtitle mt-0 whitespace-pre-wrap"><bdi>{{ project.description }}</bdi></p>
          <dl v-if="lead" class="flex flex-wrap items-baseline gap-x-2 text-sm">
            <dt class="text-muted-foreground">{{ $t('agents.projectLead') }}</dt>
            <dd class="min-w-0 break-words font-medium"><bdi>{{ lead.name }}</bdi></dd>
          </dl>
        </div>
        <Button v-if="!readonly" class="primary-action" @click="create()"><Plus :size="17" aria-hidden="true" /> {{ $t('ui.newTask') }}</Button>
      </header>
      <Tabs :model-value="activeView" :class="boundedView ? 'project-tabs gap-3' : 'mb-5'" @update:model-value="changeView">
        <div class="project-viewbar">
          <TabsList class="project-view-tabs h-auto w-fit max-w-full flex-wrap justify-start gap-1 bg-transparent p-0">
            <TabsTrigger value="board"><LayoutGrid :size="15" aria-hidden="true" /> {{ $t('ui.kanban') }}</TabsTrigger>
            <TabsTrigger value="gantt"><ChartGantt :size="15" aria-hidden="true" /> {{ $t('ui.gantt') }}</TabsTrigger>
            <TabsTrigger value="list"><List :size="15" aria-hidden="true" /> {{ $t('ui.list') }}</TabsTrigger>
            <TabsTrigger value="aging"><Clock :size="15" aria-hidden="true" /> {{ $t('ui.agingWork') }}</TabsTrigger>
            <TabsTrigger value="chat"><MessageSquare :size="15" aria-hidden="true" /> {{ $t('ui.chat') }}</TabsTrigger>
            <TabsTrigger value="people"><Users :size="15" aria-hidden="true" /> {{ $t('ui.people') }}</TabsTrigger>
          </TabsList>
          <ContextHelp class="project-context-help" :topic="helpTopic" :section="helpSection" />
        </div>
        <TabsContent :value="activeView" :class="boundedView ? 'project-tab-content' : 'mt-3'">
      <FeedbackAlert v-if="error" class="mb-4">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
      <div v-if="activeView === 'board' || activeView === 'list'" class="project-filters project-filterbar">
        <Select v-model="assignee"><SelectTrigger :aria-label="$t('ui.filterByAssignee')" class="w-36"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="all">{{ $t('ui.allAssignees') }}</SelectItem><SelectItem value="none">{{ $t('ui.unassigned') }}</SelectItem><SelectItem v-for="person in people" :key="person.id" :value="person.id"><bdi>{{ person.name }}</bdi></SelectItem></SelectContent></Select>
        <Select v-model="priority"><SelectTrigger :aria-label="$t('ui.filterByPriority')" class="w-36 capitalize"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="all">{{ $t('ui.allPriorities') }}</SelectItem><SelectItem v-for="item in priorities" :key="item" :value="item" class="capitalize">{{ $t('priority.' + item) }}</SelectItem></SelectContent></Select>
        <Select v-if="labels.length" v-model="label"><SelectTrigger :aria-label="$t('ui.filterByLabel')" class="w-36"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="all">{{ $t('ui.allLabels') }}</SelectItem><SelectItem v-for="item in labels" :key="item" :value="'label:' + item">{{ item }}</SelectItem></SelectContent></Select>
        <Select v-if="activeView === 'board'" v-model="boardSort">
          <SelectTrigger :aria-label="$t('sort.boardLabel')"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="default">{{ $t('sort.byStatus') }}</SelectItem>
            <SelectItem v-for="direction in sortDirections" :key="direction" :value="direction">{{ $t('sort.board.' + direction) }}</SelectItem>
          </SelectContent>
        </Select>
        <TaskSortSelect v-else v-model="listSort" />
        <Button v-if="activeView === 'list'" size="sm" variant="ghost" :aria-pressed="showArchived" @click="showArchived = !showArchived"><Archive :size="15" aria-hidden="true" /> {{ showArchived ? $t('ui.showActive') : $t('ui.showArchived') }}</Button>
      </div>
      <TaskBoard v-if="activeView === 'board'" v-model:column-sorts="columnSorts" :tasks="model.tasks" :visible-tasks="boardTasks" :sort="boardSort" :people="people" :readonly="readonly" @edit="edit" @create="create" @move="move" />
      <LazyProjectGantt v-else-if="activeView === 'gantt'" :tasks="model.tasks" :dependencies="model.dependencies" :milestones="model.milestones" :base="base" :readonly="readonly" :revision="project.revision" @edit="edit" @patch-dates="patchDates" @changed="refresh" />
      <AgingWorkList v-else-if="activeView === 'aging'" :base="base" :people="people" :revision="agingRevision" @open="edit" />
      <section v-else-if="activeView === 'list'" class="project-task-list" :aria-label="$t('ui.projectTasks')">
        <EmptyState v-if="!listTasks.length" :title="$t(showArchived ? 'ui.noArchivedTasks' : 'ui.noMatchingTasks')"><template #icon><List /></template></EmptyState>
        <Card as="ul" v-else class="project-scroll min-h-0 flex-1 divide-y block gap-0 overflow-y-auto py-0 shadow-none" tabindex="0" :aria-label="$t('ui.projectTasks')">
          <li v-for="task in listTasks" :key="task.id" class="project-task-row flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2">
            <Button variant="link" class="h-auto min-h-9 min-w-0 flex-1 justify-start whitespace-normal p-0 text-start text-card-foreground" type="button" @click="edit(task.id)"><bdi class="task-title min-w-0">{{ task.title }}</bdi></Button>
            <div class="flex max-w-full flex-wrap items-center gap-2">
              <Badge variant="outline" class="project-status [color:var(--item-status)]" :class="stages.find(stage => stage.id === task.status)?.color">{{ $t('status.' + task.status) }}</Badge>
              <time v-if="task.finish_date" :datetime="task.finish_date" class="text-xs text-muted-foreground tabular-nums">{{ dateLabel(task.finish_date) }}</time>
            </div>
          </li>
        </Card>
      </section>
      <ChatThread v-else-if="activeView === 'chat' && chatId" :key="chatId" :workspace="wid" :conversation="chatId" :title="project.name" :readonly="readonly" />
      <section v-else-if="activeView === 'people'" class="max-w-3xl space-y-7">
        <MembershipPanel :base="base" scope="project" :role="project.role || 'contributor'" :revision="observedRevision" @changed="refreshPeopleAndLead" />
        <Card v-if="project.role === 'manager'" as="section" class="gap-4 shadow-none">
          <CardHeader>
            <h2 class="flex min-w-0 items-center gap-2 text-base font-semibold"><FolderKanban :size="17" aria-hidden="true" />{{ $t('ui.projectSettings') }}</h2>
          </CardHeader>
          <CardContent>
          <Field v-if="!readonly" class="mb-4 max-w-72 gap-2">
            <FieldLabel for="project-lead">{{ $t('agents.projectLead') }}</FieldLabel>
            <Select :model-value="project.lead_id || 'none'" :disabled="leadBusy" @update:model-value="saveLead">
              <SelectTrigger id="project-lead" class="w-full"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value="none">{{ $t('ui.unassigned') }}</SelectItem><SelectItem v-for="person in people" :key="person.id" :value="person.id"><bdi>{{ person.name }}</bdi></SelectItem></SelectContent>
            </Select>
          </Field>
          <form class="space-y-4" @submit.prevent="saveSettings()">
          <FeedbackAlert v-if="settingsError && !(settingsStale && settingsError === 'errors.projectConflict')">{{ $t(settingsError, $t('errors.generic')) }}</FeedbackAlert>
          <Field class="gap-2"><FieldLabel for="edit-project-name">{{ $t('ui.projectName') }}</FieldLabel><Input dir="auto" id="edit-project-name" v-model="settings.name" :disabled="settingsBusy" required /></Field>
          <Field class="gap-2"><FieldLabel for="edit-project-description">{{ $t('ui.description') }}</FieldLabel><Textarea dir="auto" id="edit-project-description" v-model="settings.description" :disabled="settingsBusy" /></Field>
          <div v-if="settingsStale" role="status" class="space-y-2">
            <p>{{ $t('errors.projectConflict') }}</p>
            <Button type="button" variant="outline" :disabled="settingsBusy" @click="adoptSettings(project); settingsError = ''">{{ $t('ui.loadSavedProject') }}</Button>
          </div>
          <div class="flex flex-wrap gap-2"><Button type="submit" :disabled="settingsBusy || settingsStale">{{ $t('ui.saveSettings') }}</Button><Button type="button" variant="outline" :disabled="settingsBusy || settingsStale" @click="saveSettings(!settings.archived)">{{ settings.archived ? $t('ui.restoreProject') : $t('ui.archiveProject') }}</Button></div>
          </form>
          </CardContent>
        </Card>
      </section>
      <template v-else-if="activeView === 'chat'">
        <p v-if="chatStatus === 'loading'" class="loading-panel" role="status">{{ $t('ui.loadingProjectChat') }}</p>
        <div v-else class="space-y-3">
          <FeedbackAlert v-if="chatStatus === 'failed'">{{ $t(chatError, $t('errors.generic')) }}</FeedbackAlert>
          <EmptyState v-else :title="$t('ui.conversationUnavailable')"><template #icon><MessageSquare /></template></EmptyState>
          <Button variant="outline" @click="chatAttempt++">{{ $t('ui.retry') }}</Button>
        </div>
      </template>
        </TabsContent>
      </Tabs>
      <TaskSheet :base="base" :task-id="editId" :people="people" :status="creationStatus" :open="creating || !!editId" :readonly="readonly" :project-revision="observedRevision" :can-delete="project?.role === 'manager'" @close="closeTask" @saved="refresh" @deleted="refresh" />
    </template>
  </div>
</template>

<style scoped>
h2 { overflow-wrap: anywhere; text-wrap: balance; }

.project-heading {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
}
.project-viewbar { border-block-end: 1px solid var(--border); }

.project-view-tabs :deep([data-slot="tabs-trigger"]) {
  border-radius: var(--radius-md) var(--radius-md) 0 0;
  border-block-end: 2px solid transparent;
  box-shadow: none;
  transition: none;
}

.project-view-tabs :deep([data-state="active"]) {
  background: var(--accent);
  border-block-end-color: var(--primary);
  color: var(--accent-foreground);
}

.project-filterbar { padding-block-start: .25rem; }
.project-task-row:focus-within { background: var(--accent); }
.project-status { border-color: var(--border); }

@container project (width < 36rem) {
  .project-heading { grid-template-columns: minmax(0, 1fr); justify-items: start; }
  .project-view-tabs { display: grid; width: 100%; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .project-view-tabs :deep([data-slot="tabs-trigger"]) {
    white-space: normal;
    overflow-wrap: anywhere;
    justify-content: start;
    text-align: start;
    padding-inline: .375rem;
  }
}

@container project (width < 29rem) {
  .project-view-tabs :deep([data-slot="tabs-trigger"]) {
    font-size: .8125rem;
    white-space: nowrap;
  }
  .project-view-tabs :deep([data-slot="tabs-trigger"] svg) { display: none; }
}

@container project (width < 22rem) {
  .project-view-tabs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
