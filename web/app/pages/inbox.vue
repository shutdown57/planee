<script setup lang="ts">
import { Card } from '~/components/ui/card'
import { Bell } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { type Notification, type NotificationPage } from '~/lib/types'
const { timestampLabel } = usePlaneeFormats()
const { notificationText } = useSystemMessages()
const { notifications, connection } = usePlanee()
const error = ref('')
const next = ref(0)
const busy = ref(true)
async function load(before = 0) {
  busy.value = true
  error.value = ''
  try {
    const page = await api<NotificationPage>('/notifications?before=' + before)
    const known = new Map([...notifications.value, ...page.items].map(item => [item.sequence, item]))
    if (!before) {
      for (const item of notifications.value) {
        if (item.sequence <= page.cursor && !page.items.some(fresh => fresh.sequence === item.sequence)) known.delete(item.sequence)
      }
    }
    notifications.value = Array.from(known.values()).sort((a,b) => b.sequence - a.sequence)
    next.value = page.next_before
  } catch (e) { error.value = errorKey(e) }
  finally { busy.value = false }
}
onMounted(() => { void load() })
async function read(item: Notification) {
  if (item.read_at) return
  try {
    await api('/notifications/' + item.sequence + '/read', { method: 'POST' })
    item.read_at = new Date().toISOString()
  } catch (e) { error.value = errorKey(e) }
}
</script>
<template>
  <div class="page-content">
    <div class="page-heading"><div><h1 class="page-title min-w-0 break-words">{{ $t('ui.notifications') }}</h1><p class="page-subtitle">{{ $t('ui.invitationsAssignmentsAndUpdatesFromYourTeam') }}</p></div><div class="page-actions"><ContextHelp topic="inbox" :section="connection === 'offline' ? 'reconnect' : 'read'" /><Button variant="outline" :disabled="busy" @click="load()">{{ $t('ui.refresh') }}</Button></div></div>
    <p v-if="connection === 'offline'" class="mb-4 text-sm text-muted-foreground" role="status">{{ $t('ui.reconnectingToLiveUpdates') }}</p>
    <FeedbackAlert v-if="error">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <p v-else-if="busy && !notifications.length" class="loading-panel" role="status">{{ $t('ui.loadingNotifications') }}</p>
    <EmptyState v-else-if="!notifications.length" :title="$t('ui.youreCaughtUp')"><template #icon><Bell /></template></EmptyState>
    <Card as="ul" v-else class="divide-y block gap-0 py-0 shadow-none">
      <li v-for="item in notifications" :key="item.sequence" class="flex flex-wrap items-center gap-3 px-4 py-3">
        <span v-if="!item.read_at" class="status-dot blue" :aria-label="$t('ui.unread')" />
        <NuxtLink :to="item.link" class="min-w-0 flex-1 rounded-sm" @click="read(item)"><span class="block text-sm font-medium">{{ notificationText(item) }}</span><span class="text-xs text-muted-foreground">{{ timestampLabel(item.created_at) }}</span></NuxtLink>
        <Button v-if="!item.read_at" size="sm" variant="ghost" @click="read(item)">{{ $t('ui.markRead') }}</Button>
      </li>
    </Card>
    <Button v-if="next" variant="outline" class="mt-4" :disabled="busy" @click="load(next)">{{ $t('ui.loadOlderNotifications') }}</Button>
  </div>
</template>

<style scoped>
.page-title { overflow-wrap: anywhere; }
</style>
