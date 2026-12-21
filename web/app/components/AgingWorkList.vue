<script setup lang="ts">
import { RefreshCw } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Card } from '~/components/ui/card'
import type { AgingWork, Person } from '~/lib/types'

const props = defineProps<{ base: string; people: Person[]; revision: number }>()
const emit = defineEmits<{ open: [id: string] }>()
const { t, n } = useI18n()
const data = ref<AgingWork>()
const busy = ref(false)
const failure = ref('')
const refresh = ref(0)
const names = computed(() => new Map(props.people.map(person => [person.id, person.name])))

watch([() => props.base, () => props.revision, refresh], async ([path], previous, onCleanup) => {
  const request = new AbortController()
  onCleanup(() => request.abort())
  if (previous[0] !== path) data.value = undefined
  busy.value = true
  failure.value = ''
  try {
    const result = await api<AgingWork>(path + '/aging-work', { signal: request.signal })
    if (!request.signal.aborted) data.value = result
  } catch (error) {
    if (!request.signal.aborted) {
      data.value = undefined
      failure.value = errorKey(error)
    }
  } finally {
    if (!request.signal.aborted) busy.value = false
  }
}, { immediate: true })

function ageLabel(startedAt: string | null, asOf: string) {
  if (startedAt === null) return t('ui.ageUnknown')
  const minutes = Math.max(0, Math.floor((Date.parse(asOf) - Date.parse(startedAt)) / 60_000))
  if (minutes === 0) return t('ui.ageJustStarted')
  if (minutes < 60) return t('ui.ageMinutes', { count: n(minutes, 'count') }, minutes)
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return t('ui.ageHours', { count: n(hours, 'count') }, hours)
  const days = Math.floor(hours / 24)
  return t('ui.ageDays', { count: n(days, 'count') }, days)
}
</script>

<template>
  <section :aria-label="$t('ui.agingWork')">
    <div class="mb-3 flex justify-end">
      <Button type="button" variant="outline" size="sm" :disabled="busy" @click="refresh++">
        <RefreshCw :size="15" aria-hidden="true" />
        {{ $t(failure ? 'ui.retry' : 'ui.refresh') }}
      </Button>
    </div>
    <FeedbackAlert v-if="failure" class="mb-3">{{ $t(failure, $t('errors.generic')) }}</FeedbackAlert>
    <p v-if="busy && !data" class="loading-panel" role="status">{{ $t('ui.loadingAgingWork') }}</p>
    <template v-if="data">
      <EmptyState v-if="!data.tasks.length && !failure" :title="$t('ui.noAgingWork')" />
      <Card v-else-if="data.tasks.length" as="ul" class="block divide-y gap-0 py-0 shadow-none">
        <li v-for="task in data.tasks" :key="task.id" class="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3">
          <Button variant="link" type="button" class="h-auto min-w-0 flex-1 justify-start whitespace-normal px-0 text-start text-card-foreground" @click="emit('open', task.id)">
            <bdi class="min-w-0 [overflow-wrap:anywhere]">{{ task.title }}</bdi>
          </Button>
          <span class="text-sm">{{ $t('status.' + task.status) }}</span>
          <bdi class="text-sm text-muted-foreground">{{ names.get(task.assignee_id ?? '') ?? $t('ui.unassigned') }}</bdi>
          <span class="text-sm tabular-nums" :class="{ 'text-muted-foreground': !task.started_at }">{{ ageLabel(task.started_at, data.as_of) }}</span>
        </li>
      </Card>
    </template>
  </section>
</template>
