<script setup lang="ts">
import { ArrowRight, ListTodo } from '@lucide/vue'
import { Badge } from '~/components/ui/badge'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
import { Item } from '~/components/ui/item'
import { Skeleton } from '~/components/ui/skeleton'
import { compareStrings } from '~/lib/taskSort'
import { projectPath, todayCalendarDate, type AssignedTask } from '~/lib/types'

const props = defineProps<{ workspaceId: string; userId: string }>()
const { dateLabel } = usePlaneeFormats()
const titleId = useId()
const attempt = ref(0)
const items = shallowRef<AssignedTask[]>([])
const loading = ref(true)
const error = ref('')
const today = ref(todayCalendarDate())

const preview = computed(() => items.value
  .filter(task => !task.archived && task.status !== 'done')
  .sort((a, b) => {
    if (a.finish_date && b.finish_date) return compareStrings(a.finish_date, b.finish_date)
    return Number(Boolean(b.finish_date)) - Number(Boolean(a.finish_date))
  })
  .slice(0, 5))

function refresh() {
  today.value = todayCalendarDate()
  attempt.value++
}

watch([() => props.workspaceId, () => props.userId, attempt], async ([workspaceId], _, onCleanup) => {
  const request = new AbortController()
  onCleanup(() => request.abort())
  items.value = []
  loading.value = true
  error.value = ''
  try {
    const result = await api<AssignedTask[]>(`/workspaces/${workspaceId}/my-tasks`, { signal: request.signal })
    if (!request.signal.aborted) items.value = result
  } catch (cause) {
    if (!request.signal.aborted) error.value = errorKey(cause)
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}, { immediate: true, flush: 'sync' })
</script>

<template>
  <Card as="section" :aria-labelledby="titleId" class="dashboard-panel">
    <CardHeader class="dashboard-panel-heading">
      <div class="min-w-0">
        <h2 :id="titleId" class="panel-title">{{ $t('ui.myTasks') }}</h2>
        <p class="panel-description">{{ $t('ui.openAssignments') }}</p>
      </div>
      <Button as-child variant="outline" size="sm" class="min-h-11">
        <NuxtLink :to="`/w/${workspaceId}/my-tasks`">{{ $t('ui.openMyTasks') }} <ArrowRight aria-hidden="true" class="rtl:rotate-180" /></NuxtLink>
      </Button>
    </CardHeader>
    <CardContent class="min-w-0 px-0">
      <div v-if="loading" class="space-y-3 px-4 pb-4" role="status">
        <span class="sr-only">{{ $t('ui.loadingYourTasks') }}</span>
        <Skeleton v-for="row in 3" :key="row" class="h-11 w-full animate-none" aria-hidden="true" />
      </div>
      <div v-else-if="error" class="px-4 pb-4">
        <LoadFailure :error="error" @retry="refresh" />
      </div>
      <EmptyState v-else-if="!preview.length" :title="$t('ui.noOpenAssignments')" :description="$t('ui.tasksAssignedToYouWillAppearHere')" class="mx-4 mb-4">
        <template #icon><ListTodo aria-hidden="true" /></template>
      </EmptyState>
      <ul v-else class="divide-y border-t">
        <li v-for="task in preview" :key="task.id">
          <Item as-child class="dashboard-row grid grid-cols-[minmax(0,1fr)_auto]">
            <NuxtLink :to="`${projectPath(task.workspace_id, task.project_id)}?task=${encodeURIComponent(task.id)}`">
              <div class="min-w-0">
                <span class="block font-medium [overflow-wrap:anywhere]"><bdi>{{ task.title }}</bdi></span>
                <span class="block text-xs text-muted-foreground [overflow-wrap:anywhere]"><bdi>{{ task.project_name }}</bdi></span>
              </div>
              <div class="flex max-w-32 flex-wrap items-center justify-end gap-x-2 gap-y-1 text-end sm:max-w-none">
                <Badge variant="secondary" class="whitespace-normal">{{ $t('status.' + task.status) }}</Badge>
                <time v-if="task.finish_date" :datetime="task.finish_date" class="text-xs tabular-nums" :class="task.finish_date < today ? 'font-medium text-destructive' : 'text-muted-foreground'">
                  <span v-if="task.finish_date < today" class="sr-only">{{ $t('ui.overdue') }} </span>{{ dateLabel(task.finish_date) }}
                </time>
              </div>
            </NuxtLink>
          </Item>
        </li>
      </ul>
    </CardContent>
  </Card>
</template>
