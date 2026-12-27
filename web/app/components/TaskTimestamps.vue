<script setup lang="ts">
import type { Task } from '~/lib/types'

defineProps<{
  task: Pick<Task, 'status' | 'created_at' | 'completed_at'>
  details?: boolean
}>()
const { taskTimestampLabel } = usePlaneeFormats()
</script>

<template>
  <dl data-slot="task-timestamps" class="flex flex-wrap gap-x-4 gap-y-2 text-xs text-muted-foreground">
    <div class="min-w-0">
      <dt class="font-medium">{{ $t('taskTimestamps.created') }}</dt>
      <dd class="mt-0.5 break-words">
        <time v-if="task.created_at" :datetime="task.created_at" class="tabular-nums"><bdi>{{ taskTimestampLabel(task.created_at) }}</bdi></time>
        <span v-else>{{ $t('taskTimestamps.unavailable') }}</span>
      </dd>
    </div>
    <div v-if="details || task.status === 'done'" class="min-w-0">
      <dt class="font-medium">{{ $t('taskTimestamps.done') }}</dt>
      <dd class="mt-0.5 break-words">
        <time v-if="task.completed_at" :datetime="task.completed_at" class="tabular-nums"><bdi>{{ taskTimestampLabel(task.completed_at) }}</bdi></time>
        <span v-else>{{ $t(task.status === 'done' ? 'taskTimestamps.unavailable' : 'taskTimestamps.notDone') }}</span>
      </dd>
    </div>
  </dl>
</template>
