<script setup lang="ts">
import { Field, FieldLabel } from '~/components/ui/field'
import { Gantt, escapeHTML, type GanttStatic } from 'dhtmlx-gantt'
import 'dhtmlx-gantt/codebase/dhtmlxgantt.css'
import { AlertTriangle, ChevronDown, Link2, Milestone as MilestoneIcon, Plus, X } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert'
import { Card } from '~/components/ui/card'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Input } from '~/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'
import { fromPersianDate, toPersianDate } from '~/lib/persianDate'
import { type Dependency, type Milestone, type Task } from '~/lib/types'

const { t, locale } = useI18n()
const { calendar, dateLocale, numberingSystem } = useCalendarPreference()
const colorMode = useColorMode()
const { dateLabel } = usePlaneeFormats()
const props = defineProps<{ tasks:Task[]; dependencies:Dependency[]; milestones:Milestone[]; base:string; readonly?:boolean; revision?:number }>()
const emit = defineEmits<{ edit:[id:string]; patchDates:[task:Task, start:string, finish:string]; changed:[] }>()
const container = useTemplateRef('timeline')
const taskDatesId = useId()
const scheduleDetailsId = useId()
const openDetails = ref<'dates' | 'links'>()
let chart: GanttStatic | undefined
let resizeObserver: ResizeObserver | undefined
let resizeFrame = 0
const unit = ref<'day' | 'week' | 'month'>('week')
const error = ref('')
const dialog = ref<'dependency' | 'milestone'>()
const predecessor = ref('')
const successor = ref('')
const milestone = reactive({ id:'', title:'', date:'' })
const milestoneRevision = ref<number>()
const busy = ref(false)
const active = computed(() => props.tasks.filter(task => !task.archived))
const dated = computed(() => active.value.filter(task => task.start_date && task.finish_date))
const unscheduled = computed(() => active.value.filter(task => !task.start_date || !task.finish_date))
const hasTimeline = computed(() => Boolean(dated.value.length || props.milestones.length))
const byId = computed(() => new Map(active.value.map(task => [task.id, task])))
const links = computed(() => props.dependencies.filter(link => byId.value.has(link.predecessor_id) && byId.value.has(link.successor_id)))
const conflicts = computed(() => links.value.filter(link => {
  const finish = byId.value.get(link.predecessor_id)?.finish_date
  const start = byId.value.get(link.successor_id)?.start_date
  return Boolean(finish && start && start <= finish)
}))

function calendarDate(value: string) {
  const [year, month, day] = value.split('-').map(Number)
  return new Date(year!, month! - 1, day!)
}
function dayOffset(date: Date, offset: number) {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate() + offset)
}
function dateKey(date: Date) {
  return [date.getFullYear(), date.getMonth() + 1, date.getDate()].map(value => String(value).padStart(2,'0')).join('-')
}
function draw() {
  const gantt = chart
  if (!gantt) return
  const { x, y } = gantt.getScrollState()
  gantt.config.readonly = Boolean(props.readonly)
  const language = dateLocale.value
  const dateOptions = { calendar: calendar.value, numberingSystem: numberingSystem.value }
  const day = new Intl.DateTimeFormat(language, { ...dateOptions, weekday: 'short', day: 'numeric' })
  const month = new Intl.DateTimeFormat(language, { ...dateOptions, month: 'long', year: 'numeric' })
  const week = new Intl.DateTimeFormat(language, { ...dateOptions, month: 'short', day: 'numeric' })
  const weekScale = { unit: calendar.value === 'persian' ? 'persian_week' : 'week', step: 1, format: week.format }
  const monthScale = { unit: calendar.value === 'persian' ? 'persian_month' : 'month', step: 1, format: month.format }
  gantt.config.scales = unit.value === 'day' ? [{ unit: 'day', step: 1, format: day.format }]
    : unit.value === 'week' ? [monthScale, weekScale]
      : [monthScale]
  gantt.clearAll()
  const dates = dated.value.map(task => ({
    id:task.id, text:task.title, start_date:calendarDate(task.start_date!),
    end_date:dayOffset(calendarDate(task.finish_date!), 1), status:task.status,
  }))
  const scheduled = new Set(dates.map(task => task.id))
  gantt.parse({
    data:[...dates, ...props.milestones.map(item => ({
      id:'milestone:' + item.id, text:item.title, start_date:calendarDate(item.date), type:'milestone', duration:0,
    }))],
    links:links.value.filter(link => scheduled.has(link.predecessor_id) && scheduled.has(link.successor_id))
      .map(link => ({ id:link.predecessor_id + ':' + link.successor_id, source:link.predecessor_id, target:link.successor_id, type:'0' })),
  })
  gantt.setSizes()
  gantt.scrollTo(x, y)
}

function initChart() {
  if (!container.value) return
  chart?.destructor()
  const gantt = Gantt.getGanttInstance()
  chart = gantt
  gantt.setSkin(colorMode.value === 'dark' ? 'dark' : 'terrace')
  gantt.config.autosize = false
  gantt.config.grid_width = 230
  gantt.i18n.setLocale(locale.value)
  // DHTMLX mirrors the coordinates itself. The host stays LTR so the
  // browser does not also reverse the layout columns and scroll offsets.
  gantt.config.rtl = locale.value === 'fa'
  if (calendar.value === 'persian') {
    const dates = gantt.date as typeof gantt.date & Record<string, unknown>
    dates.persian_month_start = (date: Date) => calendarDate(fromPersianDate(toPersianDate(dateKey(date)).set({ day: 1 })))
    dates.add_persian_month = (date: Date, amount: number) => calendarDate(fromPersianDate(toPersianDate(dateKey(date)).add({ months: amount })))
    dates.persian_week_start = (date: Date) => dayOffset(date, -((date.getDay() + 1) % 7))
    dates.add_persian_week = (date: Date, amount: number) => dayOffset(date, 7 * amount)
  }
  if (gantt.config.rtl) {
    gantt.config.layout = {
      css: 'gantt_container',
      rows: [
        { cols: [
          { view: 'scrollbar', id: 'scrollVer' },
          { view: 'timeline', scrollX: 'scrollHor', scrollY: 'scrollVer' },
          { view: 'grid', scrollY: 'scrollVer' },
        ] },
        { view: 'scrollbar', id: 'scrollHor' },
      ],
    }
  }
  const taskText = (value: unknown) => '<bdi>' + escapeHTML(String(value || '')) + '</bdi>'
  gantt.config.columns = [{ name:'text', label:t('ui.task'), width:'*', tree:false, template:task => taskText(task.text) }]
  gantt.config.row_height = 42
  gantt.config.scale_height = 48
  gantt.config.min_column_width = 58
  gantt.config.drag_links = false
  gantt.config.drag_progress = false
  gantt.config.details_on_dblclick = false
  gantt.config.show_errors = false
  gantt.templates.task_text = (_start, _end, task) => taskText(task.text)
  gantt.attachEvent('onGanttRender', () => {
    // The library uses exclusive end dates. Describe the same inclusive dates shown in the form.
    for (const element of container.value?.querySelectorAll<HTMLElement>('[data-task-id][aria-label]') || []) {
      const key = element.dataset.taskId
      const task = key ? byId.value.get(key) : undefined
      if (task?.start_date && task.finish_date) {
        element.setAttribute('aria-label', t('ui.scheduledTask', {
          name: isolate(task.title), start: dateLabel(task.start_date), finish: dateLabel(task.finish_date),
        }))
      } else if (key?.startsWith('milestone:')) {
        const item = props.milestones.find(milestone => 'milestone:' + milestone.id === key)
        if (item) element.setAttribute('aria-label', t('ui.scheduledMilestone', { name: isolate(item.title), date: dateLabel(item.date) }))
      }
    }
  })
  gantt.templates.task_class = (_start, _end, task) => task.status ? 'planee-gantt-' + task.status : ''
  gantt.attachEvent('onTaskClick', (id) => {
    const key = String(id)
    if (key.startsWith('milestone:')) {
      const selected = props.milestones.find(item => 'milestone:' + item.id === key)
      if (selected && !props.readonly) editMilestone(selected)
    } else emit('edit', key)
    return true
  })
  gantt.attachEvent('onBeforeTaskChanged', (id, _mode, previous) => {
    const task = byId.value.get(String(id))
    if (!task || props.readonly) return false
    const current = gantt.getTask(id)
    if (!current.start_date || !current.end_date) return false
    if (previous.start_date?.getTime() === current.start_date.getTime() && previous.end_date?.getTime() === current.end_date.getTime()) return false
    emit('patchDates', task, dateKey(current.start_date), dateKey(dayOffset(current.end_date, -1)))
    return false
  })
  gantt.init(container.value)
  draw()
}

function scrollTimeline(event: KeyboardEvent) {
  const gantt = chart
  if (!gantt || event.target !== event.currentTarget || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
  const { x, y } = gantt.getScrollState()
  const row = gantt.config.row_height
  const page = Math.max(row, (container.value?.clientHeight ?? 0) - (gantt.config.scale_height ?? 0) - row)
  const delta = {
    ArrowLeft: [-64, 0], ArrowRight: [64, 0], ArrowUp: [0, -row], ArrowDown: [0, row],
    PageUp: [0, -page], PageDown: [0, page],
  }[event.key]
  if (!delta) return
  const [horizontal = 0, vertical = 0] = delta
  gantt.scrollTo(x + horizontal, y + vertical)
  const position = gantt.getScrollState()
  if (x !== position.x || y !== position.y) event.preventDefault()
}

function toggleDetails(panel: 'dates' | 'links') {
  openDetails.value = openDetails.value === panel ? undefined : panel
}

onMounted(() => {
  initChart()
  resizeObserver = new ResizeObserver(([entry]) => {
    if (!entry?.contentRect.width || !entry.contentRect.height) return
    cancelAnimationFrame(resizeFrame)
    resizeFrame = requestAnimationFrame(() => {
      const gantt = chart
      if (!gantt || !hasTimeline.value) return
      const { x, y } = gantt.getScrollState()
      gantt.setSizes()
      gantt.scrollTo(x, y)
    })
  })
  if (container.value) resizeObserver.observe(container.value)
})
watch([locale, calendar], initChart, { flush: 'post' })
watch(() => colorMode.value, value => {
  const gantt = chart
  if (!gantt) return
  const { x, y } = gantt.getScrollState()
  gantt.setSkin(value === 'dark' ? 'dark' : 'terrace')
  gantt.scrollTo(x, y)
}, { flush: 'post' })
watch([() => props.tasks, () => props.milestones, () => props.dependencies, () => props.readonly, unit], draw, { flush:'post' })
onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  cancelAnimationFrame(resizeFrame)
  chart?.destructor()
})

function editMilestone(item?: Milestone) {
  Object.assign(milestone, item || { id:'', title:'', date:'' })
  milestoneRevision.value = props.revision
  error.value = ''
  dialog.value = 'milestone'
}
function addLink() {
  predecessor.value = ''
  successor.value = ''
  error.value = ''
  dialog.value = 'dependency'
}
async function write(path: string, method: string, body?: unknown) {
  busy.value = true
  error.value = ''
  try {
    const revision = path.startsWith('/milestones/') ? milestoneRevision.value : undefined
    await api(props.base + path, { method, body, headers: projectRevisionHeader(revision) })
    dialog.value = undefined
    emit('changed')
  } catch (e) { error.value = errorKey(e) }
  finally { busy.value = false }
}
</script>

<template>
  <div class="gantt-view">
    <div class="gantt-controls flex shrink-0 flex-wrap items-center gap-2">
      <Select v-model="unit"><SelectTrigger :aria-label="$t('ui.timelineScale')" class="w-24 sm:w-32"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="day">{{ $t('ui.days') }}</SelectItem><SelectItem value="week">{{ $t('ui.weeks') }}</SelectItem><SelectItem value="month">{{ $t('ui.months') }}</SelectItem></SelectContent></Select>
      <template v-if="!readonly">
        <Button variant="outline" size="sm" @click="editMilestone()"><MilestoneIcon :size="15" aria-hidden="true" /> {{ $t('ui.milestone') }}</Button>
        <Button variant="outline" size="sm" :disabled="active.length < 2" @click="addLink"><Link2 :size="15" aria-hidden="true" /> {{ $t('ui.dependency') }}</Button>
      </template>
    </div>
    <FeedbackAlert v-if="error && !dialog">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <Alert v-if="conflicts.length" class="shrink-0 border-warning-border bg-warning-bg text-warning" role="status">
      <AlertTriangle aria-hidden="true" />
      <AlertTitle>{{ $t('ui.scheduleConflicts') }}</AlertTitle>
      <AlertDescription class="gantt-conflicts project-scroll text-warning" role="group" tabindex="0" :aria-label="$t('ui.scheduleConflicts')">
        <ul class="list-disc space-y-1 ps-5">
          <i18n-t scope="global" v-for="link in conflicts" :key="link.predecessor_id + link.successor_id" keypath="ui.scheduleConflict" tag="li">
            <template #successor><Button variant="link" type="button" class="h-auto min-w-0 justify-start whitespace-normal p-0 text-start text-warning underline" @click="emit('edit', link.successor_id)"><bdi>{{ byId.get(link.successor_id)?.title }}</bdi></Button></template>
            <template #predecessor><bdi>{{ byId.get(link.predecessor_id)?.title }}</bdi></template>
          </i18n-t>
        </ul>
      </AlertDescription>
    </Alert>
    <EmptyState v-if="!hasTimeline" class="gantt-empty" :title="$t('ui.setStartAndFinishDatesOnATaskToAddItToTheTimeline')" />
    <div v-show="hasTimeline" ref="timeline" dir="ltr" class="gantt-panel project-scroll" role="region" tabindex="0" :aria-label="$t('ui.projectTimeline')" @keydown="scrollTimeline" />
    <div class="gantt-details" :class="{ 'gantt-details--open': openDetails }">
      <Card as="section" class="gantt-detail-card gap-0 rounded-lg p-0 shadow-none" :class="{ 'gantt-detail-card--open': openDetails === 'dates' }" :aria-label="$t('ui.taskDates')">
        <h3 class="gantt-detail-title">
          <span>{{ $t('ui.taskDates') }}</span>
          <Button variant="ghost" type="button" class="gantt-detail-toggle h-auto min-h-11 w-full justify-between whitespace-normal px-3 text-start" :aria-expanded="openDetails === 'dates'" :aria-controls="taskDatesId" @click="toggleDetails('dates')">
            {{ $t('ui.taskDates') }} <ChevronDown class="gantt-disclosure-icon" :size="16" aria-hidden="true" />
          </Button>
        </h3>
        <div :id="taskDatesId" class="gantt-detail-body project-scroll" role="group" tabindex="0" :aria-label="$t('ui.taskDates')">
          <p v-if="!active.length" class="text-sm text-muted-foreground">{{ $t('ui.noTasksToSchedule') }}</p>
          <ul v-else class="divide-y">
            <li v-for="task in [...unscheduled, ...dated]" :key="task.id" class="flex min-w-0 flex-wrap items-baseline justify-between gap-x-3 gap-y-1 py-2 text-sm">
              <Button variant="link" type="button" class="h-auto min-w-0 max-w-full justify-start whitespace-normal p-0 text-start" @click="emit('edit', task.id)"><bdi class="min-w-0 [overflow-wrap:anywhere]">{{ task.title }}</bdi></Button>
              <span class="text-xs text-muted-foreground">{{ task.start_date && task.finish_date ? $t('ui.dateRange', { start: dateLabel(task.start_date), finish: dateLabel(task.finish_date) }) : task.finish_date ? $t('ui.due', { date: dateLabel(task.finish_date) }) : $t('ui.unscheduled') }}</span>
            </li>
          </ul>
        </div>
      </Card>
      <Card as="section" class="gantt-detail-card gap-0 rounded-lg p-0 shadow-none" :class="{ 'gantt-detail-card--open': openDetails === 'links' }" :aria-label="$t('ui.dependenciesAndMilestones')">
        <h3 class="gantt-detail-title">
          <span>{{ $t('ui.dependenciesAndMilestones') }}</span>
          <Button variant="ghost" type="button" class="gantt-detail-toggle h-auto min-h-11 w-full justify-between whitespace-normal px-3 text-start" :aria-expanded="openDetails === 'links'" :aria-controls="scheduleDetailsId" @click="toggleDetails('links')">
            {{ $t('ui.dependenciesAndMilestones') }} <ChevronDown class="gantt-disclosure-icon" :size="16" aria-hidden="true" />
          </Button>
        </h3>
        <div :id="scheduleDetailsId" class="gantt-detail-body project-scroll" role="group" tabindex="0" :aria-label="$t('ui.dependenciesAndMilestones')">
          <p v-if="!links.length && !milestones.length" class="text-sm text-muted-foreground">{{ $t('ui.noDependenciesOrMilestonesYet') }}</p>
          <ul class="divide-y">
            <li v-for="link in links" :key="link.predecessor_id + link.successor_id" class="flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 py-2 text-sm">
              <span class="flex min-w-0 flex-wrap items-center gap-1 [overflow-wrap:anywhere]"><bdi>{{ byId.get(link.predecessor_id)?.title }}</bdi><span aria-hidden="true" class="rtl:-scale-x-100">→</span><bdi>{{ byId.get(link.successor_id)?.title }}</bdi></span>
              <Button v-if="!readonly" variant="ghost" size="icon-sm" :aria-label="$t('ui.removeDependency', { name: isolate(byId.get(link.successor_id)?.title || '') })" @click="write('/dependencies/' + link.predecessor_id + '/' + link.successor_id, 'DELETE')"><X :size="14" aria-hidden="true" /></Button>
            </li>
            <li v-for="item in milestones" :key="item.id" class="flex min-w-0 flex-wrap items-baseline justify-between gap-x-3 gap-y-1 py-2 text-sm">
              <Button variant="link" v-if="!readonly" type="button" class="h-auto min-w-0 max-w-full justify-start whitespace-normal p-0 text-start underline [overflow-wrap:anywhere]" @click="editMilestone(item)"><bdi>{{ item.title }}</bdi></Button><span v-else><bdi>{{ item.title }}</bdi></span><span class="text-xs text-muted-foreground">{{ dateLabel(item.date) }}</span>
            </li>
          </ul>
        </div>
      </Card>
    </div>
    <Dialog :open="!!dialog" @update:open="value => { if (!value) dialog = undefined }"><DialogContent>
      <DialogHeader><DialogTitle>{{ dialog === 'dependency' ? $t('ui.addDependency') : milestone.id ? $t('ui.editMilestone') : $t('ui.newMilestone') }}</DialogTitle><DialogDescription>{{ dialog === 'dependency' ? $t('ui.chooseTheTaskThatNeedsToFinishFirst') : $t('ui.markAnImportantDateOnTheProjectTimeline') }}</DialogDescription></DialogHeader>
      <form v-if="dialog === 'dependency'" class="space-y-4" @submit.prevent="write('/dependencies', 'POST', { predecessor_id:predecessor, successor_id:successor })">
        <Field class="gap-2"><FieldLabel for="predecessor">{{ $t('ui.predecessor') }}</FieldLabel><Select v-model="predecessor"><SelectTrigger id="predecessor" class="w-full"><SelectValue :placeholder="$t('ui.chooseTheFirstTask')" /></SelectTrigger><SelectContent><SelectItem v-for="task in active" :key="task.id" :value="task.id"><bdi>{{ task.title }}</bdi></SelectItem></SelectContent></Select></Field>
        <Field class="gap-2"><FieldLabel for="successor">{{ $t('ui.successor') }}</FieldLabel><Select v-model="successor"><SelectTrigger id="successor" class="w-full"><SelectValue :placeholder="$t('ui.chooseTheDependentTask')" /></SelectTrigger><SelectContent><SelectItem v-for="task in active.filter(t => t.id !== predecessor)" :key="task.id" :value="task.id"><bdi>{{ task.title }}</bdi></SelectItem></SelectContent></Select></Field>
        <Button type="submit" :disabled="busy || !predecessor || !successor || predecessor === successor"><Plus :size="15" aria-hidden="true" /> {{ $t('ui.addDependency') }}</Button>
      </form>
      <form v-else class="space-y-4" @submit.prevent="write('/milestones' + (milestone.id ? '/' + milestone.id : ''), milestone.id ? 'PUT' : 'POST', {title:milestone.title,date:milestone.date})">
        <Field class="gap-2"><FieldLabel for="milestone-title">{{ $t('ui.title') }}</FieldLabel><Input dir="auto" id="milestone-title" v-model="milestone.title" required /></Field>
        <Field class="gap-2"><FieldLabel for="milestone-date">{{ $t('ui.date') }}</FieldLabel><CalendarDateInput id="milestone-date" v-model="milestone.date" required /></Field>
        <div class="flex flex-wrap gap-2"><Button type="submit" :disabled="busy">{{ $t('ui.saveMilestone') }}</Button><Button v-if="milestone.id" type="button" variant="outline" :disabled="busy" @click="write('/milestones/' + milestone.id, 'DELETE')">{{ $t('ui.remove') }}</Button></div>
      </form>
      <FeedbackAlert v-if="error">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    </DialogContent></Dialog>
  </div>
</template>

<style scoped>
.gantt-controls { padding-block: .25rem; }
.gantt-detail-title { min-width: 0; overflow-wrap: anywhere; }
.gantt-disclosure-icon { transition: transform var(--motion-disclosure, 150ms) var(--motion-ease-out, ease-out); }

@container project (width < 48rem) {
  .gantt-detail-card--open .gantt-detail-body {
    animation: gantt-disclose 160ms var(--motion-ease-out, ease-out);
  }
}

@keyframes gantt-disclose {
  from { opacity: 0; }
  to { opacity: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .gantt-disclosure-icon { transition: none; }
  .gantt-detail-card--open .gantt-detail-body { animation-duration: 80ms; }
}
</style>
