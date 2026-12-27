<script setup lang="ts">
import { Field, FieldError, FieldLabel } from '~/components/ui/field'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
import { Badge } from '~/components/ui/badge'
import { Skeleton } from '~/components/ui/skeleton'
import { MessageSquare, Plus } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '~/components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'
import type { Conversation, Person } from '~/lib/types'
const route = useRoute()
const router = useRouter()
const { user, notifications } = usePlanee()
const wid = computed(() => String(route.params.workspace))
const conversations = ref<Conversation[]>([])
const people = ref<Person[]>([])
const open = ref(false)
const who = ref('')
const error = ref('')
const busy = ref(false)
const loading = ref(true)
const selected = computed(() => conversations.value.find(item => item.id === route.query.chat))
const roster = computed(() => people.value.filter(item => item.id !== user.value?.id))
const conversationGroups = computed(() => [
  { label: 'ui.projectChats', items: conversations.value.filter(chat => chat.project_id) },
  { label: 'ui.directMessages', items: conversations.value.filter(chat => !chat.project_id) },
])

async function load(showLoading = true) {
  const workspace = wid.value
  if (!workspace) return
  if (showLoading) {
    loading.value = true
    error.value = ''
  }
  try {
    const [chats, roster] = await Promise.all([api<Conversation[]>(`/workspaces/${workspace}/chats`), api<Person[]>(`/workspaces/${workspace}/people`)])
    if (wid.value !== workspace) return
    conversations.value = chats
    people.value = roster
  } catch (e) { if (wid.value === workspace) error.value = errorKey(e) }
  finally { if (wid.value === workspace) loading.value = false }
}
onMounted(() => { void load() })
watch(wid, () => { error.value = ''; conversations.value = []; void load() })
watch(() => notifications.value[0]?.sequence, () => { void load(false) })

async function start() {
  busy.value = true
  error.value = ''
  try {
    const result = await api<{id:string}>(`/workspaces/${wid.value}/chats/direct`, { method:'POST', body:{user_id:who.value} })
    await load(false)
    await router.replace({ query:{ chat:result.id } })
    open.value = false
    who.value = ''
  } catch (e) { error.value = errorKey(e) }
  finally { busy.value = false }
}
</script>

<template>
  <div class="page-content">
    <div class="page-heading">
      <div><h1 class="page-title">{{ $t('ui.messages') }}</h1><p class="page-subtitle">{{ $t('ui.talkDirectlyWithTeammatesOrInAProjectChat') }}</p></div>
      <div class="page-actions">
        <ContextHelp topic="messages" section="direct" />
        <Dialog v-model:open="open"><DialogTrigger as-child><Button :disabled="!roster.length"><Plus :size="16" aria-hidden="true" /> {{ $t('ui.newMessage') }}</Button></DialogTrigger><DialogContent>
        <DialogHeader><DialogTitle>{{ $t('ui.newDirectMessage') }}</DialogTitle><DialogDescription>{{ $t('ui.chooseATeammateInThisWorkspace') }}</DialogDescription></DialogHeader>
        <form class="space-y-4" @submit.prevent="start">
          <Field>
            <FieldLabel for="message-teammate">{{ $t('ui.teammate') }}</FieldLabel>
            <Select v-model="who"><SelectTrigger id="message-teammate" :aria-label="$t('ui.teammate')" class="w-full"><SelectValue :placeholder="$t('ui.chooseATeammate')" /></SelectTrigger><SelectContent><SelectItem v-for="person in roster" :key="person.id" :value="person.id"><bdi>{{ person.name }}</bdi></SelectItem></SelectContent></Select>
          </Field>
          <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
          <Button type="submit" :disabled="busy || !who">{{ $t('ui.openChat') }}</Button>
        </form>
      </DialogContent></Dialog>
      </div>
    </div>
    <div v-if="error && !open" class="mb-4 flex flex-wrap items-center gap-3">
      <FeedbackAlert class="min-w-0 flex-1">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
      <Button type="button" variant="outline" :disabled="loading" @click="load()">{{ $t('ui.tryAgain') }}</Button>
    </div>
    <Card v-if="loading" role="status" class="gap-3 p-4 shadow-none">
      <span class="text-sm text-muted-foreground">{{ $t('ui.loadingConversations') }}</span>
      <Skeleton v-for="row in 3" :key="row" class="h-10 w-full motion-reduce:animate-none md:w-64" aria-hidden="true" />
    </Card>
    <div v-else class="grid min-w-0 items-start gap-4 md:grid-cols-[minmax(12rem,1fr)_minmax(0,3fr)]">
      <Card as="nav" :aria-label="$t('ui.conversations')" class="min-w-0 gap-0 py-0 shadow-none">
        <CardHeader class="border-b px-4 py-3">
          <h2 class="conversation-list-heading text-sm font-semibold">{{ $t('ui.conversations') }}</h2>
        </CardHeader>
        <CardContent class="max-h-64 overflow-y-auto p-2 md:max-h-[min(70vh,42rem)]">
          <div v-for="group in conversationGroups" :key="group.label" class="px-1 py-2">
            <h3 class="mb-1 px-2 text-xs font-semibold text-muted-foreground">{{ $t(group.label) }}</h3>
            <p v-if="!group.items.length" class="px-2 py-1 text-xs text-muted-foreground">{{ $t('ui.noneYet') }}</p>
            <ul v-else class="space-y-1">
              <li v-for="chat in group.items" :key="chat.id">
                <Button as-child :variant="selected?.id === chat.id ? 'secondary' : 'ghost'" class="h-auto min-h-11 w-full justify-start gap-2 whitespace-normal px-2 py-2 text-start">
                  <NuxtLink :to="{ query:{chat:chat.id} }" :aria-current="selected?.id === chat.id ? 'page' : undefined">
                    <MessageSquare :size="15" aria-hidden="true" />
                    <bdi class="min-w-0 flex-1 [overflow-wrap:anywhere]">{{ chat.title }}</bdi>
                    <Badge v-if="chat.unread && selected?.id !== chat.id" variant="outline">{{ $t('ui.unread') }}</Badge>
                  </NuxtLink>
                </Button>
              </li>
            </ul>
          </div>
        </CardContent>
      </Card>
      <ChatThread v-if="selected" :key="selected.id" :workspace="wid" :conversation="selected.id" :title="selected.title" />
      <EmptyState v-else class="min-h-66" :title="$t(route.query.chat ? 'ui.conversationUnavailable' : 'ui.chooseAConversation')"><template #icon><MessageSquare /></template></EmptyState>
    </div>
  </div>
</template>

<style scoped>
.conversation-list-heading { min-width: 0; overflow-wrap: break-word; }
</style>
