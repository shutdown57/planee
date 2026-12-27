<script setup lang="ts">
import { ArrowUp, MessageSquare, RotateCcw } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { Card } from '~/components/ui/card'
import { Bubble, BubbleContent } from '~/components/ui/bubble'
import { Skeleton } from '~/components/ui/skeleton'
import { Textarea } from '~/components/ui/textarea'
import { type Message } from '~/lib/types'

const { timestampLabel } = usePlaneeFormats()
const props = defineProps<{ workspace: string; conversation: string; title: string; readonly?: boolean }>()
const { user, notifications, loadSession } = usePlanee()
type Pending = { id:string; body:string; state:'waiting'|'failed' }
type Frame = {
  type:string; conversation_id?:string; client_id?:string; items?:Message[]; code?:string
}

const path = computed(() => `/workspaces/${props.workspace}/chats/${props.conversation}`)
const draftKey = user.value?.id + '-' + props.conversation
const draft = useState<string>('chat-draft-' + draftKey, () => '')
const pending = useState<Pending[]>('chat-pending-' + draftKey, () => [])
const messages = ref<Message[]>([])
const historyMore = ref(false)
const initial = ref(true)
const connection = ref<'connecting' | 'online' | 'offline' | 'revoked'>('connecting')
const error = ref('')
const messageList = useTemplateRef<HTMLElement>('messageList')
const composer = useTemplateRef('composer')
let socket: WebSocket | undefined
let timer: ReturnType<typeof setTimeout> | undefined
let readTimer: ReturnType<typeof setTimeout> | undefined
let stopped = false
let attempts = 0
let position = 0
const abort = new AbortController()

function scrollToEnd() {
  void nextTick(() => { if (messageList.value) messageList.value.scrollTop = messageList.value.scrollHeight })
}
function merge(items: Message[], prepend = false) {
  if (!items.length) return
  const known = new Map(messages.value.map(item => [item.sequence, item]))
  for (const item of items) known.set(item.sequence, item)
  messages.value = Array.from(known.values()).sort((a,b) => a.sequence - b.sequence)
  if (!prepend) {
    position = Math.max(position, items.at(-1)?.sequence || 0)
    pending.value = pending.value.filter(item => !items.some(message => message.client_id === item.id && message.sender_id === user.value?.id))
    scrollToEnd()
    markRead()
  }
}
function markRead() {
  if (readTimer) clearTimeout(readTimer)
  if (!position || document.visibilityState !== 'visible') return
  readTimer = setTimeout(async () => {
    try {
      await api(path.value + '/read', { method:'POST', body:{ sequence:position } })
      for (const item of notifications.value) {
        if (item.conversation_id === props.conversation) item.read_at ||= new Date().toISOString()
      }
    } catch { /* The next message or focus will retry the receipt. */ }
  }, 300)
}
async function fetchMessages(query = '') {
  return await api<Message[]>(path.value + '/messages' + query, { signal:abort.signal })
}
async function initialLoad() {
  initial.value = true
  try {
    const items = await fetchMessages()
    if (stopped) return
    historyMore.value = items.length === 50
    merge(items)
    void connect(false)
  } catch (e) {
    if (!stopped) error.value = errorKey(e)
  } finally { if (!stopped) initial.value = false }
}
async function older() {
  if (!messages.value[0]) return
  try {
    const items = await fetchMessages('?before=' + messages.value[0].sequence)
    historyMore.value = items.length === 50
    const element = messageList.value
    const offset = element ? element.scrollHeight - element.scrollTop : 0
    merge(items, true)
    await nextTick()
    if (element) element.scrollTop = element.scrollHeight - offset
  } catch (e) { if (!stopped) error.value = errorKey(e) }
}

function revoke() {
  connection.value = 'revoked'
  messages.value = []
  pending.value = []
  draft.value = ''
  error.value = 'ui.chatAccessLost'
  socket?.close()
}

async function connect(recover = true) {
  if (stopped || connection.value === 'revoked') return
  connection.value = 'connecting'
  try {
    if (recover) {
      let batch: Message[]
      do {
        batch = await fetchMessages('?after=' + position)
        merge(batch)
      } while (batch.length === 100 && !stopped)
    }
  } catch (e) {
    if (stopped) return
    if (e instanceof RequestError && [401, 403, 404].includes(e.status)) {
      revoke()
      if (e.status === 401) await loadSession()
      return
    }
    reconnect()
    return
  }
  if (stopped) return
  const address = new URL('/api/v1/chat/ws', window.location.href)
  address.protocol = address.protocol === 'https:' ? 'wss:' : 'ws:'
  const client = new WebSocket(address)
  socket = client
  client.onopen = () => client.send(JSON.stringify({ type:'subscribe', conversation_id:props.conversation, after:position }))
  client.onmessage = (event: MessageEvent<string>) => {
    const frame = JSON.parse(event.data) as Frame
    if (frame.type === 'session-ended') { revoke(); void loadSession(); return }
    if (frame.conversation_id !== props.conversation) return
    switch (frame.type) {
      case 'subscribed':
        attempts = 0
        connection.value = 'online'
        for (const item of pending.value.filter(item => item.state === 'waiting')) sendPending(item)
        break
      case 'messages': merge(frame.items || []); break
      case 'access-revoked': revoke(); break
      case 'error': {
        const item = pending.value.find(item => item.id === frame.client_id)
        if (item) item.state = 'failed'
        else if (connection.value === 'connecting') { revoke(); return }
        error.value = frame.code ? problemKey(frame.code) : 'ui.messageCouldNotBeSent'
        break
      }
    }
  }
  client.onclose = () => { if (!stopped && connection.value !== 'revoked') reconnect() }
}
function reconnect() {
  if (stopped || connection.value === 'revoked') return
  connection.value = 'offline'
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => { void connect() }, Math.min(1000 * 2 ** attempts++, 15000))
}
function sendPending(item: Pending) {
  item.state = 'waiting'
  if (socket?.readyState === WebSocket.OPEN && connection.value === 'online') {
    socket.send(JSON.stringify({ type:'send', conversation_id:props.conversation, client_id:item.id, body:item.body }))
  }
}
function submit() {
  const body = draft.value.trim()
  if (!body || connection.value === 'revoked' || props.readonly) return
  if (pending.value.length >= 10) { error.value = 'ui.chatPendingLimit'; return }
  const item: Pending = { id:crypto.randomUUID(), body, state:'waiting' }
  pending.value.push(item)
  draft.value = ''
  error.value = ''
  sendPending(item)
  scrollToEnd()
}
onMounted(() => { void initialLoad(); document.addEventListener('visibilitychange', markRead) })
onBeforeUnmount(() => {
  stopped = true
  abort.abort()
  socket?.close()
  if (timer) clearTimeout(timer)
  if (readTimer) clearTimeout(readTimer)
  document.removeEventListener('visibilitychange', markRead)
})
</script>

<template>
  <Card as="section" class="chat-thread gap-0 py-0 shadow-none" :aria-label="$t('ui.chatLabel', { name: isolate(title) })">
    <header class="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3.5">
      <h2 class="min-w-0 flex-[1_1_12rem] text-sm font-semibold [overflow-wrap:anywhere]"><bdi>{{ title }}</bdi></h2>
      <span v-if="connection === 'offline'" class="text-xs text-muted-foreground" role="status">{{ $t('ui.reconnecting') }}</span>
      <span v-else-if="connection === 'connecting' && !initial" class="text-xs text-muted-foreground" role="status">{{ $t('ui.connecting') }}</span>
    </header>
    <div ref="messageList" class="chat-messages">
      <div v-if="initial" class="space-y-3 text-sm text-muted-foreground" role="status">
        <p>{{ $t('ui.loadingMessages') }}</p>
        <Skeleton aria-hidden="true" class="h-8 w-2/5 motion-reduce:animate-none" />
        <Skeleton aria-hidden="true" class="ms-auto h-8 w-1/3 motion-reduce:animate-none" />
      </div>
      <Button v-if="historyMore" variant="ghost" size="sm" class="mb-2 self-center" @click="older">{{ $t('ui.loadEarlierMessages') }}</Button>
      <EmptyState v-if="!initial && !messages.length && !error" class="m-auto border-0" :title="$t('ui.noMessagesYet')"><template #icon><MessageSquare /></template></EmptyState>
      <div class="space-y-3" role="log" :aria-label="$t('ui.messages')">
        <article v-for="message in messages" :key="message.sequence" class="chat-message" :class="{ mine:message.sender_id === user?.id }">
          <p class="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-1 text-xs text-muted-foreground">
            <bdi class="font-medium [overflow-wrap:anywhere]">{{ message.sender_id === user?.id ? $t('ui.you') : message.sender_name }}</bdi>
            <time :datetime="message.created_at" class="tabular-nums">{{ timestampLabel(message.created_at) }}</time>
          </p>
          <Bubble :variant="message.sender_id === user?.id ? 'secondary' : 'muted'" class="max-w-[85%]"><BubbleContent dir="auto" class="whitespace-pre-wrap [overflow-wrap:anywhere]"><bdi>{{ message.body }}</bdi></BubbleContent></Bubble>
        </article>
        <article v-for="item in pending" :key="item.id" class="chat-message mine">
          <Bubble variant="secondary" class="max-w-[85%]"><BubbleContent dir="auto" class="whitespace-pre-wrap [overflow-wrap:anywhere]"><bdi>{{ item.body }}</bdi></BubbleContent></Bubble>
          <p v-if="item.state === 'waiting'" class="text-xs text-muted-foreground">{{ $t('ui.sending') }}</p>
          <Button v-else size="sm" variant="ghost" @click="sendPending(item)"><RotateCcw :size="14" aria-hidden="true" /> {{ $t('ui.retry') }}</Button>
        </article>
      </div>
    </div>
    <FeedbackAlert v-if="error" class="m-3 w-auto">{{ $t(error, $t('errors.generic')) }} <Button v-if="connection === 'connecting' && !initial" variant="link" size="sm" @click="error = ''; initialLoad()">{{ $t('ui.retry') }}</Button></FeedbackAlert>
    <form v-if="!readonly && connection !== 'revoked'" class="flex items-end gap-2 border-t p-3" @submit.prevent="submit">
      <Textarea dir="auto" ref="composer" v-model="draft" :aria-label="$t('ui.message')" :placeholder="$t('ui.writeAMessage')" rows="2" maxlength="4000" class="min-h-11 min-w-0 flex-1 resize-none" @keydown.ctrl.enter.prevent="submit" @keydown.meta.enter.prevent="submit" />
      <Button type="submit" size="icon" class="size-11" :aria-label="$t('ui.sendMessage')" :disabled="!draft.trim()"><ArrowUp :size="17" aria-hidden="true" /></Button>
    </form>
  </Card>
</template>
