<script setup lang="ts">
import { Field, FieldLabel, FieldError } from '~/components/ui/field'
import { Card, CardContent } from '~/components/ui/card'
import { Checkbox } from '~/components/ui/checkbox'
import { Item } from '~/components/ui/item'
import { Label } from '~/components/ui/label'
import { Skeleton } from '~/components/ui/skeleton'
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Avatar, AvatarFallback } from '~/components/ui/avatar'
import { ChevronDown, MailPlus } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '~/components/ui/dialog'
import { Input } from '~/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'
import { Badge } from '~/components/ui/badge'
import { projectAgentGrants, type ProjectAgentGrant, type Person, type Invitation, type InvitationResult } from '~/lib/types'

const { timestampLabel } = usePlaneeFormats()
const { t, te } = useI18n()
function roleText(role: string) {
  const key = 'role.' + role
  return t(te(key) ? key : 'role.unknown')
}
function auditText(action: string) {
  const key = 'audit.' + action.replaceAll('.', '_')
  return t(te(key) ? key : 'audit.update')
}
const props = defineProps<{ base: string; scope: 'workspace' | 'project'; role: string | null; revision?: number }>()
const emit = defineEmits<{ changed: [] }>()
const { user, notifications, loadWorkspaces } = usePlanee()
const platformWorkspaceAccess = computed(() => props.scope === 'workspace' && user.value?.platform_admin)
const canInvite = computed(() => props.scope === 'project' ? props.role === 'manager' : platformWorkspaceAccess.value || props.role === 'owner' || props.role === 'admin')
const canRole = computed(() => props.scope === 'project' ? props.role === 'manager' : platformWorkspaceAccess.value || props.role === 'owner')
const people = ref<Person[]>([])
const availableAgents = ref<Pick<Person, 'id' | 'name'>[]>([])
const selectedAgent = ref('')
const agentRole = ref('contributor')
const grantPerson = ref<Person>()
const grantsOpen = ref(false)
const selectedGrants = ref<ProjectAgentGrant[]>([])
const grantOptions = computed(() => grantPerson.value?.role === 'manager' ? projectAgentGrants : ['tasks', 'chat'] as const)
function editGrants(person: Person) {
  grantPerson.value = person
  selectedGrants.value = grantOptions.value.filter(grant => person.agent_grants?.includes(grant))
  grantsOpen.value = true
}
function toggleGrant(grant: ProjectAgentGrant, checked: unknown) {
  selectedGrants.value = selectedGrants.value.filter(value => value !== grant)
  if (checked === true) selectedGrants.value.push(grant)
}
async function saveGrants() {
  const person = grantPerson.value
  if (!person || busy.value) return
  grantsOpen.value = false
  await run(() => api(props.base + '/agents/' + person.id + '/grants', { method: 'PUT', body: { grants: selectedGrants.value } }))
}
const invites = ref<Invitation[]>([])
const audit = ref<{ id: number; actor_name?: string; action: string; subject: string; created_at: string }[]>([])
const showAudit = ref(false)
const historyId = useId()
const recoverable = ref<string[]>([])
const open = ref(false)
const busy = ref(false)
const hasWorkspaceOwner = computed(() => people.value.some(person => person.role === 'owner'))
const loading = ref(true)
const email = ref('')
const inviteRole = ref('contributor')
const error = ref('')
const message = ref('')
const inviteLink = ref('')
const copied = ref(false)
const recoveryProject = ref('')
const confirm = ref<{ title: string; description: string; run: () => Promise<void> }>()
const confirmationOpen = ref(false)
const heading = useTemplateRef('membershipHeading')
let confirmationTrigger: HTMLElement | null = null

function restoreConfirmationFocus(event: Event) {
  event.preventDefault()
  const target = confirmationTrigger?.isConnected ? confirmationTrigger : heading.value
  target?.focus({ preventScroll: true })
}

async function load(background = false) {
  if (!background) loading.value = true
  try {
    people.value = await api<Person[]>(props.base + '/people')
    if (props.scope === 'project' && canRole.value) {
      availableAgents.value = await api<Pick<Person, 'id' | 'name'>[]>(props.base + '/agents')
      if (!availableAgents.value.some(agent => agent.id === selectedAgent.value)) selectedAgent.value = ''
    }
    if (canInvite.value) invites.value = await api<Invitation[]>(props.base + '/invites')
    recoverable.value = props.scope === 'workspace' && props.role === 'owner' ? await api<string[]>(props.base + '/recovery') : []
    if (showAudit.value) await loadAudit(true)
  } catch (e) { error.value = errorKey(e) }
  finally { loading.value = false }
}
onMounted(() => { void load() })
watch(() => props.base, () => { showAudit.value = false; grantsOpen.value = false; void load() })
watch(() => props.revision, () => { if (!busy.value) void load(true) })
watch(() => notifications.value[0], item => {
  if (item?.kind !== 'invitation_accepted') return
  const namespace = '/workspaces/' + item.workspace_id + (item.project_id ? '/projects/' + item.project_id : '')
  if (namespace === props.base) void load()
})

async function run(action: () => Promise<void>) {
  error.value = ''
  message.value = ''
  inviteLink.value = ''
  busy.value = true
  try { await action(); await load(); emit('changed') }
  catch (e) { error.value = errorKey(e) }
  finally { busy.value = false }
}
function grantAgent() {
  if (!selectedAgent.value) return
  return run(() => api(props.base + '/agents/' + selectedAgent.value, {
    method: 'POST', body: { role: agentRole.value },
  }))
}
function report(result: InvitationResult) {
  inviteLink.value = result.invitation_link || ''
  copied.value = false
  message.value = result.email_sent ? 'ui.invitationSent' : result.invitation_link
    ? 'ui.invitationCreated' : 'ui.invitationDeliveryFailed'
}
async function copyInvite() {
  try { await navigator.clipboard.writeText(inviteLink.value); copied.value = true }
  catch { copied.value = false }
}
async function invite() {
  await run(async () => {
    const path = recoveryProject.value ? '/recovery/' + recoveryProject.value : '/invites'
    const result = await api<InvitationResult>(props.base + path, { method: 'POST', body: { email: email.value, role: inviteRole.value } })
    report(result)
    email.value = ''
    recoveryProject.value = ''
    open.value = false
  })
}
function changeRole(person: Person, value: unknown) {
  if (typeof value !== 'string' || value === person.role) return
  return run(() => api(props.base + '/people/' + person.id, { method: 'PUT', body: { role: value } }))
}
function confirmAction(title: string, description: string, action: () => Promise<void>) {
  confirmationTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : null
  confirm.value = { title, description, run: action }
  confirmationOpen.value = true
}
async function applyConfirmed() {
  const action = confirm.value?.run
  if (!action) return
  confirmationOpen.value = false
  const trigger = confirmationTrigger
  await run(action)
  await nextTick()
  if (trigger && !trigger.isConnected && document.activeElement === document.body) {
    heading.value?.focus({ preventScroll: true })
  }
}
async function loadAudit(force = false) {
  if (showAudit.value && !force) { showAudit.value = false; return }
  try {
    audit.value = await api(props.base + '/audit')
    showAudit.value = true
  } catch (e) { error.value = errorKey(e) }
}
function transferOwnership(person: Person) {
  const description = roleChangeDescription(person.name)
  confirmAction(t('ui.transferOwnershipConfirm'), description, async () => {
    await api(props.base + '/transfer', { method: 'POST', body: { user_id: person.id } })
    await loadWorkspaces()
  })
}
function roleChangeDescription(name: string) {
  return props.role === 'owner'
    ? t('ui.transferFromSelf', { name: isolate(name) })
    : t('ui.transferFromOther', { name: isolate(name) })
}
function canRemove(person: Person) {
  return canInvite.value && person.id !== user.value?.id && person.role !== 'owner'
    && (props.scope === 'project' || person.role !== 'admin' || canRole.value)
}
</script>

<template>
  <section class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h2 ref="membershipHeading" tabindex="-1" class="text-base font-semibold">{{ $t('ui.people') }}</h2>
      <Dialog v-if="canInvite" v-model:open="open">
        <DialogTrigger as-child><Button size="sm" @click="recoveryProject = ''; inviteRole = 'contributor'; error = ''"><MailPlus :size="16" aria-hidden="true" /> {{ $t('ui.invitePeople') }}</Button></DialogTrigger>
        <DialogContent>
          <DialogHeader><DialogTitle>{{ recoveryProject ? $t('ui.inviteARecoveryManager') : scope === 'project' ? $t('ui.inviteProject') : $t('ui.inviteWorkspace') }}</DialogTitle><DialogDescription>{{ scope === 'project' || recoveryProject ? $t('ui.onlyExistingWorkspaceMembersCanAcceptAProjectInvitation') : $t('ui.sendAnInvitationToThisWorkspace') }}</DialogDescription></DialogHeader>
          <form class="space-y-4" @submit.prevent="invite">
            <Field class="gap-2"><FieldLabel for="invite-email">{{ $t('ui.email') }}</FieldLabel><Input dir="ltr" id="invite-email" v-model="email" type="email" required /></Field>
            <Field v-if="scope === 'project'" class="gap-2"><FieldLabel for="invite-role">{{ $t('ui.projectRole') }}</FieldLabel>
              <Select v-model="inviteRole"><SelectTrigger id="invite-role"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="contributor">{{ $t('ui.contributor') }}</SelectItem><SelectItem value="manager">{{ $t('ui.manager') }}</SelectItem></SelectContent></Select>
            </Field>
            <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
            <Button type="submit" :disabled="busy">{{ $t('ui.sendInvitation') }}</Button>
          </form>
        </DialogContent>
      </Dialog>
    </header>
    <FeedbackAlert v-if="error && !open">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <Button v-if="error && !open && !people.length && !loading" type="button" variant="outline" size="sm" @click="error = ''; load()">{{ $t('ui.tryAgain') }}</Button>
    <p v-if="message" class="text-sm text-muted-foreground" role="status">{{ $t(message) }}</p>
    <Card v-if="inviteLink" class="gap-2 p-4">
      <Field class="gap-2">
        <FieldLabel for="invitation-link">{{ $t('ui.invitationLink') }}</FieldLabel>
        <Input id="invitation-link" :model-value="inviteLink" dir="ltr" autocomplete="off" spellcheck="false" readonly />
      </Field>
      <Button size="sm" variant="outline" class="self-start" @click="copyInvite">{{ $t(copied ? 'agents.copied' : 'ui.copyLink') }}</Button>
    </Card>
    <Card v-if="loading" class="gap-3 p-4 shadow-none" role="status">
      <span class="text-sm text-muted-foreground">{{ $t('ui.loadingPeople') }}</span>
      <Skeleton v-for="row in 3" :key="row" class="h-10 w-full motion-reduce:animate-none" aria-hidden="true" />
    </Card>
    <EmptyState v-else-if="!error && !people.length" :title="$t('ui.noneYet')" />
    <Card as="ul" v-else-if="people.length" class="divide-y block gap-0 py-0 shadow-none">
      <Item v-for="person in people" :key="person.id" as="li" class="flex-wrap rounded-none">
        <div class="flex min-w-0 flex-[1_1_13rem] items-center gap-3">
          <Avatar class="size-9 shrink-0" aria-hidden="true"><AvatarFallback class="bg-accent text-xs font-semibold text-accent-foreground">{{ person.name.slice(0, 2).toUpperCase() }}</AvatarFallback></Avatar>
          <div class="min-w-0 [overflow-wrap:anywhere]">
            <p class="text-sm font-medium"><bdi>{{ person.name }}</bdi></p>
            <p class="mt-0.5 text-xs text-muted-foreground"><bdi>{{ person.kind === 'agent' ? $t('agents.account') : person.email }}</bdi></p>
          </div>
        </div>
        <Select v-if="canRole && person.role !== 'owner' && (scope === 'project' || person.kind !== 'agent')" :model-value="person.role" :disabled="busy" @update:model-value="changeRole(person, $event)">
          <SelectTrigger :aria-label="$t('ui.personRole', { name: isolate(person.name) })" class="max-w-full min-w-28"><SelectValue /></SelectTrigger>
          <SelectContent v-if="scope === 'workspace'"><SelectItem value="admin">{{ $t('ui.admin') }}</SelectItem><SelectItem value="member">{{ $t('ui.member') }}</SelectItem></SelectContent>
          <SelectContent v-else><SelectItem value="manager">{{ $t('ui.manager') }}</SelectItem><SelectItem value="contributor">{{ $t('ui.contributor') }}</SelectItem></SelectContent>
        </Select>
        <Badge v-else variant="secondary">{{ roleText(person.role) }}</Badge>
        <Button v-if="scope === 'project' && canRole && person.kind === 'agent'" variant="outline" size="sm" :disabled="busy" :aria-label="$t('agents.grantsFor', { name: isolate(person.name) })" @click="editGrants(person)">{{ $t('agents.grants') }}</Button>
        <Button v-if="canRemove(person)" variant="ghost" size="sm" :disabled="busy" @click="confirmAction($t('ui.removePerson', { name: isolate(person.name) }), $t(scope === 'project' ? 'ui.removeProjectAccess' : 'ui.removeWorkspaceAccess'), () => api(base + '/people/' + person.id, { method: 'DELETE' }))">{{ $t('ui.remove') }}</Button>
        <Button v-if="scope === 'workspace' && canRole && hasWorkspaceOwner && person.role !== 'owner' && person.kind !== 'agent' && person.id !== user?.id" variant="ghost" size="sm" :disabled="busy" @click="transferOwnership(person)">{{ $t('ui.transferOwnershipConfirm') }}</Button>
      </Item>
    </Card>
    <Dialog v-model:open="grantsOpen">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{{ $t('agents.grantsFor', { name: isolate(grantPerson?.name || '') }) }}</DialogTitle>
          <DialogDescription>{{ $t('agents.grantsDescription') }}</DialogDescription>
        </DialogHeader>
        <form class="space-y-3" @submit.prevent="saveGrants">
          <div v-for="grant in grantOptions" :key="grant" class="flex min-h-11 items-center gap-3 rounded-md border px-3">
            <Checkbox :id="'agent-grant-' + grant" :model-value="selectedGrants.includes(grant)" @update:model-value="toggleGrant(grant, $event)" />
            <Label :for="'agent-grant-' + grant" class="min-h-11 flex-1 cursor-pointer">{{ $t('agents.projectGrants.' + grant) }}</Label>
          </div>
          <Button type="submit" :disabled="busy">{{ $t('ui.saveSettings') }}</Button>
        </form>
      </DialogContent>
    </Dialog>
    <Card v-if="availableAgents.length" class="gap-0 py-0 shadow-none">
      <CardContent class="p-4">
        <form class="flex flex-wrap items-end gap-3" @submit.prevent="grantAgent">
          <Field class="min-w-0 flex-[1_1_12rem] gap-2">
            <FieldLabel for="project-agent">{{ $t('agents.account') }}</FieldLabel>
            <Select v-model="selectedAgent">
              <SelectTrigger id="project-agent" class="w-full"><SelectValue :placeholder="$t('agents.choose')" /></SelectTrigger>
              <SelectContent><SelectItem v-for="agent in availableAgents" :key="agent.id" :value="agent.id"><bdi>{{ agent.name }}</bdi></SelectItem></SelectContent>
            </Select>
          </Field>
          <Field class="w-auto min-w-0 flex-[0_1_10rem] gap-2">
            <FieldLabel for="project-agent-role">{{ $t('ui.projectRole') }}</FieldLabel>
            <Select v-model="agentRole">
              <SelectTrigger id="project-agent-role"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value="contributor">{{ $t('ui.contributor') }}</SelectItem><SelectItem value="manager">{{ $t('ui.manager') }}</SelectItem></SelectContent>
            </Select>
          </Field>
          <Button type="submit" :disabled="busy || !selectedAgent" size="sm" variant="outline">{{ $t('agents.grant') }}</Button>
        </form>
      </CardContent>
    </Card>
    <section v-if="canInvite && invites.length" class="space-y-2">
      <h3 class="text-sm font-semibold">{{ $t('ui.pendingInvitations') }}</h3>
      <Card as="ul" class="divide-y block gap-0 py-0 shadow-none">
        <li v-for="invite in invites" :key="invite.id" class="flex flex-wrap items-center gap-2 p-3">
          <div class="min-w-0 flex-[1_1_12rem] [overflow-wrap:anywhere]">
            <p class="text-sm"><bdi>{{ invite.email }}</bdi></p>
            <p class="mt-0.5 flex flex-wrap gap-x-2 gap-y-1 text-xs text-muted-foreground">
              <span>{{ roleText(invite.role) }}</span>
              <time :datetime="invite.expires_at">{{ timestampLabel(invite.expires_at) }}</time>
            </p>
          </div>
          <Button variant="outline" size="sm" :disabled="busy" @click="run(async () => report(await api<InvitationResult>(base + '/invites/' + invite.id + '/resend', { method: 'POST' })))">{{ $t('ui.resend') }}</Button>
          <Button variant="ghost" size="sm" :disabled="busy" @click="confirmAction($t('ui.revokeInvitation'), $t('ui.revokeFor', { email: isolate(invite.email) }), () => api(base + '/invites/' + invite.id, { method: 'DELETE' }))">{{ $t('ui.revoke') }}</Button>
        </li>
      </Card>
    </section>
    <section v-if="recoverable.length" class="space-y-2">
      <h3 class="text-sm font-semibold">{{ $t('ui.projectsWithoutAManager') }}</h3>
      <Card as="ul" class="divide-y block gap-0 py-0 shadow-none"><li v-for="id in recoverable" :key="id" class="flex flex-wrap items-center justify-between gap-2 p-3"><code class="text-xs">{{ id }}</code><Button variant="outline" size="sm" @click="recoveryProject = id; error = ''; open = true">{{ $t('ui.inviteManager') }}</Button></li></Card>
    </section>
    <div v-if="canInvite">
      <Button variant="outline" size="sm" :aria-expanded="showAudit" :aria-controls="showAudit ? historyId : undefined" @click="loadAudit()">
        {{ showAudit ? $t('ui.hideAccessHistory') : $t('ui.accessHistory') }}
        <ChevronDown aria-hidden="true" class="history-chevron" :data-expanded="showAudit" />
      </Button>
      <Card as="ul" v-if="showAudit" :id="historyId" class="mt-2 divide-y block gap-0 py-0 shadow-none">
        <li v-for="item in audit" :key="item.id" class="flex flex-wrap justify-between gap-2 px-3 py-2 text-sm"><span class="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1 break-words"><span class="font-medium">{{ auditText(item.action) }}</span><bdi class="min-w-0">{{ item.subject }}</bdi><bdi v-if="item.actor_name" class="min-w-0 text-muted-foreground">{{ item.actor_name }}</bdi></span><span class="text-xs text-muted-foreground">{{ timestampLabel(item.created_at) }}</span></li>
        <li v-if="!audit.length" class="p-3 text-sm text-muted-foreground">{{ $t('ui.noAccessChangesYet') }}</li>
      </Card>
    </div>
    <AlertDialog v-model:open="confirmationOpen">
      <AlertDialogContent @close-auto-focus="restoreConfirmationFocus">
        <AlertDialogHeader><AlertDialogTitle>{{ confirm?.title }}</AlertDialogTitle><AlertDialogDescription>{{ confirm?.description }}</AlertDialogDescription></AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('ui.cancel') }}</AlertDialogCancel>
          <AlertDialogAction @click="applyConfirmed">{{ $t('ui.confirm') }}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </section>
</template>

<style scoped>
.history-chevron { transition: transform var(--motion-disclosure) var(--motion-ease-out); }
.history-chevron[data-expanded="true"] { transform: rotate(180deg); }
@media (prefers-reduced-motion: reduce) {
  .history-chevron { transition: none; }
}
</style>
