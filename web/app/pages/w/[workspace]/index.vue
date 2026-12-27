<script setup lang="ts">
import { Field, FieldLabel, FieldError } from '~/components/ui/field'
import { FolderKanban, Plus } from '@lucide/vue'
import { Badge } from '~/components/ui/badge'
import { Button } from '~/components/ui/button'
import { Card, CardHeader } from '~/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '~/components/ui/dialog'
import { Input } from '~/components/ui/input'
import { Item } from '~/components/ui/item'
import { Skeleton } from '~/components/ui/skeleton'
import { Textarea } from '~/components/ui/textarea'
import { projectPath, type Project } from '~/lib/types'

const route = useRoute()
const { user, workspace, projectVersion } = usePlanee()
const wid = computed(() => String(route.params.workspace))
const projects = ref<Project[]>([])
const loading = ref(true)
const attempt = ref(0)
const error = ref('')
const createError = ref('')
const open = ref(false)
const name = ref('')
const description = ref('')
const busy = ref(false)
const canCreate = computed(() => workspace.value?.id === wid.value && ['owner','admin'].includes(workspace.value.role || ''))

watch([wid, () => user.value?.id, attempt, projectVersion], async ([id, userId], previous, onCleanup) => {
  const abort = new AbortController()
  onCleanup(() => abort.abort())
  if (id !== previous?.[0] || userId !== previous?.[1]) projects.value = []
  loading.value = true
  error.value = ''
  if (!userId) return
  try {
    const result = await api<Project[]>(`/workspaces/${id}/projects`, { signal: abort.signal })
    if (!abort.signal.aborted) projects.value = result
  }
  catch (e) { if (!abort.signal.aborted) error.value = errorKey(e) }
  finally { if (!abort.signal.aborted) loading.value = false }
}, { immediate: true, flush: 'sync' })

async function create() {
  createError.value = ''
  busy.value = true
  try {
    const project = await api<Project>(`/workspaces/${wid.value}/projects`, { method: 'POST', body: { name: name.value, description: description.value } })
    projectVersion.value += 1
    open.value = false
    await navigateTo(projectPath(wid.value, project.id))
  } catch (e) { createError.value = errorKey(e) }
  finally { busy.value = false }
}
</script>

<template>
  <div class="page-content dashboard">
    <div class="page-heading">
      <h1 class="page-title"><bdi>{{ workspace?.name || $t('ui.yourWorkspace') }}</bdi></h1>
      <div class="page-actions">
        <ContextHelp topic="projects" section="workspace" />
        <Button v-if="user?.platform_admin && !canCreate" variant="outline" as-child><NuxtLink :to="'/w/' + wid + '/people'">{{ $t('ui.manageWorkspace') }}</NuxtLink></Button>
      <Dialog v-if="canCreate" v-model:open="open">
        <DialogTrigger as-child><Button><Plus :size="17" aria-hidden="true" /> {{ $t('ui.newProject') }}</Button></DialogTrigger>
        <DialogContent><DialogHeader><DialogTitle>{{ $t('ui.newProject') }}</DialogTitle><DialogDescription>{{ $t('ui.inviteTeammatesAfterYouCreateTheProject') }}</DialogDescription></DialogHeader>
          <form class="space-y-4" @submit.prevent="create">
            <Field class="gap-2"><FieldLabel for="project-name">{{ $t('ui.projectName') }}</FieldLabel><Input dir="auto" id="project-name" v-model="name" maxlength="120" required /></Field>
            <Field class="gap-2"><FieldLabel for="project-description">{{ $t('ui.description') }} <span class="text-muted-foreground">{{ $t('ui.optional') }}</span></FieldLabel><Textarea dir="auto" id="project-description" v-model="description" /></Field>
            <FieldError v-if="createError">{{ $t(createError, $t('errors.generic')) }}</FieldError>
            <Button type="submit" :disabled="busy">{{ $t('ui.createProject') }}</Button>
          </form>
        </DialogContent>
        </Dialog>
      </div>
    </div>
    <div v-if="user && workspace" class="dashboard-overview mb-4">
      <WorkspaceTaskPreview :workspace-id="wid" :user-id="user.id" />
      <WorkspaceActivity :workspace-id="wid" :user-id="user.id" />
    </div>
    <Card as="section" class="dashboard-panel" aria-labelledby="project-directory-heading">
      <CardHeader class="dashboard-panel-heading">
        <div class="min-w-0">
          <h2 id="project-directory-heading" class="panel-title">{{ $t('ui.projects') }}</h2>
          <i18n-t scope="global" keypath="ui.projectsIn" tag="p" class="panel-description">
            <template #workspace><bdi>{{ workspace?.name || $t('ui.yourWorkspace') }}</bdi></template>
          </i18n-t>
        </div>
      </CardHeader>
      <div v-if="loading" role="status" class="space-y-3 px-4 pb-4 sm:px-5">
        <span class="sr-only">{{ $t('ui.loadingProjects') }}</span>
        <Skeleton v-for="row in 3" :key="row" class="h-11 w-full animate-none" aria-hidden="true" />
      </div>
      <div v-else-if="error" class="px-4 pb-4 sm:px-5"><LoadFailure :error="error" @retry="attempt++" /></div>
      <div v-else-if="!projects.length" class="px-4 pb-4 sm:px-5">
        <EmptyState :title="$t('ui.noProjectsYet')" :description="$t(canCreate ? 'ui.createAProjectToStartOrganizingWork' : 'ui.acceptAProjectInvitationToSeeItHere')"><template #icon><FolderKanban /></template></EmptyState>
      </div>
      <ul v-else class="divide-y border-t">
        <li v-for="project in projects" :key="project.id">
          <Item as-child class="dashboard-row">
            <NuxtLink :to="projectPath(wid, project.id)">
              <FolderKanban :size="18" class="shrink-0 text-muted-foreground" aria-hidden="true" />
              <div class="min-w-0 flex-1">
                <span class="block font-medium [overflow-wrap:anywhere]"><bdi>{{ project.name }}</bdi></span>
                <span v-if="project.description" class="block text-xs text-muted-foreground [overflow-wrap:anywhere]"><bdi>{{ project.description }}</bdi></span>
              </div>
              <Badge v-if="project.archived" variant="secondary" class="whitespace-normal">{{ $t('ui.archived') }}</Badge>
            </NuxtLink>
          </Item>
        </li>
      </ul>
    </Card>
  </div>
</template>
