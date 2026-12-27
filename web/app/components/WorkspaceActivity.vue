<script setup lang="ts">
import { today } from '@internationalized/date'
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
import { Skeleton } from '~/components/ui/skeleton'
import { activityCalendar, activityLevel } from '~/lib/activityCalendar'

const props = defineProps<{ workspaceId: string; userId: string }>()
const { t, n, localeProperties } = useI18n()
const { calendar, dateLocale, numberingSystem } = useCalendarPreference()
const titleId = useId()
const descriptionId = useId()
const scroller = useTemplateRef('scroller')
const timeZone = ref(Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC')
const localToday = ref(today(timeZone.value).toString())
const range = computed(() => activityCalendar(localToday.value, calendar.value))
interface ActivityDay { date: string; human_count: number; agent_count: number }
const emptyDay = { human_count: 0, agent_count: 0 }
const refresh = ref(0)
const counts = shallowRef<Map<string, ActivityDay>>()
const error = ref('')
const selected = ref(localToday.value)
const hovered = ref('')
const browse = shallowRef({ earlier: false, later: false })
const clippedMonths = shallowRef(new Set<string>())
let activeRequest: AbortController | undefined
let refreshTimer: ReturnType<typeof setInterval>
let midnightTimer: ReturnType<typeof setTimeout>
let followLatest = true

function refreshActivity() {
  if (document.visibilityState !== 'visible') return
  timeZone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  const date = today(timeZone.value)
  localToday.value = date.toString()
  if (!activeRequest) refresh.value++
  clearTimeout(midnightTimer)
  const midnight = date.add({ days: 1 }).toDate(timeZone.value).getTime()
  midnightTimer = setTimeout(refreshActivity, Math.max(1000, midnight - Date.now() + 100))
}
onMounted(() => {
  refreshActivity()
  refreshTimer = setInterval(refreshActivity, 60_000)
  window.addEventListener('focus', refreshActivity)
  document.addEventListener('visibilitychange', refreshActivity)
})
onUnmounted(() => {
  window.removeEventListener('focus', refreshActivity)
  document.removeEventListener('visibilitychange', refreshActivity)
  clearInterval(refreshTimer)
  clearTimeout(midnightTimer)
})

const request = computed(() => {
  const { from, to } = range.value
  return `/workspaces/${props.workspaceId}/activity?${new URLSearchParams({ from, to, tz: timeZone.value })}`
})
watch([request, () => props.userId, refresh], async ([path, userId], previous, onCleanup) => {
  if (!previous || path !== previous[0] || userId !== previous[1]) counts.value = undefined
  error.value = ''
  if (!refresh.value || document.visibilityState !== 'visible') return
  const abort = new AbortController()
  activeRequest = abort
  let timedOut = false
  const timeout = setTimeout(() => {
    timedOut = true
    abort.abort()
  }, 15_000)
  onCleanup(() => {
    clearTimeout(timeout)
    abort.abort()
    if (activeRequest === abort) activeRequest = undefined
  })
  const isCurrent = () => activeRequest === abort && request.value === path && props.userId === userId
  try {
    const days = await api<ActivityDay[]>(path, { signal: abort.signal })
    if (isCurrent() && !abort.signal.aborted) {
      counts.value = new Map(days.map(day => [day.date, day]))
    }
  } catch (e) {
    if (isCurrent() && (timedOut || !abort.signal.aborted)) {
      if (e instanceof RequestError && [401, 403, 404].includes(e.status)) counts.value = undefined
      error.value = timedOut ? 'workspaceActivity.timeout' : errorKey(e)
    }
  } finally {
    clearTimeout(timeout)
    if (activeRequest === abort) activeRequest = undefined
  }
})

watch([() => props.workspaceId, () => props.userId, calendar, localToday], () => {
  selected.value = localToday.value
  hovered.value = ''
})

function scrollToLatest() {
  const element = scroller.value
  if (!element) return
  const direction = localeProperties.value.dir === 'rtl' ? -1 : 1
  element.scrollLeft = direction * element.scrollWidth
  rememberScrollPosition()
}

function rememberScrollPosition() {
  const element = scroller.value
  if (!element) return
  const position = Math.abs(element.scrollLeft)
  followLatest = element.scrollWidth - element.clientWidth - position <= 2
  browse.value = { earlier: position > 2, later: !followLatest }

  const bounds = element.getBoundingClientRect()
  const weekdays = element.querySelector('.activity-weekday')?.getBoundingClientRect()
  const rtl = localeProperties.value.dir === 'rtl'
  const start = rtl ? bounds.left : weekdays?.right ?? bounds.left
  const end = rtl ? weekdays?.left ?? bounds.right : bounds.right
  const cropped = new Set<string>()
  for (const label of element.querySelectorAll<HTMLElement>('[data-activity-month]')) {
    const { left, right } = label.getBoundingClientRect()
    if (left < start - 1 || right > end + 1) cropped.add(label.dataset.activityMonth!)
  }
  clippedMonths.value = cropped
}

function browseActivity(direction: -1 | 1) {
  const element = scroller.value
  if (!element) return
  const inlineDirection = localeProperties.value.dir === 'rtl' ? -1 : 1
  element.scrollBy({ left: direction * inlineDirection * element.clientWidth * .75 })
  rememberScrollPosition()
}

watch([scroller, () => localeProperties.value.dir, calendar], ([element], _, onCleanup) => {
  if (!element) return
  followLatest = true
  scrollToLatest()
  const observer = new ResizeObserver(() => {
    if (followLatest) scrollToLatest()
    else rememberScrollPosition()
    if (element.contains(document.activeElement)) {
      element.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    }
  })
  observer.observe(element)
  onCleanup(() => observer.disconnect())
}, { flush: 'post' })
watch(localToday, () => {
  if (followLatest) scrollToLatest()
}, { flush: 'post' })

function format(options: Intl.DateTimeFormatOptions) {
  return new Intl.DateTimeFormat(dateLocale.value, {
    calendar: calendar.value, numberingSystem: numberingSystem.value, timeZone: 'UTC', ...options,
  })
}
const dateFormat = computed(() => format({ dateStyle: 'medium' }))
const dayFormat = computed(() => format({ dateStyle: 'full' }))
const monthFormat = computed(() => format({ month: 'short' }))
const monthName = computed(() => format({ month: 'long', year: 'numeric' }))
const weekdayFormat = computed(() => format({ weekday: 'short' }))
const weekdays = computed(() => {
  // 2025-01-04 was Saturday. Use seven consecutive UTC dates for the headers.
  const first = calendar.value === 'persian' ? 4 : 5
  return Array.from({ length: 7 }, (_, row) => weekdayFormat.value.format(new Date(Date.UTC(2025, 0, first + row))))
})
const rangeLabel = computed(() => {
  const formatter = dateFormat.value
  const from = new Date(range.value.from)
  const to = new Date(localToday.value)
  return typeof formatter.formatRange === 'function'
    ? formatter.formatRange(from, to)
    : t('workspaceActivity.range', { from: formatter.format(from), to: formatter.format(to) })
})

function dayCounts(date: string) {
  return counts.value?.get(date) ?? emptyDay
}

function count(date: string) {
  const day = dayCounts(date)
  return day.human_count + day.agent_count
}

const total = computed(() => range.value.dates.reduce((sum, date) => sum + count(date), 0))

function actionCount(value: number) {
  return t('workspaceActivity.actions', { count: n(value, 'count') }, value)
}

const dayLabels = computed(() => new Map(range.value.dates.map(date => {
  const day = dayCounts(date)
  return [date, t('workspaceActivity.day', {
    date: dayFormat.value.format(new Date(date)),
    count: actionCount(day.human_count + day.agent_count),
    human: n(day.human_count, 'count'),
    agent: n(day.agent_count, 'count'),
  })]
})))

function navigateGrid(event: KeyboardEvent, date: string) {
  if (event.altKey || event.shiftKey || event.metaKey || (event.ctrlKey && !['Home', 'End'].includes(event.key))) return
  const { dates, firstRow } = range.value
  const index = dates.indexOf(date)
  const position = index + firstRow
  const row = position % 7
  const rtl = localeProperties.value.dir === 'rtl'
  let target: number
  switch (event.key) {
    case 'ArrowUp': target = row > 0 ? index - 1 : index; break
    case 'ArrowDown': target = row < 6 ? index + 1 : index; break
    case 'ArrowLeft': target = index + (rtl ? 7 : -7); break
    case 'ArrowRight': target = index + (rtl ? -7 : 7); break
    case 'Home': target = event.ctrlKey ? 0 : (row - firstRow + 7) % 7; break
    case 'End': target = event.ctrlKey ? dates.length - 1 : index + 7 * Math.floor((dates.length - 1 - index) / 7); break
    default: return
  }
  event.preventDefault()
  const next = dates[target]
  if (!next) return
  scroller.value?.querySelector<HTMLElement>(`[data-date="${next}"]`)?.focus()
}

function selectDate(event: MouseEvent, date: string) {
  selected.value = date
  if (event.currentTarget instanceof HTMLElement) event.currentTarget.focus({ preventScroll: true })
}
</script>

<template>
  <Card class="dashboard-panel activity-card" role="region" :aria-labelledby="titleId">
    <CardHeader class="dashboard-panel-heading">
      <div class="min-w-0">
        <h2 :id="titleId" class="panel-title">{{ $t('workspaceActivity.title') }}</h2>
        <p :id="descriptionId" class="panel-description">{{ $t('workspaceActivity.description') }}</p>
      </div>
      <Button v-if="!error" size="sm" variant="outline" class="min-h-11" @click="refreshActivity">{{ $t('ui.refresh') }}</Button>
    </CardHeader>
    <CardContent class="min-w-0 px-4 pb-4 sm:px-5">
      <div v-if="error" class="mb-3 flex flex-wrap items-center gap-2">
        <FeedbackAlert class="w-auto">{{ $t(error, $t('workspaceActivity.loadFailed')) }}</FeedbackAlert>
        <Button size="sm" variant="outline" @click="refreshActivity">{{ $t('workspaceActivity.retry') }}</Button>
      </div>
      <div v-else-if="!counts" role="status">
        <span class="sr-only">{{ $t('workspaceActivity.loading') }}</span>
        <Skeleton class="h-36 w-full animate-none" aria-hidden="true" />
      </div>
      <template v-if="counts">
        <div class="mb-3 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <p class="text-sm font-medium">{{ actionCount(total) }}</p>
          <p class="text-xs text-muted-foreground">{{ rangeLabel }}</p>
        </div>
        <div :id="titleId + '-calendar'" ref="scroller" class="activity-scroll" :style="{ '--weeks': range.weeks }" @scroll.passive="rememberScrollPosition">
          <div class="activity-row activity-months" aria-hidden="true">
            <span
              v-for="{ week, date } in range.months" :key="date"
              :data-activity-month="date"
              :style="{ gridColumn: week + 2 }"
              :class="{ 'activity-month-end': range.weeks - week < 3, invisible: clippedMonths.has(date) }"
              :title="monthName.format(new Date(date))"
            >{{ monthFormat.format(new Date(date)) }}</span>
          </div>
          <div
            role="grid" :aria-labelledby="titleId" :aria-describedby="descriptionId"
            :aria-rowcount="7" :aria-colcount="range.weeks + 1"
          >
            <div v-for="(row, index) in range.rows" :key="index" class="activity-row" role="row">
              <span class="activity-weekday" role="rowheader">{{ weekdays[index] }}</span>
              <div
                v-for="{ week, date } in row" :key="date" role="gridcell" class="activity-day"
                :style="{ gridColumn: week + 2 }"
                :data-date="date" :data-level="activityLevel(count(date))"
                :aria-colindex="week + 2" :aria-label="dayLabels.get(date)"
                :aria-current="date === localToday ? 'date' : undefined"
                :tabindex="date === selected ? 0 : -1"
                @focus="selected = date; hovered = ''"
                @pointerenter="hovered = date"
                @pointerleave="hovered = ''"
                @click="selectDate($event, date)"
                @keydown="navigateGrid($event, date)"
              />
            </div>
          </div>
        </div>
        <div v-if="browse.earlier || browse.later" class="mt-1 flex flex-wrap justify-between gap-x-2">
          <Button variant="ghost" size="sm" class="min-h-11 px-1.5" :aria-controls="titleId + '-calendar'" :disabled="!browse.earlier" @click="browseActivity(-1)">
            <ChevronLeft aria-hidden="true" class="rtl:rotate-180" />{{ $t('workspaceActivity.earlier') }}
          </Button>
          <Button variant="ghost" size="sm" class="min-h-11 px-1.5" :aria-controls="titleId + '-calendar'" :disabled="!browse.later" @click="browseActivity(1)">
            {{ $t('workspaceActivity.later') }}<ChevronRight aria-hidden="true" class="rtl:rotate-180" />
          </Button>
        </div>
        <div class="mt-3 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 text-xs text-muted-foreground">
          <p>{{ dayLabels.get(hovered || selected) }}</p>
          <div class="flex flex-wrap items-center gap-2" role="group" :aria-label="$t('workspaceActivity.legend')">
            <span v-for="(label, level) in ['zero', 'one', 'few', 'several', 'many']" :key="label" class="flex items-center gap-1">
              <span class="activity-swatch" :data-level="level" aria-hidden="true" />
              {{ $t(`workspaceActivity.${label}`) }}
            </span>
          </div>
        </div>
      </template>
    </CardContent>
  </Card>
</template>

<style scoped>
.activity-scroll {
  --week: clamp(15px, 1.25vw, 18px);
  overflow-x: auto;
  padding-block: 4px 8px;
  overscroll-behavior-inline: contain;
  scroll-padding-inline-start: 2.85rem;
}

.activity-row {
  display: grid;
  min-width: calc(2.85rem + var(--weeks) * var(--week));
  grid-template-columns: 2.85rem repeat(var(--weeks), minmax(var(--week), 1fr));
  align-items: center;
}

.activity-months {
  min-height: 1.3rem;
  color: var(--muted-foreground);
  font-size: .6875rem;
}

.activity-months span {
  white-space: nowrap;
  width: max-content;
}

.activity-months::before {
  content: '';
  position: sticky;
  inset-inline-start: 0;
  z-index: 1;
  grid-column: 1;
  block-size: 100%;
  background: var(--card);
}

.activity-month-end { justify-self: end; }

.activity-weekday {
  position: sticky;
  inset-inline-start: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  block-size: 100%;
  background: var(--card);
  color: var(--muted-foreground);
  font-size: .6875rem;
  line-height: 1;
}

.activity-day {
  position: relative;
  aspect-ratio: 1;
  cursor: pointer;
  border-radius: 3px;
}

.activity-day::before {
  content: '';
  position: absolute;
  inset: 1.5px;
  border-radius: inherit;
  background: var(--intensity, var(--heat-0));
}

.activity-day:hover,
.activity-day:focus-visible {
  outline: 2px solid var(--ring);
  outline-offset: -1px;
  z-index: 1;
}

.activity-swatch {
  width: .65rem;
  height: .65rem;
  border-radius: 2px;
  background: var(--intensity, var(--heat-0));
}

[data-level="1"] { --intensity: var(--heat-1); }
[data-level="2"] { --intensity: var(--heat-2); }
[data-level="3"] { --intensity: var(--heat-3); }
[data-level="4"] { --intensity: var(--heat-4); }

@media (pointer: coarse) {
  .activity-scroll { --week: 24px; }
  .activity-day::before { inset: 2px; }
}

@media (forced-colors: active) {
  .activity-day::before, .activity-swatch { border: 1px solid CanvasText; }
  .activity-day[data-level]:not([data-level="0"])::before { background: Highlight; forced-color-adjust: none; }
}
</style>
