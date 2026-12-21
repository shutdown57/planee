<script setup lang="ts">
import { Card } from '~/components/ui/card'
import { CheckSquare } from 'lucide-vue-next'
import { projectPath, stages, todayCalendarDate, type Task } from '~/lib/types'
const { dateLabel } = usePlaneeFormats()
const { t } = useI18n()
const today = todayCalendarDate()
const tasks = ref<Task[]>([])
const error = ref('')
const loading = ref(true)
const groups = computed(() => [
  { title: t('ui.overdue'), tasks: tasks.value.filter(t => t.finish_date && t.finish_date < today && t.status !== 'done') },
  { title: t('ui.upcoming'), tasks: tasks.value.filter(t => t.finish_date && t.finish_date >= today && t.status !== 'done') },
  { title: t('ui.undated'), tasks: tasks.value.filter(t => !t.finish_date && t.status !== 'done') },
  { title: t('ui.done'), tasks: tasks.value.filter(t => t.status === 'done') },
])
onMounted(async () => {
  try { tasks.value = await api<Task[]>('/my-tasks') }
  catch (e) { error.value = errorKey(e) }
  finally { loading.value = false }
})
</script>

<template>
  <div class="page-content">
    <div class="page-heading"><div><h1 class="page-title min-w-0 break-words">{{ $t('ui.myTasks') }}</h1><p class="page-subtitle">{{ $t('ui.workAssignedToYouAcrossYourProjects') }}</p></div><ContextHelp topic="find-work" section="my-tasks" /></div>
    <p v-if="loading" role="status" class="loading-panel">{{ $t('ui.loadingYourTasks') }}</p>
    <FeedbackAlert v-else-if="error">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <EmptyState v-else-if="!tasks.length" :title="$t('ui.noAssignedTasks')" :description="$t('ui.tasksAssignedToYouWillAppearHere')"><template #icon><CheckSquare /></template></EmptyState>
    <div v-else class="space-y-6">
      <section v-for="group in groups.filter(item => item.tasks.length)" :key="group.title">
        <h2 class="mb-2 text-sm font-semibold">{{ group.title }}</h2>
        <Card as="ul" class="divide-y block gap-0 py-0 shadow-none">
          <li v-for="task in group.tasks" :key="task.id">
            <NuxtLink :to="projectPath(task.workspace_id!, task.project_id) + '?task=' + task.id" class="flex items-center gap-3 px-4 py-3 hover:bg-muted/55">
              <span :class="'status-dot ' + stages.find(stage => stage.id === task.status)?.color" aria-hidden="true" />
              <div class="min-w-0 flex-1"><span class="block truncate text-sm font-medium"><bdi>{{ task.title }}</bdi></span><span class="text-xs text-muted-foreground">{{ task.project_name }}</span></div>
              <span v-if="task.finish_date" class="text-xs text-muted-foreground">{{ dateLabel(task.finish_date) }}</span>
            </NuxtLink>
          </li>
        </Card>
      </section>
    </div>
  </div>
</template>
