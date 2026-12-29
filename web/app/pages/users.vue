<script setup lang="ts">
import { ChevronDown, Ellipsis, MailPlus } from '@lucide/vue'
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Avatar, AvatarFallback } from '~/components/ui/avatar'
import { Badge } from '~/components/ui/badge'
import { Button } from '~/components/ui/button'
import { Card } from '~/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { Item } from '~/components/ui/item'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'
import { Skeleton } from '~/components/ui/skeleton'
import type { Account, AccountPage, InvitationResult, PlatformEvent } from '~/lib/types'

type Action = 'reset' | 'signOut' | 'suspend' | 'reactivate'

const filters = ['all', 'active', 'suspended', 'admin'] as const
const { user, workspaces, workspace, loadSession, loadWorkspaces } = usePlanee()
const { taskTimestampLabel } = usePlaneeFormats()
const { locale } = useI18n()
const query = ref('')
const filter = ref<typeof filters[number]>('all')
const accounts = ref<Account[]>([])
const next = ref('')
const loading = ref(true)
const loadingMore = ref(false)
const error = ref('')
const busy = ref(false)
const notice = ref<{ id: string; text: string; failed?: boolean }>()
const pending = ref<{ account: Account; action: Action }>()
const confirming = ref(false)
const link = ref<{ title: string; description: string; value: string }>()
const linkOpen = ref(false)
const copied = ref(false)
const history = ref<PlatformEvent[]>()
const historyId = useId()
const inviting = ref(false)
const email = ref('')
const newWorkspace = 'new'
const inviteWorkspace = ref('')
const workspaceName = ref('')
const inviteError = ref('')
const invited = ref('')
const heading = useTemplateRef<HTMLHeadingElement>('heading')
const allowed = computed(() => user.value?.platform_admin)
const listFormat = computed(() => new Intl.ListFormat(locale.value, { type: 'unit' }))

function fail(cause: unknown) {
  // The host can revoke Platform Admin at any time. Reload the session so the menu and page follow.
  if (cause instanceof RequestError && cause.code === 'forbidden') void loadSession()
  return errorKey(cause)
}

function fetchPage(after = '', signal?: AbortSignal) {
  return api<AccountPage>('/admin/users?' + new URLSearchParams({ q: query.value.trim(), filter: filter.value, after }), { signal })
}

let request: AbortController | undefined
async function load() {
  request?.abort()
  const current = request = new AbortController()
  loading.value = true
  error.value = ''
  try {
    const page = await fetchPage('', current.signal)
    if (current.signal.aborted) return
    accounts.value = page.items
    next.value = page.next_after
  } catch (cause) {
    if (current.signal.aborted) return
    accounts.value = []
    next.value = ''
    error.value = fail(cause)
  }
  loading.value = false
}

async function loadMore() {
  const current = request
  loadingMore.value = true
  error.value = ''
  try {
    const page = await fetchPage(next.value, current?.signal)
    if (current?.signal.aborted) return
    accounts.value.push(...page.items)
    next.value = page.next_after
  } catch (cause) {
    if (!current?.signal.aborted) error.value = fail(cause)
  } finally { loadingMore.value = false }
}

let timer: ReturnType<typeof setTimeout> | undefined
watch(query, () => {
  clearTimeout(timer)
  timer = setTimeout(load, 200)
})
watch([allowed, filter], () => { if (allowed.value) void load() }, { immediate: true })
onMounted(() => heading.value?.focus({ preventScroll: true }))
onBeforeUnmount(() => { clearTimeout(timer); request?.abort() })

function ask(account: Account, action: Action) {
  pending.value = { account, action }
  confirming.value = true
}

function restoreFocus(event: Event) {
  event.preventDefault()
  const trigger = pending.value && document.getElementById('user-actions-' + pending.value.account.id)
  ;(trigger ?? heading.value)?.focus({ preventScroll: true })
}

function showLink(title: string, description: string, value: string) {
  copied.value = false
  link.value = { title, description, value }
  linkOpen.value = true
}

async function applyAction() {
  if (!pending.value || busy.value) return
  const { account, action } = pending.value
  const path = '/admin/users/' + account.id
  confirming.value = false
  busy.value = true
  notice.value = undefined
  try {
    if (action === 'reset') {
      const result = await api<{ email_sent: boolean; reset_link?: string }>(path + '/password-reset', { method: 'POST' })
      if (result.reset_link) showLink('users.resetLink', 'users.resetLinkDescription', result.reset_link)
      else notice.value = { id: account.id, text: result.email_sent ? 'users.resetSent' : 'users.resetFailed', failed: !result.email_sent }
    } else if (action === 'signOut') {
      await api(path + '/sign-out', { method: 'POST' })
      notice.value = { id: account.id, text: 'users.signedOut' }
    } else {
      await api(path + '/suspension', { method: action === 'suspend' ? 'PUT' : 'DELETE' })
      account.suspended_at = action === 'suspend' ? new Date().toISOString() : null
      notice.value = { id: account.id, text: action === 'suspend' ? 'users.suspendedNotice' : 'users.reactivatedNotice' }
    }
    if (history.value) await loadHistory()
  } catch (cause) {
    notice.value = { id: account.id, text: fail(cause), failed: true }
  } finally { busy.value = false }
}

function openInvite() {
  email.value = ''
  invited.value = ''
  inviteError.value = ''
  inviteWorkspace.value = workspace.value?.id ?? workspaces.value[0]?.id ?? newWorkspace
  workspaceName.value = ''
  inviting.value = true
}

async function invite() {
  if (busy.value) return
  busy.value = true
  inviteError.value = ''
  invited.value = ''
  const creating = inviteWorkspace.value === newWorkspace
  try {
    const result = creating
      ? await api<InvitationResult>('/admin/workspaces', { method: 'POST', body: { name: workspaceName.value, email: email.value } })
      : await api<InvitationResult>('/workspaces/' + inviteWorkspace.value + '/invites', { method: 'POST', body: { email: email.value } })
    if (creating) {
      // The workspace exists even when delivery fails, so submitting the same form again must not create another one.
      workspaceName.value = ''
      void loadWorkspaces().catch(() => { /* The invitation result matters more than the list. */ })
    }
    if (result.invitation_link) {
      inviting.value = false
      showLink('ui.invitationLink', 'users.inviteLinkDescription', result.invitation_link)
    } else if (result.email_sent) {
      invited.value = 'ui.invitationSent'
      email.value = ''
    } else inviteError.value = creating ? 'users.ownerDeliveryFailed' : 'ui.invitationDeliveryFailed'
  } catch (cause) { inviteError.value = fail(cause) }
  finally { busy.value = false }
}

async function copyLink() {
  try { await navigator.clipboard.writeText(link.value!.value); copied.value = true }
  catch { copied.value = false }
}

async function loadHistory() {
  error.value = ''
  try { history.value = await api<PlatformEvent[]>('/admin/audit') }
  catch (cause) { error.value = fail(cause) }
}
</script>

<template>
  <div class="page-content max-w-4xl">
    <div class="page-heading">
      <div>
        <h1 ref="heading" tabindex="-1" class="page-title w-fit min-w-0 break-words">{{ $t('users.title') }}</h1>
        <p class="page-subtitle">{{ $t('users.subtitle') }}</p>
      </div>
      <ContextHelp topic="permissions" section="users" />
    </div>
    <EmptyState v-if="!allowed" :title="$t('errors.forbidden')" :description="$t('users.adminsOnly')" />
    <div v-else class="space-y-5">
      <div class="flex flex-wrap items-end gap-3">
        <Input v-model="query" type="search" dir="auto" class="min-h-11 min-w-0 flex-[1_1_14rem]" :aria-label="$t('users.search')" :placeholder="$t('users.search')" />
        <Select v-model="filter">
          <SelectTrigger class="min-h-11 min-w-36" :aria-label="$t('users.filter')"><SelectValue /></SelectTrigger>
          <SelectContent><SelectItem v-for="value in filters" :key="value" :value="value">{{ $t('users.filters.' + value) }}</SelectItem></SelectContent>
        </Select>
        <Button class="min-h-11" @click="openInvite"><MailPlus :size="16" aria-hidden="true" /> {{ $t('ui.invitePeople') }}</Button>
      </div>
      <LoadFailure v-if="error" :error="error" @retry="load" />
      <Card v-if="loading && !accounts.length" class="gap-3 p-4 shadow-none" role="status">
        <span class="text-sm text-muted-foreground">{{ $t('users.loading') }}</span>
        <Skeleton v-for="row in 3" :key="row" class="h-10 w-full motion-reduce:animate-none" aria-hidden="true" />
      </Card>
      <EmptyState v-else-if="!accounts.length && !error" :title="$t('users.empty')" />
      <Card v-else-if="accounts.length" as="ul" class="block gap-0 divide-y py-0 shadow-none" :aria-label="$t('users.title')" :aria-busy="loading">
        <Item v-for="account in accounts" :key="account.id" as="li" class="flex-nowrap items-start rounded-none">
          <Avatar class="size-9 shrink-0" aria-hidden="true"><AvatarFallback class="bg-accent text-xs font-semibold text-accent-foreground">{{ account.name.slice(0, 2).toUpperCase() }}</AvatarFallback></Avatar>
          <div class="min-w-0 flex-1 space-y-1 [overflow-wrap:anywhere]">
            <p class="flex flex-wrap items-center gap-2 text-sm font-medium">
              <bdi>{{ account.name }}</bdi>
              <Badge v-if="account.platform_admin" variant="secondary">{{ $t('ui.platformAdmin') }}</Badge>
              <Badge v-if="account.suspended_at" variant="outline">{{ $t('users.suspended') }}</Badge>
            </p>
            <p class="text-xs text-muted-foreground"><bdi>{{ account.email }}</bdi></p>
            <p class="text-xs text-muted-foreground">{{ account.workspaces.length ? listFormat.format(account.workspaces.map(isolate)) : $t('users.noWorkspaces') }}</p>
            <p class="text-xs text-muted-foreground">{{ account.last_sign_in_at ? $t('users.lastSignIn', { date: taskTimestampLabel(account.last_sign_in_at) }) : $t('users.noSignIn') }}</p>
            <p v-if="notice?.id === account.id" role="status" class="text-sm" :class="notice.failed ? 'text-destructive' : 'text-primary'">{{ $t(notice.text, $t('errors.generic')) }}</p>
          </div>
          <DropdownMenu v-if="!account.platform_admin" :modal="false">
            <DropdownMenuTrigger as-child>
              <Button :id="'user-actions-' + account.id" variant="ghost" size="icon" class="size-11 shrink-0" :disabled="busy" :aria-label="$t('users.actionsFor', { name: isolate(account.name) })"><Ellipsis :size="18" aria-hidden="true" /></Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <template v-if="!account.suspended_at">
                <DropdownMenuItem @select="ask(account, 'reset')">{{ $t('users.actions.reset') }}</DropdownMenuItem>
                <DropdownMenuItem @select="ask(account, 'signOut')">{{ $t('users.actions.signOut') }}</DropdownMenuItem>
                <DropdownMenuItem variant="destructive" @select="ask(account, 'suspend')">{{ $t('users.actions.suspend') }}</DropdownMenuItem>
              </template>
              <DropdownMenuItem v-else @select="ask(account, 'reactivate')">{{ $t('users.actions.reactivate') }}</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </Item>
      </Card>
      <Button v-if="next" variant="outline" :disabled="loading || loadingMore" @click="loadMore">{{ $t('users.more') }}</Button>
      <div>
        <Button variant="outline" size="sm" :aria-expanded="!!history" :aria-controls="history ? historyId : undefined" @click="history ? history = undefined : loadHistory()">
          {{ $t(history ? 'ui.hideAccessHistory' : 'ui.accessHistory') }}
          <ChevronDown aria-hidden="true" :class="{ 'rotate-180': history }" />
        </Button>
        <Card v-if="history" :id="historyId" as="ul" class="mt-2 block gap-0 divide-y py-0 shadow-none" :aria-label="$t('ui.accessHistory')">
          <li v-for="item in history" :key="item.id" class="flex flex-wrap justify-between gap-2 px-3 py-2 text-sm [overflow-wrap:anywhere]">
            <span class="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
              <span class="font-medium">{{ $t('users.history.' + item.action) }}</span>
              <bdi class="min-w-0">{{ item.subject }}</bdi>
              <bdi class="min-w-0 text-muted-foreground">{{ item.actor_name ?? $t('users.serverCommand') }}</bdi>
            </span>
            <time class="text-xs text-muted-foreground" :datetime="item.created_at">{{ taskTimestampLabel(item.created_at) }}</time>
          </li>
          <li v-if="!history.length" class="p-3 text-sm text-muted-foreground">{{ $t('ui.noAccessChangesYet') }}</li>
        </Card>
      </div>
    </div>

    <AlertDialog v-model:open="confirming">
      <AlertDialogContent v-if="pending" @close-auto-focus="restoreFocus">
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t('users.confirm.' + pending.action, { name: isolate(pending.account.name) }) }}</AlertDialogTitle>
          <AlertDialogDescription>{{ $t('users.explain.' + pending.action) }}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('ui.cancel') }}</AlertDialogCancel>
          <AlertDialogAction @click="applyAction">{{ $t('users.actions.' + pending.action) }}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
    <Dialog v-model:open="inviting">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{{ $t('ui.invitePeople') }}</DialogTitle>
          <DialogDescription>{{ $t(inviteWorkspace === newWorkspace ? 'users.inviteOwnerDescription' : 'users.inviteDescription') }}</DialogDescription>
        </DialogHeader>
        <form class="space-y-4" @submit.prevent="invite">
          <Field class="gap-2"><FieldLabel for="user-email">{{ $t('ui.email') }}</FieldLabel><Input id="user-email" v-model="email" dir="ltr" type="email" required /></Field>
          <Field class="gap-2">
            <FieldLabel for="user-workspace">{{ $t('users.workspace') }}</FieldLabel>
            <Select v-model="inviteWorkspace">
              <SelectTrigger id="user-workspace" class="w-full"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem :value="newWorkspace">{{ $t('ui.newWorkspace') }}</SelectItem><SelectItem v-for="item in workspaces" :key="item.id" :value="item.id"><bdi>{{ item.name }}</bdi></SelectItem></SelectContent>
            </Select>
          </Field>
          <Field v-if="inviteWorkspace === newWorkspace" class="gap-2"><FieldLabel for="user-workspace-name">{{ $t('ui.workspaceName') }}</FieldLabel><Input id="user-workspace-name" v-model="workspaceName" dir="auto" maxlength="120" required /></Field>
          <FieldError v-if="inviteError">{{ $t(inviteError, $t('errors.generic')) }}</FieldError>
          <p v-if="invited" role="status" class="text-sm text-primary">{{ $t(invited) }}</p>
          <Button type="submit" :disabled="busy">{{ $t('ui.sendInvitation') }}</Button>
        </form>
      </DialogContent>
    </Dialog>
    <Dialog v-model:open="linkOpen">
      <DialogContent v-if="link">
        <DialogHeader>
          <DialogTitle>{{ $t(link.title) }}</DialogTitle>
          <DialogDescription>{{ $t(link.description) }}</DialogDescription>
        </DialogHeader>
        <Input :model-value="link.value" :aria-label="$t(link.title)" dir="ltr" autocomplete="off" spellcheck="false" readonly />
        <Button variant="outline" class="self-start" @click="copyLink">{{ $t(copied ? 'agents.copied' : 'ui.copyLink') }}</Button>
      </DialogContent>
    </Dialog>
  </div>
</template>
