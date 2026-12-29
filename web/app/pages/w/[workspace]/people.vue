<script setup lang="ts">
import { Field, FieldLabel } from '~/components/ui/field'
import { Button } from '~/components/ui/button'
import { Card, CardContent } from '~/components/ui/card'
import { Input } from '~/components/ui/input'
const route = useRoute()
const { user, workspaces, loadWorkspaces } = usePlanee()
const wid = computed(() => String(route.params.workspace))
const current = computed(() => workspaces.value.find(item => item.id === wid.value))
const name = ref('')
const error = ref('')
const saved = ref(false)
const peopleRevision = ref(0)
const agentsRevision = ref(0)
watch(current, value => { name.value = value?.name || '' }, { immediate: true })
async function reload() {
  error.value = ''
  try { await loadWorkspaces() } catch (e) { error.value = errorKey(e) }
}
async function rename() {
  saved.value = false
  error.value = ''
  try {
    await api('/workspaces/' + wid.value, { method: 'PATCH', body: { name: name.value } })
    await loadWorkspaces()
    saved.value = true
  } catch (e) { error.value = errorKey(e) }
}
</script>

<template>
  <div class="page-content max-w-4xl">
    <div class="page-heading">
      <div><h1 class="page-title min-w-0 break-words">{{ $t('ui.workspaceSettings') }}</h1><p v-if="current" class="page-subtitle"><bdi>{{ current.name }}</bdi></p></div>
      <ContextHelp topic="people" section="manage" />
    </div>
    <LoadFailure v-if="!current" error="ui.thisWorkspaceIsUnavailable" @retry="reload" />
    <template v-else>
      <FeedbackAlert v-if="error" class="mb-4">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
      <Card v-if="current.role === 'owner' || user?.platform_admin" class="mb-7 gap-0 py-0 shadow-none">
        <CardContent class="p-4">
          <form class="flex flex-wrap items-end gap-3" @submit.prevent="rename">
            <Field class="min-w-0 flex-[1_1_16rem] gap-2"><FieldLabel for="workspace-name">{{ $t('ui.workspaceName') }}</FieldLabel><Input dir="auto" id="workspace-name" v-model="name" class="min-h-11" maxlength="120" required /></Field>
            <Button variant="outline" type="submit">{{ $t('ui.save') }}</Button>
          </form>
          <p v-if="saved" class="mt-3 text-sm text-muted-foreground" role="status">{{ $t('ui.workspaceNameUpdated') }}</p>
        </CardContent>
      </Card>
      <MembershipPanel :key="wid + peopleRevision" :base="'/workspaces/' + wid" scope="workspace" :role="current.role" @changed="agentsRevision++" />
      <WorkspaceAgents v-if="current.role === 'owner'" :key="wid + ':' + agentsRevision" class="mt-7" :base="'/workspaces/' + wid" @changed="peopleRevision++" />
      <Card v-if="current.role === 'owner' || user?.platform_admin" class="mt-7 gap-0 py-0 shadow-none">
        <CardContent class="flex flex-wrap items-center justify-between gap-3 p-4">
          <p class="min-w-0 flex-[1_1_16rem] text-sm text-muted-foreground">{{ $t('ui.deleteWorkspaceSummary') }}</p>
          <DeleteWorkspaceDialog :key="wid" :workspace="current" />
        </CardContent>
      </Card>
    </template>
  </div>
</template>

<style scoped>
.page-title { overflow-wrap: anywhere; }
</style>
