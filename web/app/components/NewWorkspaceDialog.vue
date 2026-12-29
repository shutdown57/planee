<script setup lang="ts">
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import type { Workspace } from '~/lib/types'

const open = defineModel<boolean>('open', { required: true })
const { loadWorkspaces } = usePlanee()
const name = ref('')
const error = ref('')
const busy = ref(false)
const id = useId()
watch(open, () => { name.value = ''; error.value = '' })

async function create() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const created = await api<Workspace>('/workspaces', { method: 'POST', body: { name: name.value } })
    open.value = false
    await loadWorkspaces().catch(() => { /* It was created. The workspace page reports its own access errors. */ })
    await navigateTo('/w/' + created.id)
  } catch (cause) { error.value = errorKey(cause) }
  finally { busy.value = false }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent>
      <DialogHeader>
        <DialogTitle>{{ $t('ui.newWorkspace') }}</DialogTitle>
        <DialogDescription>{{ $t('ui.newWorkspaceDescription') }}</DialogDescription>
      </DialogHeader>
      <form class="space-y-4" @submit.prevent="create">
        <Field class="gap-2"><FieldLabel :for="id">{{ $t('ui.workspaceName') }}</FieldLabel><Input :id="id" v-model="name" dir="auto" maxlength="120" required /></Field>
        <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
        <Button type="submit" :disabled="busy">{{ $t('ui.createWorkspace') }}</Button>
      </form>
    </DialogContent>
  </Dialog>
</template>
