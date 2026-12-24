<script setup lang="ts">
import { Field, FieldLabel, FieldError } from '~/components/ui/field'
import { ArrowUpRight, FolderKanban, Plus } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Card, CardContent } from '~/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '~/components/ui/dialog'
import { Input } from '~/components/ui/input'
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

watch([wid, attempt], async ([id], _, onCleanup) => {
  const abort = new AbortController()
  onCleanup(() => abort.abort())
  loading.value = true
  error.value = ''
  try { projects.value = await api<Project[]>(`/workspaces/${id}/projects`, { signal: abort.signal }) }
  catch (e) { if (!abort.signal.aborted) error.value = errorKey(e) }
  finally { if (!abort.signal.aborted) loading.value = false }
}, { immediate: true })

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
  <div class="page-content">
    <div class="page-heading">
      <div><h1 class="page-title">{{ $t('ui.projects') }}</h1><p class="page-subtitle"><i18n-t scope="global" keypath="ui.projectsIn"><template #workspace><bdi>{{ workspace?.name || $t('ui.yourWorkspace') }}</bdi></template></i18n-t></p></div>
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
    <WorkspaceActivity v-if="user" :workspace-id="wid" :user-id="user.id" />
    <p v-if="loading" role="status" class="loading-panel">{{ $t('ui.loadingProjects') }}</p>
    <LoadFailure v-else-if="error" :error="error" @retry="attempt++" />
    <EmptyState v-else-if="!projects.length" :title="$t('ui.noProjectsYet')" :description="$t(canCreate ? 'ui.createAProjectToStartOrganizingWork' : 'ui.acceptAProjectInvitationToSeeItHere')"><template #icon><FolderKanban /></template></EmptyState>
    <div v-else class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      <NuxtLink v-for="project in projects" :key="project.id" :to="projectPath(wid, project.id)" class="group block rounded-xl">
        <Card class="h-full py-0 transition-colors group-hover:border-primary/50">
          <CardContent class="p-5">
            <div class="mb-4 flex items-center justify-between text-muted-foreground"><span class="feature-icon"><FolderKanban :size="19" aria-hidden="true" /></span><ArrowUpRight class="rtl:-scale-x-100" :size="17" aria-hidden="true" /></div>
            <h2 class="font-semibold"><bdi>{{ project.name }}</bdi></h2>
            <p v-if="project.description" class="mt-1 line-clamp-2 text-sm text-muted-foreground"><bdi>{{ project.description }}</bdi></p>
            <p v-if="project.archived" class="mt-2 text-xs text-muted-foreground">{{ $t('ui.archived') }}</p>
          </CardContent>
        </Card>
      </NuxtLink>
    </div>
  </div>
</template>
