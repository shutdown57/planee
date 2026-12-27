<script setup lang="ts">
import { ArrowDownUp, ArrowDownWideNarrow, ArrowUpNarrowWide, CalendarDays, MoreHorizontal, Plus } from '@lucide/vue'
import { Card, CardContent } from '~/components/ui/card'
import { Button } from '~/components/ui/button'
import { Badge } from '~/components/ui/badge'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { boardDateFields, compareStrings, sortBoardColumn, sortDirections, type BoardColumnSort, type BoardColumnSorts, type SortDirection } from '~/lib/taskSort'
import { stages, type Person, type Task } from '~/lib/types'
const { dateLabel } = usePlaneeFormats()
const { t } = useI18n()
const columnSorts = defineModel<BoardColumnSorts>('columnSorts', { required: true })
const props = defineProps<{
  tasks: Task[]
  visibleTasks: Task[]
  sort: 'default' | SortDirection
  people: Person[]
  readonly?: boolean
}>()
const emit = defineEmits<{
  create:[status: Task['status']]
  edit:[id: string]
  move:[task: Task, status: Task['status'], before?: string]
}>()
const dragged = ref<Task>()
const dragTarget = ref('')
const names = computed(() => new Map(props.people.map(person => [person.id, person.name])))
const orderedColumns = computed(() => {
  const groups: Record<Task['status'], Task[]> = { todo: [], progress: [], blocked: [], done: [] }
  for (const task of props.tasks) {
    if (!task.archived) groups[task.status].push(task)
  }
  for (const stage of stages) {
    const items = groups[stage.id]
    items.sort((a, b) => a.rank - b.rank || compareStrings(a.id, b.id))
    if (isDescending(stage.id)) items.reverse()
  }
  return groups
})
const visibleIds = computed(() => new Set(props.visibleTasks.map(task => task.id)))
const columns = computed(() => ({
  todo: visibleColumn('todo'),
  progress: visibleColumn('progress'),
  blocked: visibleColumn('blocked'),
  done: visibleColumn('done'),
}))

function visibleColumn(status: Task['status']) {
  return sortBoardColumn(orderedColumns.value[status].filter(task => visibleIds.value.has(task.id)), columnSort(status))
}

function columnSort(status: Task['status']) { return columnSorts.value[status] ?? 'default' }

function setColumnSort(status: Task['status'], sort: BoardColumnSort) {
  columnSorts.value = { ...columnSorts.value, [status]: sort }
}

function sortOption(field: string, direction: string) {
  return t('sort.option', { field: t('sort.' + field), direction: t(direction === 'asc' ? 'sort.oldestFirst' : 'sort.newestFirst') })
}

function sortLabel(status: Task['status']) {
  const sort = columnSort(status)
  const name = t('status.' + status)
  if (sort === 'default') return t('sort.columnLabel', { status: name })
  const [field = '', direction = ''] = sort.split('-')
  return t('sort.columnActive', { status: name, order: sortOption(field, direction) })
}

function isDescending(status: Task['status']) {
  return props.sort === 'default' ? status !== 'todo' : props.sort === 'desc'
}

function dragStart(event: DragEvent, task: Task) {
  if (props.readonly) return
  dragged.value = task
  event.dataTransfer?.setData('text/plain', task.id)
}

function drop(status: Task['status'], targetId?: string) {
  if (dragged.value) place(dragged.value, status, targetId)
  dragEnd()
}

function dragOver(event: DragEvent, status: Task['status'], targetId?: string) {
  const source = dragged.value
  const sorted = columnSort(status) !== 'default'
  if (props.readonly || !source || (sorted && source.status === status)) {
    dragTarget.value = ''
    return
  }
  event.preventDefault()
  dragTarget.value = sorted ? status : (targetId ?? status)
}

function dragEnd() { dragged.value = undefined; dragTarget.value = '' }

function place(task: Task, status: Task['status'], targetId?: string, after = false) {
  if (props.readonly || task.id === targetId) return
  if (columnSort(status) !== 'default') {
    if (task.status !== status) emit('move', task, status)
    return
  }
  const column = orderedColumns.value[status].filter(item => item.id !== task.id)
  let position = column.length
  if (targetId !== undefined) {
    const index = column.findIndex(item => item.id === targetId)
    if (index === -1) return
    position = after ? index + 1 : index
  }
  // The move endpoint inserts before an anchor in ascending rank order.
  const before = column[isDescending(status) ? position - 1 : position]?.id
  emit('move', task, status, before)
}

function shift(task: Task, direction: -1 | 1) {
  const items = columns.value[task.status]
  const index = items.findIndex(item => item.id === task.id)
  const neighbor = items[index + direction]
  if (index !== -1 && neighbor) place(task, task.status, neighbor.id, direction === 1)
}
</script>

<template>
  <section class="board-grid project-scroll" tabindex="0" :aria-label="$t('ui.kanbanBoard')">
    <section v-for="stage in stages" :key="stage.id" class="board-column" :class="{ 'drop-highlight': dragTarget === stage.id }" :aria-label="$t('status.' + stage.id)" @dragover="dragOver($event, stage.id)" @drop.prevent="drop(stage.id)">
      <header class="column-header border-b pb-2" :class="stage.color">
        <h2>{{ $t('status.' + stage.id) }}</h2>
        <Badge variant="outline" class="lane-count border-border bg-card text-muted-foreground">{{ $n(columns[stage.id].length, 'count') }}</Badge>
        <div class="ms-auto flex shrink-0 items-center">
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
              <Button type="button" size="icon-sm" variant="ghost" :class="{ 'bg-accent text-accent-foreground': columnSort(stage.id) !== 'default' }" :aria-label="sortLabel(stage.id)">
                <component :is="columnSort(stage.id) === 'default' ? ArrowDownUp : columnSort(stage.id).endsWith('-asc') ? ArrowUpNarrowWide : ArrowDownWideNarrow" :size="16" aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuRadioGroup :model-value="columnSort(stage.id)" :aria-label="$t('sort.label')">
                <DropdownMenuRadioItem value="default" @select="setColumnSort(stage.id, 'default')">{{ $t('sort.boardOrder') }}</DropdownMenuRadioItem>
                <DropdownMenuSeparator />
                <template v-for="field in boardDateFields" :key="field">
                  <template v-if="field !== 'completionDate' || stage.id === 'done'">
                    <DropdownMenuRadioItem v-for="direction in sortDirections" :key="direction" :value="`${field}-${direction}`" @select="setColumnSort(stage.id, `${field}-${direction}`)">
                      {{ sortOption(field, direction) }}
                    </DropdownMenuRadioItem>
                  </template>
                </template>
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
          <Button v-if="!readonly" type="button" size="icon-sm" variant="ghost" :aria-label="$t('ui.addTaskTo', { status: $t('status.' + stage.id) })" @click="emit('create', stage.id)"><Plus :size="16" aria-hidden="true" /></Button>
        </div>
      </header>
      <div class="board-cards project-scroll" role="group" tabindex="0" :aria-label="$t('status.' + stage.id)">
        <Card v-for="task in columns[stage.id]" :key="task.id" as="article" class="task-card block gap-0 p-0 text-card-foreground shadow-none" :class="{ 'drop-highlight': dragTarget === task.id }" :draggable="!readonly" @dragstart="dragStart($event, task)" @dragend="dragEnd" @dragover.stop="dragOver($event, stage.id, task.id)" @drop.stop.prevent="drop(stage.id, task.id)">
          <CardContent class="p-3">
          <div class="flex items-start gap-1">
            <Button variant="link" type="button" class="h-auto min-w-0 justify-start whitespace-normal p-0 text-start flex-1 break-words font-semibold leading-snug text-card-foreground" @click="emit('edit', task.id)"><bdi class="task-title min-w-0">{{ task.title }}</bdi></Button>
            <DropdownMenu v-if="!readonly">
              <DropdownMenuTrigger as-child><Button variant="ghost" size="icon-sm" class="-me-1 -mt-1" :aria-label="$t('ui.moveTask', { name: isolate(task.title) })"><MoreHorizontal :size="16" aria-hidden="true" /></Button></DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>{{ $t('ui.moveTo') }}</DropdownMenuLabel>
                <DropdownMenuItem v-for="option in stages.filter(item => item.id !== stage.id)" :key="option.id" @select="emit('move', task, option.id)">{{ $t('status.' + option.id) }}</DropdownMenuItem>
                <DropdownMenuItem v-if="columnSort(stage.id) === 'default'" :disabled="columns[stage.id][0]?.id === task.id" @select="shift(task, -1)">{{ $t('ui.moveUp') }}</DropdownMenuItem>
                <DropdownMenuItem v-if="columnSort(stage.id) === 'default'" :disabled="columns[stage.id].at(-1)?.id === task.id" @select="shift(task, 1)">{{ $t('ui.moveDown') }}</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
          <div v-if="task.labels.length || task.priority !== 'none'" class="mt-2 flex flex-wrap gap-1.5">
            <Badge v-if="task.priority !== 'none'" variant="outline" class="capitalize" :class="'priority-' + task.priority">{{ $t('priority.' + task.priority) }}</Badge>
            <Badge v-for="label in task.labels" :key="label" variant="secondary" class="max-w-full whitespace-normal [overflow-wrap:anywhere]"><bdi>{{ label }}</bdi></Badge>
          </div>
          <div v-if="task.finish_date || task.assignee_id" class="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
            <time v-if="task.finish_date" :datetime="task.finish_date" class="flex shrink-0 items-center gap-1 tabular-nums"><CalendarDays :size="13" aria-hidden="true" />{{ dateLabel(task.finish_date) }}</time>
            <span v-if="task.assignee_id" class="min-w-0 truncate"><bdi>{{ names.get(task.assignee_id) }}</bdi></span>
          </div>
          <TaskTimestamps :task="task" class="mt-2 border-t pt-2" />
          </CardContent>
        </Card>
        <p v-if="!columns[stage.id].length" class="rounded-md border border-dashed px-3 py-4 text-sm text-muted-foreground">{{ $t('ui.noTasks') }}</p>
      </div>
      <Button v-if="!readonly" variant="ghost" class="min-h-11 shrink-0 w-full justify-start text-muted-foreground" :aria-label="$t('ui.addTaskTo', { status: $t('status.' + stage.id) })" @click="emit('create', stage.id)"><Plus :size="15" aria-hidden="true" /> {{ $t('ui.addTask') }}</Button>
    </section>
  </section>
</template>

<style scoped>
.column-header h2 { min-width: 0; overflow-wrap: anywhere; }
.lane-count { min-inline-size: 1.5rem; justify-content: center; font-variant-numeric: tabular-nums; }
.task-card:hover, .task-card:focus-within { border-color: var(--chrome-edge); }

@media (pointer: coarse) {
  .column-header :deep(button), .task-card :deep(button[aria-haspopup]) { min-inline-size: 2.75rem; min-block-size: 2.75rem; }
}
</style>
