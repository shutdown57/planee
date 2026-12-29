<script setup lang="ts">
import { Field, FieldLabel, FieldError } from '~/components/ui/field'
import { Archive, ArrowUpRight, History, MessageSquare, Trash2 } from '@lucide/vue'
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Badge } from '~/components/ui/badge'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
import { Label } from '~/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '~/components/ui/sheet'
import { Skeleton } from '~/components/ui/skeleton'
import { Textarea } from '~/components/ui/textarea'
import { priorities, stages, type Attachment, type Person, type Task, type TaskEntry } from '~/lib/types'

const { timestampLabel } = usePlaneeFormats()
const { activityText } = useSystemMessages()
const { localeProperties } = useI18n()
const props = defineProps<{ base: string; people: Person[]; taskId?: string; status?: Task['status']; open: boolean; readonly?: boolean; canDelete?: boolean; projectLink?: string; projectRevision?: number }>()
const emit = defineEmits<{ close: []; closeAutoFocus: [event: Event]; saved: [task: Task]; deleted: []; unavailable: [code: string] }>()
const form = reactive({ title:'', description:'', status:'todo' as Task['status'], priority:'none' as Task['priority'], assignee_id:'', labels:'', start_date:'', finish_date:'', version:0, archived:false })
const savedTask = shallowRef<Task>()
const entries = ref<TaskEntry[]>([])
const attachments = ref<Attachment[]>([])
const loading = ref(false)
const loadFailed = ref(false)
const busy = ref(false)
const error = ref('')
const stale = ref(false)
const comment = ref('')
const mention = ref('none')
const deleting = ref(false)
const deleteButton = useTemplateRef<HTMLElement>('deleteButton')
const mentions = ref<string[]>([])

function fill(task?: Task) {
  Object.assign(form, {
    title:task?.title || '', description:task?.description || '', status:task?.status || props.status || 'todo',
    priority:task?.priority || 'none', assignee_id:task?.assignee_id || 'none', labels:task?.labels.join(', ') || '',
    start_date:task?.start_date || '', finish_date:task?.finish_date || '', version:task?.version || 0, archived:task?.archived || false,
  })
}
async function load(signal?: AbortSignal, keepDraft = false) {
  if (!props.taskId) { fill(); entries.value = []; attachments.value = []; loading.value = false; return }
  const base = props.base
  const id = props.taskId
  const current = () => !signal?.aborted && props.open && props.base === base && props.taskId === id
  loading.value = true
  loadFailed.value = false
  try {
    const result = await api<{task:Task;entries:TaskEntry[];attachments:Attachment[]}>(base + '/tasks/' + id, { signal })
    if (!current()) return
    savedTask.value = result.task
    if (!keepDraft) fill(result.task)
    else form.version = result.task.version
    entries.value = result.entries
    attachments.value = result.attachments
    stale.value = false
  } catch (e) {
    if (!current()) return
    error.value = errorKey(e)
    loadFailed.value = true
    if (e instanceof RequestError && [401, 403, 404].includes(e.status)) emit('unavailable', error.value)
  }
  finally { if (current()) loading.value = false }
}
watch([() => props.open, () => props.taskId, () => props.base], ([open], _, onCleanup) => {
  if (!open) return
  const abort = new AbortController()
  onCleanup(() => abort.abort())
  error.value = ''
  loadFailed.value = false
  savedTask.value = undefined
  entries.value = []
  attachments.value = []
  stale.value = false
  comment.value = ''
  mention.value = 'none'
  mentions.value = []
  void load(abort.signal)
}, { immediate:true })

watch(() => props.projectRevision, async (_, previous, onCleanup) => {
  if (previous === undefined || !props.open || !props.taskId || loading.value || busy.value) return
  const abort = new AbortController()
  onCleanup(() => abort.abort())
  const path = props.base + '/tasks/' + props.taskId
  try {
    const result = await api<{task:Task;entries:TaskEntry[];attachments:Attachment[]}>(path, { signal: abort.signal })
    if (!props.open || abort.signal.aborted || path !== props.base + '/tasks/' + props.taskId) return
    if (savedTask.value && savedTask.value.id === result.task.id && savedTask.value.version > result.task.version) return
    savedTask.value = result.task
    entries.value = result.entries
    attachments.value = result.attachments
    if (form.version !== result.task.version) {
      stale.value = true
      if (!error.value) error.value = 'errors.taskConflict'
    }
  } catch (err) {
    if (!abort.signal.aborted && err instanceof RequestError && [401, 403, 404].includes(err.status)) {
      error.value = errorKey(err)
      emit('unavailable', error.value)
    }
  }
})

async function save(archived = form.archived) {
  busy.value = true
  error.value = ''
  try {
    const task = await api<Task>(props.base + '/tasks' + (props.taskId ? '/' + props.taskId : ''), {
      method:props.taskId ? 'PUT' : 'POST', body:{ ...form, archived, assignee_id:form.assignee_id === 'none' ? null : form.assignee_id, labels:form.labels.split(/[,،]/).map(label => label.trim()).filter(Boolean), start_date:form.start_date || null, finish_date:form.finish_date || null },
    })
    emit('saved', task)
    emit('close')
  } catch (e) {
    error.value = errorKey(e)
    if (e instanceof RequestError && [401, 403, 404].includes(e.status)) emit('unavailable', error.value)
    stale.value = e instanceof RequestError && e.status === 409 && e.code === 'taskConflict'
  } finally { busy.value = false }
}
async function remove() {
  busy.value = true
  error.value = ''
  try {
    await api(props.base + '/tasks/' + props.taskId, { method:'DELETE', body:{ version:form.version } })
    emit('close')
    emit('deleted')
  } catch (e) {
    error.value = errorKey(e)
    if (e instanceof RequestError && [401, 403, 404].includes(e.status)) emit('unavailable', error.value)
    stale.value = e instanceof RequestError && e.status === 409 && e.code === 'taskConflict'
  } finally { busy.value = false }
}
async function sendComment() {
  if (!comment.value.trim()) return
  busy.value = true
  error.value = ''
  try {
    await api(props.base + '/tasks/' + props.taskId + '/comments', { method:'POST', body:{ body:comment.value, mentions:mentions.value } })
    comment.value = ''
    mentions.value = []
    mention.value = 'none'
    const result = await api<{entries:TaskEntry[]}>(props.base + '/tasks/' + props.taskId)
    entries.value = result.entries
  } catch (e) {
    error.value = errorKey(e)
    if (e instanceof RequestError && [401, 403, 404].includes(e.status)) emit('unavailable', error.value)
  }
  finally { busy.value = false }
}
async function refreshAttachments() {
  const path = props.base + '/tasks/' + props.taskId
  try {
    const result = await api<{entries:TaskEntry[];attachments:Attachment[]}>(path)
    if (path !== props.base + '/tasks/' + props.taskId) return
    entries.value = result.entries
    attachments.value = result.attachments
  } catch (e) {
    if (e instanceof RequestError && [401, 403, 404].includes(e.status)) emit('unavailable', errorKey(e))
  }
}
function markMention(value: unknown) {
  if (typeof value !== 'string' || value === 'none') return
  const person = props.people.find(item => item.id === value)
  if (person && !mentions.value.includes(value)) {
    mentions.value.push(value)
    comment.value += (comment.value ? ' ' : '') + '@' + person.name + ' '
  }
  mention.value = 'none'
}
</script>

<template>
  <Sheet :open="open" @update:open="value => { if (!value) emit('close') }">
    <SheetContent :side="localeProperties.dir === 'rtl' ? 'left' : 'right'" class="task-sheet w-full gap-0 overflow-y-auto sm:w-full sm:max-w-lg" @close-auto-focus="emit('closeAutoFocus', $event)">
      <SheetHeader class="shrink-0 border-b px-5 py-5 pe-12">
        <SheetTitle class="text-xl">{{ taskId ? $t('ui.taskDetails') : $t('ui.newTask') }}</SheetTitle>
        <SheetDescription>{{ taskId ? $t('ui.updateTheTaskOrReviewItsActivity') : $t('ui.startWithATitleAddTheRestWhenYoureReady') }}</SheetDescription>
      </SheetHeader>
      <div class="space-y-6 px-5 py-5">
        <div v-if="loading" role="status" class="space-y-4">
          <span class="sr-only">{{ $t('ui.loadingTask') }}</span>
          <Skeleton class="h-10" />
          <Skeleton class="h-20" />
          <div class="grid grid-cols-2 gap-3"><Skeleton class="h-10" /><Skeleton class="h-10" /></div>
        </div>
        <div v-else-if="loadFailed" class="space-y-3">
          <FeedbackAlert>{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
          <Button type="button" variant="outline" @click="error = ''; load()">{{ $t('ui.retry') }}</Button>
        </div>
        <form v-else class="space-y-4" @submit.prevent="save()">
          <div v-if="projectLink || form.archived" class="flex flex-wrap items-center gap-2">
            <Button v-if="projectLink" as-child variant="outline" size="sm">
              <NuxtLink :to="projectLink" target="_blank" rel="noopener"><ArrowUpRight :size="15" aria-hidden="true" class="rtl:-scale-x-100" />{{ $t('ui.openProjectInNewTab') }}</NuxtLink>
            </Button>
            <Badge v-if="form.archived" variant="secondary"><Archive aria-hidden="true" />{{ $t('ui.archived') }}</Badge>
          </div>
          <TaskTimestamps v-if="taskId && savedTask" :task="savedTask" details class="rounded-md border bg-muted/20 px-3 py-2" />
          <fieldset class="min-w-0 space-y-4" :disabled="readonly || busy">
            <Field class="gap-2"><FieldLabel for="task-title">{{ $t('ui.title') }}</FieldLabel><Input dir="auto" id="task-title" v-model="form.title" required maxlength="200" /></Field>
            <Field class="gap-2"><FieldLabel for="task-description">{{ $t('ui.description') }}</FieldLabel><Textarea dir="auto" id="task-description" v-model="form.description" rows="3" /></Field>
            <div class="grid gap-3 sm:grid-cols-2">
              <Field class="gap-2"><FieldLabel for="task-status">{{ $t('ui.status') }}</FieldLabel><Select v-model="form.status" :disabled="readonly"><SelectTrigger id="task-status" class="w-full"><SelectValue /></SelectTrigger><SelectContent><SelectItem v-for="stage in stages" :key="stage.id" :value="stage.id">{{ $t('status.' + stage.id) }}</SelectItem></SelectContent></Select></Field>
              <Field class="gap-2"><FieldLabel for="task-priority">{{ $t('ui.priority') }}</FieldLabel><Select v-model="form.priority" :disabled="readonly"><SelectTrigger id="task-priority" class="w-full capitalize"><SelectValue /></SelectTrigger><SelectContent><SelectItem v-for="priority in priorities" :key="priority" :value="priority" class="capitalize">{{ $t('priority.' + priority) }}</SelectItem></SelectContent></Select></Field>
            </div>
            <Field class="gap-2"><FieldLabel for="task-assignee">{{ $t('ui.assignee') }}</FieldLabel><Select v-model="form.assignee_id" :disabled="readonly"><SelectTrigger id="task-assignee" class="w-full"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="none">{{ $t('ui.unassigned') }}</SelectItem><SelectItem v-for="person in people" :key="person.id" :value="person.id"><bdi>{{ person.name }}</bdi></SelectItem></SelectContent></Select></Field>
            <div class="grid gap-3 sm:grid-cols-2">
              <Field class="gap-2"><FieldLabel for="task-start">{{ $t('ui.startDate') }}</FieldLabel><CalendarDateInput id="task-start" v-model="form.start_date" /></Field>
              <Field class="gap-2"><FieldLabel for="task-finish">{{ $t('ui.finishDate') }}</FieldLabel><CalendarDateInput id="task-finish" v-model="form.finish_date" /></Field>
            </div>
            <Field class="gap-2"><FieldLabel for="task-labels">{{ $t('ui.labels') }}</FieldLabel><Input dir="auto" id="task-labels" v-model="form.labels" :placeholder="$t('ui.separateLabelsWithCommas')" /></Field>
          </fieldset>
          <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
          <div v-if="stale" class="flex flex-wrap gap-2">
            <Button type="button" variant="outline" @click="error = ''; load()">{{ $t('ui.loadSavedTask') }}</Button><Button type="button" variant="outline" @click="error = 'ui.draftKept'; load(undefined, true)">{{ $t('ui.keepMyDraft') }}</Button>
          </div>
          <SheetFooter v-if="!readonly" class="flex-row flex-wrap justify-start gap-2 border-t px-0 pb-0 pt-4">
            <Button type="submit" :disabled="busy || stale">{{ taskId ? $t('ui.saveChanges') : $t('ui.createTask') }}</Button>
            <Button v-if="taskId" type="button" variant="outline" :disabled="busy || stale" @click="save(!form.archived)"><Archive :size="15" aria-hidden="true" /> {{ form.archived ? $t('ui.restoreTask') : $t('ui.archiveTask') }}</Button>
            <span v-if="taskId && canDelete" ref="deleteButton"><Button type="button" variant="outline" class="text-destructive" :disabled="busy || stale" @click="deleting = true"><Trash2 :size="15" aria-hidden="true" /> {{ $t('ui.deleteTask') }}</Button></span>
            <AlertDialog v-model:open="deleting">
              <AlertDialogContent @close-auto-focus="event => { event.preventDefault(); deleteButton?.querySelector('button')?.focus() }">
                <AlertDialogHeader>
                  <AlertDialogTitle>{{ $t('ui.deleteTaskTitle') }}</AlertDialogTitle>
                  <AlertDialogDescription>{{ $t('ui.deleteTaskWarning') }}</AlertDialogDescription>
                </AlertDialogHeader>
                <p class="font-medium [overflow-wrap:anywhere]"><bdi>{{ savedTask?.title }}</bdi></p>
                <AlertDialogFooter>
                  <AlertDialogCancel>{{ $t('ui.cancel') }}</AlertDialogCancel>
                  <AlertDialogAction @click="remove">{{ $t('ui.deletePermanently') }}</AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </SheetFooter>
        </form>
        <TaskAttachments v-if="taskId && !loading && !loadFailed" :key="taskId" :path="base + '/tasks/' + taskId + '/attachments'" :items="attachments" :readonly="readonly || savedTask?.archived" :manager="canDelete" @changed="refreshAttachments" />
        <section v-if="taskId && !loading && !loadFailed" class="space-y-3 border-t pt-4">
          <h3 class="flex items-center gap-2 text-sm font-semibold"><History :size="16" aria-hidden="true" /> {{ $t('ui.activity') }}</h3>
          <form v-if="!readonly && !form.archived" class="space-y-2" @submit.prevent="sendComment">
            <Label for="comment">{{ $t('ui.comment') }}</Label><Textarea dir="auto" id="comment" v-model="comment" maxlength="4000" />
            <div class="flex flex-wrap gap-2">
              <Select v-model="mention" @update:model-value="markMention"><SelectTrigger :aria-label="$t('ui.mentionSomeone')"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="none">{{ $t('ui.mentionSomeone') }}</SelectItem><SelectItem v-for="person in people" :key="person.id" :value="person.id"><bdi>{{ person.name }}</bdi></SelectItem></SelectContent></Select>
              <Button type="submit" variant="outline" :disabled="busy || !comment.trim()"><MessageSquare :size="15" aria-hidden="true" /> {{ $t('ui.postComment') }}</Button>
            </div>
          </form>
          <ul class="divide-y">
            <li v-for="entry in entries" :key="entry.id" class="space-y-1 py-3">
              <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 text-xs">
                <bdi class="min-w-0 break-words font-medium">{{ entry.actor_name }}</bdi>
                <time :datetime="entry.created_at" class="text-muted-foreground">{{ timestampLabel(entry.created_at) }}</time>
              </div>
              <p dir="auto" class="whitespace-pre-wrap break-words text-sm">{{ entry.kind === 'comment' ? entry.body : activityText(entry.body) }}</p>
            </li>
          </ul>
        </section>
        <ContextHelp topic="tasks" :section="stale ? 'conflicts' : 'details'" />
      </div>
    </SheetContent>
  </Sheet>
</template>

<style scoped>
.task-sheet { overscroll-behavior: contain; }
</style>
