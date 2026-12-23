<script setup lang="ts">
import { today } from '@internationalized/date'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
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
const refresh = ref(0)
const counts = shallowRef<Map<string, number>>()
const error = ref('')
const selected = ref(localToday.value)
const hovered = ref('')
let midnightTimer: ReturnType<typeof setTimeout>

function refreshActivity() {
  timeZone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  const date = today(timeZone.value)
  localToday.value = date.toString()
  refresh.value++
  clearTimeout(midnightTimer)
  const midnight = date.add({ days: 1 }).toDate(timeZone.value).getTime()
  midnightTimer = setTimeout(refreshActivity, Math.max(1000, midnight - Date.now() + 100))
}
onMounted(() => {
  refreshActivity()
  window.addEventListener('focus', refreshActivity)
})
onUnmounted(() => {
  window.removeEventListener('focus', refreshActivity)
  clearTimeout(midnightTimer)
})

const request = computed(() => {
  const { from, to } = range.value
  return `/workspaces/${props.workspaceId}/my-activity?${new URLSearchParams({ from, to, tz: timeZone.value })}`
})
watch([request, () => props.userId, refresh], async ([path, userId], previous, onCleanup) => {
  if (!previous || path !== previous[0] || userId !== previous[1]) counts.value = undefined
  error.value = ''
  if (!refresh.value) return
  const abort = new AbortController()
  onCleanup(() => abort.abort())
  try {
    const days = await api<{ date: string; count: number }[]>(path, { signal: abort.signal })
    if (!abort.signal.aborted) counts.value = new Map(days.map(day => [day.date, day.count]))
  } catch (e) {
    if (!abort.signal.aborted) error.value = errorKey(e)
  }
})

watch([() => props.workspaceId, () => props.userId, calendar, localToday], () => {
  selected.value = localToday.value
  hovered.value = ''
})
watch([scroller, () => localeProperties.value.dir], ([element, dir]) => {
  if (element) element.scrollLeft = (dir === 'rtl' ? -1 : 1) * element.scrollWidth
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
const rangeLabel = computed(() => dateFormat.value.formatRange(
  new Date(range.value.from), new Date(localToday.value),
))

function count(date: string) {
  return counts.value?.get(date) ?? 0
}

const total = computed(() => Array.from(counts.value?.values() ?? []).reduce((sum, value) => sum + value, 0))

function actionCount(value: number) {
  return t('workspaceActivity.actions', { count: n(value, 'count') }, value)
}

const dayLabels = computed(() => new Map(range.value.dates.map(date => [
  date, t('workspaceActivity.day', { date: dayFormat.value.format(new Date(date)), count: actionCount(count(date)) }),
])))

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
  <Card class="activity-card mb-4 min-w-0 gap-4 sm:mb-5" role="region" :aria-labelledby="titleId">
    <CardHeader class="gap-1">
      <h2 :id="titleId" class="font-semibold">{{ $t('workspaceActivity.title') }}</h2>
      <p :id="descriptionId" class="text-sm text-muted-foreground">{{ $t('workspaceActivity.description') }}</p>
    </CardHeader>
    <CardContent class="min-w-0">
      <div v-if="error" class="mb-3 flex flex-wrap items-center gap-2">
        <FeedbackAlert class="w-auto">{{ $t(error, $t('workspaceActivity.loadFailed')) }}</FeedbackAlert>
        <Button size="sm" variant="outline" @click="refreshActivity">{{ $t('workspaceActivity.retry') }}</Button>
      </div>
      <p v-else-if="!counts" class="text-sm text-muted-foreground" role="status">{{ $t('workspaceActivity.loading') }}</p>
      <template v-if="counts">
        <div class="mb-3 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <p class="text-sm font-medium">{{ actionCount(total) }}</p>
          <p class="text-xs text-muted-foreground">{{ rangeLabel }}</p>
        </div>
        <div ref="scroller" class="activity-scroll" :style="{ '--weeks': range.weeks }">
          <div class="activity-row activity-months" aria-hidden="true">
            <span
              v-for="{ week, date } in range.months" :key="date"
              :style="{ gridColumn: week + 2 }" :class="{ 'activity-month-end': range.weeks - week < 3 }"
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
.activity-card {
  --heat-0: #dce5eb;
  --heat-1: #a4d5ca;
  --heat-2: #67b4a1;
  --heat-3: #258875;
  --heat-4: #115c51;
}

:global(.dark) .activity-card {
  --heat-0: #2a394b;
  --heat-1: #23594f;
  --heat-2: #287c69;
  --heat-3: #41ae90;
  --heat-4: #79dfbb;
}

.activity-scroll {
  --week: clamp(15px, 1.25vw, 18px);
  overflow-x: auto;
  padding-block: 4px 8px;
  padding-inline: 3px;
  overscroll-behavior-inline: contain;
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

.activity-month-end { justify-self: end; }

.activity-weekday {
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
