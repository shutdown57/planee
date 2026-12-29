<script setup lang="ts">
import { CircleHelp, Bell, CheckSquare, ChevronsUpDown, FolderKanban, ListTodo, MessageSquare, PanelsTopLeft, Plus, Search, Settings2 } from '@lucide/vue'
import { Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarGroupContent, SidebarGroupLabel, SidebarHeader, SidebarInset, SidebarMenu, SidebarMenuButton, SidebarMenuItem, SidebarProvider, SidebarTrigger } from '~/components/ui/sidebar'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { Separator } from '~/components/ui/separator'
import { Button } from '~/components/ui/button'
import { Badge } from '~/components/ui/badge'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Input } from '~/components/ui/input'
import { projectPath, type Project, type Task } from '~/lib/types'

const { t, localeProperties, n } = useI18n()
const route = useRoute()
const { workspace, workspaces, user, unread, projectVersion } = usePlanee()
const projects = ref<Project[]>([])
const searchOpen = ref(false)
const creatingWorkspace = ref(false)
const query = ref('')
const results = ref<Task[]>([])
const searchError = ref('')
const searchBusy = ref(false)
const sidebarLinks = computed(() => {
  const base = workspace.value ? '/w/' + workspace.value.id : '/'
  return [
    { href: base, label: t('ui.projects'), icon: FolderKanban },
    ...(workspace.value ? [{ href: base + '/my-tasks', label: t('ui.myTasks'), icon: CheckSquare }] : []),
    { href: '/my-tasks', label: t('ui.allMyTasks'), icon: ListTodo },
    ...(workspace.value?.role ? [{ href: base + '/messages', label: t('ui.messages'), icon: MessageSquare }] : []),
  ]
})
const activeProject = computed(() => projects.value.find(item => item.id === route.params.project))
const currentSection = computed(() => activeProject.value?.name || (route.path === '/inbox' ? t('ui.notifications')
  : route.path === '/settings' ? t('account.settings') : route.path === '/users' ? t('users.title')
    : route.path === '/system' ? t('system.title')
    : route.path.endsWith('/people') ? t('ui.workspaceSettings') : sidebarLinks.value.find(link => link.href === route.path)?.label || t('ui.projects')))

watch([() => workspace.value?.id, () => user.value?.id, projectVersion], async ([wid, userId], [previousWid, previousUserId], onCleanup) => {
  const abort = new AbortController()
  onCleanup(() => abort.abort())
  if (wid !== previousWid || userId !== previousUserId) projects.value = []
  if (!wid || !userId) return
  try {
    const items = await api<Project[]>(`/workspaces/${wid}/projects`, { signal: abort.signal })
    if (!abort.signal.aborted) projects.value = items
  } catch { if (!abort.signal.aborted) projects.value = [] }
}, { immediate: true })

watch([query, searchOpen, () => workspace.value?.id], ([term, open, wid], _, onCleanup) => {
  results.value = []
  searchBusy.value = false
  searchError.value = ''
  if (!term.trim() || !open || !wid) return
  const abort = new AbortController()
  searchBusy.value = true
  const timer = setTimeout(async () => {
    try {
      const matches = await api<Task[]>(`/workspaces/${wid}/search?q=${encodeURIComponent(term.trim())}`, { signal: abort.signal })
      if (!abort.signal.aborted) results.value = matches
    }
    catch (e) { if (!abort.signal.aborted) searchError.value = errorKey(e) }
    finally { if (!abort.signal.aborted) searchBusy.value = false }
  }, 180)
  onCleanup(() => { clearTimeout(timer); abort.abort() })
})

function keyboard(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k' && workspace.value) {
    event.preventDefault()
    searchOpen.value = true
  }
}

onMounted(() => window.addEventListener('keydown', keyboard))
onBeforeUnmount(() => window.removeEventListener('keydown', keyboard))

</script>

<template>
  <SidebarProvider v-if="user" class="workspace-canvas">
    <a href="#main-content" class="sr-only focus:not-sr-only focus:absolute focus:start-4 focus:top-3 focus:z-30 focus:rounded-lg focus:bg-card focus:p-3">{{ $t('help.skip') }}</a>
    <SidebarCloseOnNavigation />
    <NewWorkspaceDialog v-model:open="creatingWorkspace" />
    <Sidebar :side="localeProperties.dir === 'rtl' ? 'right' : 'left'" collapsible="offcanvas">
      <SidebarHeader class="gap-4 border-b border-sidebar-border px-4 pb-4 pt-5">
        <NuxtLink to="/" class="brand flex items-center gap-2.5 px-1">
          <span class="brand-mark"><PanelsTopLeft :size="18" aria-hidden="true" /></span> Planee
        </NuxtLink>
        <DropdownMenu v-if="workspaces.length" :modal="false">
          <DropdownMenuTrigger as-child>
            <Button variant="outline" class="min-h-11 w-full justify-between font-medium"><span class="truncate"><bdi>{{ workspace?.name ?? $t('ui.selectWorkspace') }}</bdi></span><ChevronsUpDown :size="14" aria-hidden="true" /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            <DropdownMenuItem v-for="item in workspaces" :key="item.id" as-child><NuxtLink :to="'/w/' + item.id" :aria-current="item.id === workspace?.id ? 'true' : undefined"><bdi>{{ item.name }}</bdi></NuxtLink></DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem @select="creatingWorkspace = true"><Plus aria-hidden="true" /> {{ $t('ui.newWorkspace') }}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarHeader>
      <SidebarContent class="px-2 pt-2">
        <nav :aria-label="$t('ui.workspaceNavigation')">
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="link in sidebarLinks" :key="link.href">
                <SidebarMenuButton as-child :is-active="route.path === link.href"><NuxtLink :to="link.href" :aria-current="route.path === link.href ? 'page' : undefined"><component :is="link.icon" aria-hidden="true" /><span>{{ link.label }}</span></NuxtLink></SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-if="projects.some(p => !p.archived)">
          <SidebarGroupLabel>{{ $t('ui.activeProjects') }}</SidebarGroupLabel>
          <SidebarGroupContent><SidebarMenu>
            <SidebarMenuItem v-for="item in projects.filter(p => !p.archived)" :key="item.id">
              <SidebarMenuButton as-child :is-active="route.params.project === item.id">
                <NuxtLink :to="projectPath(item.workspace_id, item.id)" :aria-current="route.params.project === item.id ? 'page' : undefined"><FolderKanban aria-hidden="true" /><span><bdi>{{ item.name }}</bdi></span></NuxtLink>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu></SidebarGroupContent>
        </SidebarGroup>
        </nav>
      </SidebarContent>
      <SidebarFooter class="px-4 pb-4">
        <SidebarMenu v-if="workspace">
          <SidebarMenuItem>
            <SidebarMenuButton as-child :is-active="route.path === '/w/' + workspace.id + '/people'">
              <NuxtLink :to="'/w/' + workspace.id + '/people'" :aria-current="route.path === '/w/' + workspace.id + '/people' ? 'page' : undefined"><Settings2 aria-hidden="true" /><span>{{ $t('ui.workspaceSettings') }}</span></NuxtLink>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
        <Separator />
        <SidebarAccountMenu :user="user" />
      </SidebarFooter>
    </Sidebar>
    <SidebarInset class="min-w-0 bg-transparent">
      <header class="topbar frosted-chrome">
        <LanguageSwitcher class="topbar-icon order-last" />
        <SidebarTrigger :aria-label="$t('ui.toggleNavigation')" />
        <span class="topbar-title"><bdi>{{ currentSection }}</bdi></span>
        <Button v-if="workspace" variant="ghost" size="sm" class="topbar-icon" :title="$t('ui.searchCtrlK')" @click="searchOpen = true"><Search :size="16" aria-hidden="true" /><span class="sr-only sm:not-sr-only">{{ $t('ui.search') }}</span></Button>
        <Button as-child variant="ghost" size="sm" class="topbar-icon">
          <NuxtLink to="/help"><CircleHelp :size="16" aria-hidden="true" /><span class="topbar-help-label">{{ $t('help.help') }}</span></NuxtLink>
        </Button>
        <Button as-child variant="ghost" size="sm" class="topbar-icon" :aria-label="unread ? $t('ui.unreadNotifications', { count: n(unread, 'count') }) : $t('ui.notifications')">
          <NuxtLink to="/inbox" :aria-current="route.path === '/inbox' ? 'page' : undefined"><Bell :size="17" aria-hidden="true" /><Badge v-if="unread" variant="secondary" aria-hidden="true" class="min-w-5 justify-center px-1 tabular-nums">{{ n(unread, 'count') }}</Badge></NuxtLink>
        </Button>
      </header>
      <main id="main-content" tabindex="-1" class="min-w-0 flex-1"><slot /></main>
    </SidebarInset>

    <Dialog v-model:open="searchOpen">
      <DialogContent class="sm:max-w-lg" instant>
        <DialogHeader><DialogTitle>{{ $t('ui.searchTasks') }}</DialogTitle><DialogDescription><i18n-t scope="global" keypath="ui.searchIn"><template #workspace><bdi>{{ workspace?.name }}</bdi></template></i18n-t></DialogDescription></DialogHeader>
        <Input dir="auto" v-model="query" type="search" :aria-label="$t('ui.searchByTitleOrDescription')" :placeholder="$t('ui.searchByTitleOrDescription')" autofocus />
        <p v-if="searchBusy" class="text-sm text-muted-foreground" role="status">{{ $t('ui.searching') }}</p>
        <FeedbackAlert v-else-if="searchError">{{ $t(searchError, $t('errors.generic')) }}</FeedbackAlert>
        <p v-else-if="query.trim() && !results.length" class="text-sm text-muted-foreground">{{ $t('ui.noSearchResults') }}</p>
        <ul v-else class="max-h-72 overflow-auto space-y-1">
          <li v-for="task in results" :key="task.id"><NuxtLink class="block rounded-lg p-2 hover:bg-muted focus-visible:bg-muted" :to="projectPath(workspace!.id, task.project_id) + '?task=' + task.id" @click="searchOpen = false"><span class="block text-sm font-medium"><bdi>{{ task.title }}</bdi></span><span class="text-xs text-muted-foreground">{{ task.project_name }}</span></NuxtLink></li>
        </ul>
        <ContextHelp topic="find-work" section="search" @click="searchOpen = false" />
      </DialogContent>
    </Dialog>
  </SidebarProvider>
</template>
