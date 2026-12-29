<script setup lang="ts">
import { Download, FileCode, FileText, LoaderCircle, Paperclip, Trash2 } from '@lucide/vue'
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Button } from '~/components/ui/button'
import { FieldError } from '~/components/ui/field'
import type { Attachment } from '~/lib/types'

const props = defineProps<{ path: string; items: Attachment[]; readonly?: boolean; manager?: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { user } = usePlanee()
const { fileSize, timestampLabel } = usePlaneeFormats()
const extensions = '.png,.jpg,.jpeg,.gif,.webp,.pdf,.html,.htm,.md,.markdown'
const input = useTemplateRef<HTMLInputElement>('input')
const section = useTemplateRef<HTMLElement>('section')
const uploading = ref('')
const dropping = ref(false)
const failures = ref<{ name: string; key: string }[]>([])
const removing = shallowRef<Attachment>()
const confirming = ref(false)
const busy = ref(false)
const url = (item: Attachment) => '/api/v1' + props.path + '/' + item.id

async function upload(files: File[]) {
  if (props.readonly || uploading.value || !files.length) return
  failures.value = []
  for (const file of files) {
    uploading.value = file.name
    try {
      // The server checks again. This saves sending a file that it will refuse.
      if (!extensions.split(',').some(extension => file.name.toLowerCase().endsWith(extension))) throw new RequestError(422, '', 'attachmentType')
      if (file.size > 10 * 1024 * 1024) throw new RequestError(413, '', 'attachmentSize')
      await api(props.path, { method: 'POST', body: file, headers: { 'X-File-Name': encodeURIComponent(file.name) } })
    } catch (error) {
      failures.value.push({ name: file.name, key: errorKey(error) })
    }
    emit('changed') // A failure can mean that the task or its files changed.
  }
  uploading.value = ''
}
function choose(event: Event) {
  const field = event.target as HTMLInputElement
  void upload([...field.files ?? []])
  field.value = '' // Lets a person choose the same file again.
}
function drop(event: DragEvent) {
  dropping.value = false
  void upload([...event.dataTransfer?.files ?? []])
}
async function remove() {
  const item = removing.value
  if (!item) return
  busy.value = true
  failures.value = []
  try {
    await api(props.path + '/' + item.id, { method: 'DELETE' })
  } catch (error) {
    failures.value.push({ name: item.name, key: errorKey(error) })
  }
  emit('changed')
  busy.value = false
}
</script>

<template>
  <section ref="section" tabindex="-1" aria-labelledby="attachments-title" class="space-y-3 border-t pt-4 outline-none"
    @dragover.prevent="dropping = !readonly" @dragleave="dropping = !!section?.contains($event.relatedTarget as Node | null)" @drop.prevent="drop">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 id="attachments-title" class="flex items-center gap-2 text-sm font-semibold"><Paperclip :size="16" aria-hidden="true" /> {{ $t('ui.attachments') }}</h3>
      <template v-if="!readonly">
        <input ref="input" type="file" multiple hidden :accept="extensions" data-testid="attachment-input" @change="choose">
        <Button type="button" variant="outline" size="sm" :disabled="!!uploading" aria-describedby="attachments-help" @click="input?.click()">{{ $t('ui.addFiles') }}</Button>
      </template>
    </div>
    <p v-if="!readonly" id="attachments-help" class="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground" :class="{ 'border-primary bg-accent': dropping }">{{ $t('ui.attachmentsHelp') }}</p>
    <p v-else-if="!items.length" class="text-sm text-muted-foreground">{{ $t('ui.noAttachments') }}</p>
    <p role="status" class="text-sm text-muted-foreground" :class="{ 'sr-only': !uploading }">
      <span v-if="uploading" class="flex items-center gap-2"><LoaderCircle :size="15" aria-hidden="true" class="shrink-0 animate-spin motion-reduce:animate-none" /><span class="min-w-0 [overflow-wrap:anywhere]">{{ $t('ui.uploadingFile', { name: isolate(uploading) }) }}</span></span>
    </p>
    <FieldError v-if="failures.length">
      <p v-for="(failure, index) in failures" :key="index" class="[overflow-wrap:anywhere]"><bdi>{{ failure.name }}</bdi>: {{ $t(failure.key, $t('errors.generic')) }}</p>
    </FieldError>
    <ul v-if="items.length" class="divide-y rounded-md border">
      <li v-for="item in items" :key="item.id" class="flex items-center gap-3 p-2">
        <img v-if="item.media_type.startsWith('image/')" :src="url(item)" alt="" loading="lazy" decoding="async" class="size-12 shrink-0 rounded border bg-muted object-cover">
        <span v-else class="grid size-12 shrink-0 place-items-center rounded border bg-muted text-muted-foreground"><FileCode v-if="item.media_type === 'text/html'" :size="20" aria-hidden="true" /><FileText v-else :size="20" aria-hidden="true" /></span>
        <div class="min-w-0 flex-1">
          <!-- Planee only downloads HTML files. -->
          <span v-if="item.media_type === 'text/html'" class="text-sm font-medium [overflow-wrap:anywhere]"><bdi>{{ item.name }}</bdi></span>
          <a v-else :href="url(item)" target="_blank" rel="noopener" class="rounded text-sm font-medium underline-offset-4 outline-none [overflow-wrap:anywhere] hover:underline focus-visible:ring-3 focus-visible:ring-ring/50"><bdi>{{ item.name }}</bdi><span class="sr-only"> ({{ $t('ui.opensInNewTab') }})</span></a>
          <p class="text-xs text-muted-foreground"><bdi>{{ fileSize(item.size) }}</bdi> · <bdi>{{ item.actor_name }}</bdi> · <time :datetime="item.created_at">{{ timestampLabel(item.created_at) }}</time></p>
        </div>
        <Button as-child variant="ghost" size="icon-sm"><a :href="url(item) + '?download'" download :aria-label="$t('ui.downloadFile', { name: isolate(item.name) })" :title="$t('ui.downloadFile', { name: isolate(item.name) })"><Download aria-hidden="true" /></a></Button>
        <Button v-if="!readonly && (manager || item.created_by === user?.id)" type="button" variant="ghost" size="icon-sm" class="text-destructive" :disabled="busy" :aria-label="$t('ui.deleteFile', { name: isolate(item.name) })" :title="$t('ui.deleteFile', { name: isolate(item.name) })" @click="removing = item; confirming = true"><Trash2 aria-hidden="true" /></Button>
      </li>
    </ul>
    <AlertDialog v-model:open="confirming">
      <AlertDialogContent @close-auto-focus="event => { event.preventDefault(); section?.focus() }">
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('ui.deleteFileTitle') }}</AlertDialogTitle>
          <AlertDialogDescription>{{ $t('ui.deleteFileWarning') }}</AlertDialogDescription>
        </AlertDialogHeader>
        <p class="font-medium [overflow-wrap:anywhere]"><bdi>{{ removing?.name }}</bdi></p>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('ui.cancel') }}</AlertDialogCancel>
          <AlertDialogAction @click="remove">{{ $t('ui.deletePermanently') }}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </section>
</template>
