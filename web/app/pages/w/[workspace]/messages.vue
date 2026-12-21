<script setup lang="ts">
import { FieldError } from '~/components/ui/field'
import { Card } from '~/components/ui/card'
import { MessageSquare, Plus } from 'lucide-vue-next'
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

async function load(showLoading = true) {
  const workspace = wid.value
  if (!workspace) return
  if (showLoading) loading.value = true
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
    <div class="page-heading"><div><h1 class="page-title">{{ $t('ui.messages') }}</h1><p class="page-subtitle">{{ $t('ui.talkDirectlyWithTeammatesOrInAProjectChat') }}</p></div>
      <div class="page-actions">
        <ContextHelp topic="messages" section="delivery" />
        <Dialog v-model:open="open"><DialogTrigger as-child><Button :disabled="!roster.length"><Plus :size="16" aria-hidden="true" /> {{ $t('ui.newMessage') }}</Button></DialogTrigger><DialogContent>
        <DialogHeader><DialogTitle>{{ $t('ui.newDirectMessage') }}</DialogTitle><DialogDescription>{{ $t('ui.chooseATeammateInThisWorkspace') }}</DialogDescription></DialogHeader>
        <form class="space-y-4" @submit.prevent="start">
          <Select v-model="who"><SelectTrigger :aria-label="$t('ui.teammate')" class="w-full"><SelectValue :placeholder="$t('ui.chooseATeammate')" /></SelectTrigger><SelectContent><SelectItem v-for="person in roster" :key="person.id" :value="person.id"><bdi>{{ person.name }}</bdi></SelectItem></SelectContent></Select>
          <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
          <Button type="submit" :disabled="busy || !who">{{ $t('ui.openChat') }}</Button>
        </form>
      </DialogContent></Dialog>
      </div>
    </div>
    <FeedbackAlert v-if="error && !open" class="mb-3">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <p v-if="loading" class="loading-panel" role="status">{{ $t('ui.loadingConversations') }}</p>
    <div v-else class="grid gap-4 md:grid-cols-[13rem_minmax(0,1fr)] lg:grid-cols-[16rem_minmax(0,1fr)]">
      <Card as="nav" :aria-label="$t('ui.conversations')" class="block min-w-0 space-y-4 p-3 shadow-none">
        <div v-for="group in [{title:$t('ui.projectChats'), items:conversations.filter(c => c.project_id)}, {title:$t('ui.directMessages'), items:conversations.filter(c => !c.project_id)}]" :key="group.title">
          <h2 class="mb-2 px-2 text-xs font-semibold text-muted-foreground">{{ group.title }}</h2>
          <p v-if="!group.items.length" class="px-2 text-xs text-muted-foreground">{{ $t('ui.noneYet') }}</p>
          <ul v-else class="space-y-1"><li v-for="chat in group.items" :key="chat.id"><NuxtLink :to="{ query:{chat:chat.id} }" class="flex min-w-0 items-center gap-2 rounded-md px-2.5 py-2 text-sm hover:bg-muted" :class="{ 'bg-muted font-semibold': selected?.id === chat.id }"><MessageSquare :size="15" aria-hidden="true" /><span class="flex-1 truncate"><bdi>{{ chat.title }}</bdi></span><span v-if="chat.unread && selected?.id !== chat.id" class="status-dot blue" :aria-label="$t('ui.unread')" /></NuxtLink></li></ul>
        </div>
      </Card>
      <ChatThread v-if="selected" :key="selected.id" :workspace="wid" :conversation="selected.id" :title="selected.title" />
      <EmptyState v-else class="min-h-66" :title="$t(route.query.chat ? 'ui.conversationUnavailable' : 'ui.chooseAConversation')"><template #icon><MessageSquare /></template></EmptyState>
    </div>
  </div>
</template>
