<script setup lang="ts">
import { Trash2 } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '~/components/ui/dialog'
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import type { Workspace } from '~/lib/types'

const props = defineProps<{ workspace: Workspace }>()
const { workspaces } = usePlanee()
const open = ref(false)
const typed = ref('')
const error = ref('')
const busy = ref(false)
const id = useId()
const matches = computed(() => typed.value.trim() === props.workspace.name.trim())
watch(open, () => { typed.value = ''; error.value = '' })

async function remove() {
  if (busy.value || !matches.value) return
  busy.value = true
  error.value = ''
  const deleted = props.workspace.id
  try {
    await api('/workspaces/' + deleted, { method: 'DELETE', body: { name: typed.value } })
    open.value = false
    const remaining = workspaces.value.filter(item => item.id !== deleted)
    const next = remaining.find(item => item.role) ?? remaining[0]
    // Leave this page before it loses its workspace. The start page redirects to listed workspaces, so it goes last.
    if (next) await navigateTo('/w/' + next.id, { replace: true })
    workspaces.value = remaining
    if (!next) await navigateTo('/', { replace: true })
  } catch (cause) { error.value = errorKey(cause) }
  finally { busy.value = false }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogTrigger as-child><Button variant="outline" class="min-h-11 text-destructive"><Trash2 :size="16" aria-hidden="true" /> {{ $t('ui.deleteWorkspace') }}</Button></DialogTrigger>
    <DialogContent>
      <DialogHeader>
        <DialogTitle>{{ $t('ui.deleteWorkspace') }}</DialogTitle>
        <DialogDescription>{{ $t('ui.deleteWorkspaceWarning') }}</DialogDescription>
      </DialogHeader>
      <p class="whitespace-pre-wrap font-medium [overflow-wrap:anywhere]"><bdi class="select-all">{{ workspace.name }}</bdi></p>
      <form class="space-y-4" @submit.prevent="remove">
        <Field class="gap-2"><FieldLabel :for="id">{{ $t('ui.typeWorkspaceName') }}</FieldLabel><Input :id="id" v-model="typed" dir="auto" autocomplete="off" spellcheck="false" required /></Field>
        <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
        <Button type="submit" variant="destructive" :disabled="busy || !matches">{{ $t('ui.deletePermanently') }}</Button>
      </form>
    </DialogContent>
  </Dialog>
</template>
