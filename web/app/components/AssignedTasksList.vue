<script setup lang="ts">
import { CheckSquare } from '@lucide/vue'
import { Badge } from '~/components/ui/badge'
import { Button } from '~/components/ui/button'
import { Card } from '~/components/ui/card'
import { Skeleton } from '~/components/ui/skeleton'
import { sortTasks, type TaskSort } from '~/lib/taskSort'
import { projectPath, todayCalendarDate, type AssignedTask, type Person, type Project } from '~/lib/types'

const props = defineProps<{ workspaceId?: string }>()
const { user, workspaces, loadWorkspaces } = usePlanee()
const { dateLabel } = usePlaneeFormats()
const { t, locale } = useI18n()
const tasks = ref<AssignedTask[]>([])
const sort = ref<TaskSort>('default')
const failure = ref('')
const loading = ref(true)
const revision = ref(0)
const today = ref(todayCalendarDate())
const heading = ref<HTMLElement>()
const opening = ref(false)
const closing = ref(false)
const drawerFailure = ref('')
const drawer = shallowRef<{ task: AssignedTask; project: Project; people: Person[]; base: string }>()
let pendingDrawer: AbortController | undefined
let openingTaskId: string | undefined
let trigger: HTMLElement | undefined

const scope = computed(() => workspaces.value.find(item => item.id === props.workspaceId))
const orderedTasks = computed(() => sortTasks(tasks.value, sort.value, locale.value))
const groups = computed(() => [
  { title: t('ui.overdue'), tasks: orderedTasks.value.filter(task => task.finish_date && task.finish_date < today.value && task.status !== 'done') },
  { title: t('ui.upcoming'), tasks: orderedTasks.value.filter(task => task.finish_date && task.finish_date >= today.value && task.status !== 'done') },
  { title: t('ui.undated'), tasks: orderedTasks.value.filter(task => !task.finish_date && task.status !== 'done') },
  { title: t('ui.done'), tasks: orderedTasks.value.filter(task => task.status === 'done') },
].filter(group => group.tasks.length))

function closeDrawer(restoreFocus = true) {
  pendingDrawer?.abort()
  pendingDrawer = undefined
  openingTaskId = undefined
  drawer.value = undefined
  opening.value = false
  closing.value = false
  const opener = trigger
  trigger = undefined
  if (restoreFocus && opener) void nextTick(() => (opener.isConnected ? opener : heading.value)?.focus())
}

function restoreDrawerFocus(event: Event) {
  if (!closing.value) return
  event.preventDefault()
  closeDrawer()
}

function refresh() {
  today.value = todayCalendarDate()
  revision.value++
}

function refreshVisible() {
  refresh()
  void loadWorkspaces().catch(() => { /* The task request reports its own access errors. */ })
}

function restorePage(event: PageTransitionEvent) {
  if (event.persisted) refreshVisible()
}

watch([() => props.workspaceId, () => user.value?.id, revision], async ([workspaceId, userId], [oldWorkspace, oldUser], onCleanup) => {
  const request = new AbortController()
  onCleanup(() => request.abort())
  if (workspaceId !== oldWorkspace || userId !== oldUser) {
    tasks.value = []
    sort.value = 'default'
    closeDrawer(false)
    drawerFailure.value = ''
  }
  if (!userId) return
  loading.value = true
  failure.value = ''
  try {
    const path = workspaceId === undefined ? '/my-tasks' : `/workspaces/${workspaceId}/my-tasks`
    const result = await api<AssignedTask[]>(path, { signal: request.signal })
    if (request.signal.aborted) return
    tasks.value = result
    const selectedTaskId = openingTaskId ?? drawer.value?.task.id
    if (selectedTaskId && !result.some(task => task.id === selectedTaskId)) closeDrawer()
  } catch (error) {
    if (request.signal.aborted) return
    tasks.value = []
    failure.value = errorKey(error)
    closeDrawer()
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}, { immediate: true })

async function openTask(task: AssignedTask, event: MouseEvent) {
  pendingDrawer?.abort()
  const request = new AbortController()
  pendingDrawer = request
  openingTaskId = task.id
  trigger = event.currentTarget instanceof HTMLElement ? event.currentTarget : undefined
  opening.value = true
  drawerFailure.value = ''
  const base = `/workspaces/${task.workspace_id}/projects/${task.project_id}`
  try {
    const [project, people] = await Promise.all([
      api<Project>(base, { signal: request.signal }),
      api<Person[]>(base + '/people', { signal: request.signal }),
    ])
    if (!request.signal.aborted) drawer.value = { task, project, people, base }
  } catch (error) {
    if (request.signal.aborted) return
    drawerFailure.value = errorKey(error)
    if (error instanceof RequestError && [401, 403, 404].includes(error.status)) refreshVisible()
  } finally {
    if (pendingDrawer === request) {
      pendingDrawer = undefined
      openingTaskId = undefined
      opening.value = false
    }
  }
}

function unavailable(code: string) {
  drawerFailure.value = code
  closeDrawer()
  refreshVisible()
}

onMounted(() => {
  window.addEventListener('focus', refreshVisible)
  window.addEventListener('pageshow', restorePage)
})
onBeforeUnmount(() => {
  window.removeEventListener('focus', refreshVisible)
  window.removeEventListener('pageshow', restorePage)
  closeDrawer(false)
})
</script>

<template>
  <div class="page-content max-w-6xl">
    <div class="page-heading">
      <div class="min-w-0">
        <h1 ref="heading" tabindex="-1" class="page-title break-words">{{ $t(workspaceId === undefined ? 'ui.allMyTasks' : 'ui.myTasks') }}</h1>
        <i18n-t v-if="scope" keypath="ui.myTasksInWorkspace" tag="p" class="page-subtitle">
          <template #workspace><bdi>{{ scope.name }}</bdi></template>
        </i18n-t>
        <p v-else-if="workspaceId === undefined" class="page-subtitle">{{ $t('ui.myTasksAcrossWorkspaces') }}</p>
      </div>
      <ContextHelp topic="find-work" section="my-tasks" />
    </div>
    <FeedbackAlert v-if="drawerFailure" class="mb-4">{{ $t(drawerFailure, $t('errors.generic')) }}</FeedbackAlert>
    <p v-if="opening" role="status" class="mb-3 text-sm text-muted-foreground">{{ $t('ui.loadingTask') }}</p>
    <div v-if="failure" class="space-y-3">
      <FeedbackAlert>{{ $t(failure, $t('errors.generic')) }}</FeedbackAlert>
      <Button variant="outline" type="button" @click="refreshVisible">{{ $t('ui.retry') }}</Button>
    </div>
    <Card v-else-if="loading && !tasks.length" role="status" class="gap-3 p-4 shadow-none">
      <span class="text-sm text-muted-foreground">{{ $t('ui.loadingYourTasks') }}</span>
      <Skeleton v-for="row in 4" :key="row" aria-hidden="true" class="h-10 w-full motion-reduce:animate-none" />
    </Card>
    <EmptyState v-else-if="!tasks.length" :title="$t('ui.noAssignedTasks')" :description="$t('ui.tasksAssignedToYouWillAppearHere')"><template #icon><CheckSquare /></template></EmptyState>
    <div v-else class="space-y-6">
      <div class="flex justify-start border-b pb-3 sm:justify-end">
        <TaskSortSelect v-model="sort" />
      </div>
      <section v-for="group in groups" :key="group.title">
        <h2 class="mb-2 text-sm font-semibold">{{ group.title }}</h2>
        <Card as="ul" class="divide-y block gap-0 py-0 shadow-none">
          <li v-for="task in group.tasks" :key="task.id">
            <Button variant="ghost" type="button" class="grid h-auto min-h-13 w-full grid-cols-[minmax(0,1fr)_auto] justify-items-start gap-x-3 gap-y-1 whitespace-normal rounded-none px-4 py-3 text-start sm:grid-cols-[minmax(0,1fr)_minmax(5rem,auto)_5.5rem]" @click="openTask(task, $event)">
              <span class="min-w-0">
                <bdi class="block [overflow-wrap:anywhere]">{{ task.title }}</bdi>
                <span class="mt-0.5 flex flex-wrap items-baseline gap-x-2 gap-y-1 text-xs font-normal text-muted-foreground [overflow-wrap:anywhere]">
                  <bdi v-if="workspaceId === undefined">{{ task.workspace_name }}</bdi>
                  <bdi>{{ task.project_name }}</bdi>
                </span>
              </span>
              <Badge variant="secondary" class="justify-self-end whitespace-normal sm:justify-self-start">{{ $t('status.' + task.status) }}</Badge>
              <time v-if="task.finish_date" :datetime="task.finish_date" class="col-start-2 justify-self-end text-xs font-normal tabular-nums text-muted-foreground sm:col-start-auto">{{ dateLabel(task.finish_date) }}</time>
            </Button>
          </li>
        </Card>
      </section>
    </div>
    <TaskSheet v-if="drawer" :key="drawer.task.id" :base="drawer.base" :task-id="drawer.task.id" :people="drawer.people" :readonly="drawer.project.archived" :open="!closing"
      :project-link="projectPath(drawer.task.workspace_id, drawer.task.project_id) + '?task=' + drawer.task.id" @close="closing = true" @close-auto-focus="restoreDrawerFocus" @saved="refresh" @unavailable="unavailable" />
  </div>
</template>
