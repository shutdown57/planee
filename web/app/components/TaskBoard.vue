<script setup lang="ts">
import { CalendarDays, MoreHorizontal, Plus } from '@lucide/vue'
import { Card } from '~/components/ui/card'
import { Button } from '~/components/ui/button'
import { Badge } from '~/components/ui/badge'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { stages, type Person, type Task } from '~/lib/types'
const { dateLabel } = usePlaneeFormats()
const props = defineProps<{ tasks: Task[]; people: Person[]; readonly?: boolean }>()
const emit = defineEmits<{
  create:[status: Task['status']]
  edit:[id: string]
  move:[task: Task, status: Task['status'], before?: string]
}>()
const dragged = ref<Task>()
const dragTarget = ref('')
const names = computed(() => new Map(props.people.map(person => [person.id, person.name])))
const columns = computed(() => {
  const groups: Record<Task['status'], Task[]> = { todo: [], progress: [], blocked: [], done: [] }
  for (const task of props.tasks) groups[task.status].push(task)
  for (const items of Object.values(groups)) items.sort((a, b) => a.rank - b.rank || a.id.localeCompare(b.id))
  return groups
})

function dragStart(event: DragEvent, task: Task) {
  if (props.readonly) return
  dragged.value = task
  event.dataTransfer?.setData('text/plain', task.id)
}

function drop(status: Task['status'], before?: string) {
  const task = dragged.value
  if (task && task.id !== before && !props.readonly) emit('move', task, status, before)
  dragEnd()
}

function dragEnd() { dragged.value = undefined; dragTarget.value = '' }
function shift(task: Task, direction: -1 | 1) {
  const items = columns.value[task.status]
  const index = items.findIndex(item => item.id === task.id)
  emit('move', task, task.status, items[index + (direction < 0 ? -1 : 2)]?.id)
}
</script>

<template>
  <section class="board-grid project-scroll" tabindex="0" :aria-label="$t('ui.kanbanBoard')">
    <section v-for="stage in stages" :key="stage.id" class="board-column" :class="{ 'drop-highlight': dragTarget === stage.id }" :aria-label="$t('status.' + stage.id)" @dragover.prevent="dragTarget = stage.id" @drop.prevent="drop(stage.id)">
      <header class="column-header"><h2 :class="stage.color">{{ $t('status.' + stage.id) }}</h2><span class="column-count">{{ $n(columns[stage.id].length, 'count') }}</span><Button v-if="!readonly" size="icon-sm" variant="ghost" :aria-label="$t('ui.addTaskTo', { status: $t('status.' + stage.id) })" @click="emit('create', stage.id)"><Plus :size="16" aria-hidden="true" /></Button></header>
      <div class="board-cards project-scroll" role="group" tabindex="0" :aria-label="$t('status.' + stage.id)">
        <Card v-for="task in columns[stage.id]" :key="task.id" class="task-card block gap-0 p-3 text-card-foreground shadow-none" :class="{ 'drop-highlight': dragTarget === task.id }" :draggable="!readonly" @dragstart="dragStart($event, task)" @dragend="dragEnd" @dragover.stop.prevent="dragTarget = task.id" @drop.stop.prevent="drop(stage.id, task.id)">
          <div class="flex items-start gap-1">
            <Button variant="link" type="button" class="h-auto min-w-0 justify-start whitespace-normal p-0 text-start flex-1 break-words font-semibold leading-snug text-card-foreground" @click="emit('edit', task.id)"><bdi class="task-title min-w-0">{{ task.title }}</bdi></Button>
            <DropdownMenu v-if="!readonly">
              <DropdownMenuTrigger as-child><Button variant="ghost" size="icon-sm" class="-me-1 -mt-1" :aria-label="$t('ui.moveTask', { name: isolate(task.title) })"><MoreHorizontal :size="16" aria-hidden="true" /></Button></DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>{{ $t('ui.moveTo') }}</DropdownMenuLabel>
                <DropdownMenuItem v-for="option in stages.filter(item => item.id !== stage.id)" :key="option.id" @select="emit('move', task, option.id)">{{ $t('status.' + option.id) }}</DropdownMenuItem>
                <DropdownMenuItem :disabled="columns[stage.id][0]?.id === task.id" @select="shift(task, -1)">{{ $t('ui.moveUp') }}</DropdownMenuItem>
                <DropdownMenuItem :disabled="columns[stage.id].at(-1)?.id === task.id" @select="shift(task, 1)">{{ $t('ui.moveDown') }}</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
          <div v-if="task.labels.length || task.priority !== 'none'" class="mt-2 flex flex-wrap gap-1.5">
            <Badge v-if="task.priority !== 'none'" variant="outline" class="capitalize" :class="'priority-' + task.priority">{{ $t('priority.' + task.priority) }}</Badge>
            <Badge v-for="label in task.labels" :key="label" variant="secondary">{{ label }}</Badge>
          </div>
          <div v-if="task.finish_date || task.assignee_id" class="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
            <span v-if="task.finish_date" class="flex shrink-0 items-center gap-1"><CalendarDays :size="13" aria-hidden="true" />{{ dateLabel(task.finish_date) }}</span>
            <span v-if="task.assignee_id" class="min-w-0 truncate"><bdi>{{ names.get(task.assignee_id) }}</bdi></span>
          </div>
        </Card>
        <p v-if="readonly && !columns[stage.id].length" class="p-2 text-sm text-muted-foreground">{{ $t('ui.noTasks') }}</p>
      </div>
      <Button v-if="!readonly" variant="ghost" class="min-h-11 shrink-0 w-full justify-start text-muted-foreground" :aria-label="$t('ui.addTaskTo', { status: $t('status.' + stage.id) })" @click="emit('create', stage.id)"><Plus :size="15" aria-hidden="true" /> {{ $t('ui.addTask') }}</Button>
    </section>
  </section>
</template>
