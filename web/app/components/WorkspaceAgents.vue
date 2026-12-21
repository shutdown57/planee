<script setup lang="ts">
import { Button } from '~/components/ui/button'
import { Card } from '~/components/ui/card'
import { Field, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'

interface AgentAccount {
  id: string
  name: string
  create_projects: boolean
  expires_at: string | null
  workspace_member: boolean
}

const props = defineProps<{ base: string }>()
const emit = defineEmits<{ changed: [] }>()
const { timestampLabel } = usePlaneeFormats()
const agents = ref<AgentAccount[]>([])
const name = ref('')
const createProjects = ref(false)
const token = ref('')
const error = ref('')
const copied = ref(false)
const busy = ref(false)
const ready = ref(false)
const pending = ref<{ agent: AgentAccount; revoke: boolean }>()
const confirming = ref(false)

async function load() {
  agents.value = await api<AgentAccount[]>(props.base + '/agents')
  ready.value = true
}

async function run(action: () => Promise<void>) {
  busy.value = true
  error.value = ''
  token.value = ''
  copied.value = false
  try { await action(); await load() }
  catch (err) { error.value = errorKey(err) }
  finally { busy.value = false }
}
onMounted(() => { void run(async () => {}) })

function create() {
  return run(async () => {
    await api(props.base + '/agents', { method: 'POST', body: { name: name.value, create_projects: createProjects.value } })
    name.value = ''
    createProjects.value = false
    emit('changed')
  })
}

function changeCreation(agent: AgentAccount, event: Event) {
  const input = event.target as HTMLInputElement
  const previous = agent.create_projects
  agent.create_projects = input.checked
  return run(async () => {
    try {
      await api(props.base + '/agents/' + agent.id, {
        method: 'PATCH', body: { create_projects: agent.create_projects },
      })
    } catch (error) {
      agent.create_projects = previous
      throw error
    }
  })
}

function changeToken(agent: AgentAccount, revoke: boolean) {
  pending.value = { agent, revoke }
  if (!revoke && !agent.expires_at) return applyTokenChange()
  confirming.value = true
}

function applyTokenChange() {
  const action = pending.value
  pending.value = undefined
  if (!action) return
  return run(async () => {
    const path = props.base + '/agents/' + action.agent.id + '/token'
    if (action.revoke) await api(path, { method: 'DELETE' })
    else token.value = (await api<{ token: string }>(path, { method: 'POST' })).token
  })
}

async function copyToken() {
  try { await navigator.clipboard.writeText(token.value); copied.value = true }
  catch { copied.value = false }
}
</script>

<template>
  <section id="agents" class="scroll-mt-4 space-y-4 border-t pt-6" :aria-label="$t('agents.title')">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-base font-semibold">{{ $t('agents.title') }}</h2>
      <ContextHelp topic="agents" section="provision" />
    </div>
    <form class="flex flex-wrap items-end gap-3" @submit.prevent="create">
      <Field class="min-w-40 flex-1 gap-2">
        <FieldLabel for="agent-name">{{ $t('agents.name') }}</FieldLabel>
        <Input id="agent-name" v-model="name" dir="auto" maxlength="120" required />
      </Field>
      <label class="flex min-h-9 items-center gap-2 text-sm">
        <input v-model="createProjects" type="checkbox" class="size-4 accent-primary" />
        {{ $t('agents.allowCreation') }}
      </label>
      <Button :disabled="busy || !ready" type="submit">{{ $t('agents.add') }}</Button>
    </form>
    <FeedbackAlert v-if="error">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <Card v-if="token" class="gap-2 p-4">
      <Field class="gap-2">
        <FieldLabel for="agent-token">{{ $t('agents.token') }}</FieldLabel>
        <p class="text-sm text-muted-foreground" role="status">{{ $t('agents.tokenOnce') }}</p>
        <Input id="agent-token" :model-value="token" dir="ltr" autocomplete="off" spellcheck="false" readonly />
      </Field>
      <div class="flex flex-wrap gap-2">
        <Button size="sm" variant="outline" @click="copyToken">{{ $t(copied ? 'agents.copied' : 'agents.copy') }}</Button>
        <Button size="sm" variant="ghost" @click="token = ''">{{ $t('agents.hide') }}</Button>
      </div>
    </Card>
    <Card v-if="agents.length" as="ul" class="divide-y block gap-0 py-0 shadow-none">
      <li v-for="agent in agents" :key="agent.id" class="flex flex-wrap items-center gap-2 p-3">
        <div class="min-w-0 flex-1">
          <p class="break-words text-sm font-medium"><bdi>{{ agent.name }}</bdi></p>
          <p class="text-xs text-muted-foreground">
            {{ !agent.workspace_member ? $t('agents.removed') : agent.expires_at ? $t('agents.tokenExpiry', { date: timestampLabel(agent.expires_at) }) : $t('agents.noToken') }}
          </p>
        </div>
        <label v-if="agent.workspace_member" class="flex items-center gap-2 text-sm">
          <input type="checkbox" :checked="agent.create_projects" :disabled="busy" class="size-4 accent-primary" @change="changeCreation(agent, $event)" />
          {{ $t('agents.allowCreation') }}
        </label>
        <Button v-if="agent.workspace_member" variant="outline" size="sm" :disabled="busy" @click="changeToken(agent, false)">
          {{ $t(agent.expires_at ? 'agents.rotate' : 'agents.issue') }}
        </Button>
        <Button v-if="agent.expires_at" variant="ghost" size="sm" :disabled="busy" @click="changeToken(agent, true)">{{ $t('agents.revoke') }}</Button>
      </li>
    </Card>
    <AlertDialog v-model:open="confirming">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t(pending?.revoke ? 'agents.revoke' : 'agents.rotate') }}</AlertDialogTitle>
          <AlertDialogDescription>{{ $t('agents.invalidateToken') }}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('ui.cancel') }}</AlertDialogCancel>
          <AlertDialogAction @click="applyTokenChange">{{ $t('ui.confirm') }}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </section>
</template>
