<script setup lang="ts">
import { Card } from '~/components/ui/card'
import { Badge } from '~/components/ui/badge'
import { Skeleton } from '~/components/ui/skeleton'
import { Bell, RefreshCw } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { type Notification, type NotificationPage } from '~/lib/types'
const { timestampLabel } = usePlaneeFormats()
const { notificationText } = useSystemMessages()
const { notifications, connection } = usePlanee()
const error = ref('')
const next = ref(0)
const busy = ref(true)
const notificationGroups = computed(() => {
  const groups = new Map<string, Notification[]>()
  const localDay = new Intl.DateTimeFormat('en', { year: 'numeric', month: '2-digit', day: '2-digit' })
  for (const item of notifications.value) {
    const day = localDay.format(new Date(item.created_at))
    const entries = groups.get(day) ?? []
    entries.push(item)
    groups.set(day, entries)
  }
  return Array.from(groups, ([day, items]) => ({ day, items }))
})
const { calendar, dateLocale, numberingSystem } = useCalendarPreference()
const dateHeading = computed(() => new Intl.DateTimeFormat(dateLocale.value, {
  calendar: calendar.value, numberingSystem: numberingSystem.value, dateStyle: 'full',
}))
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
  <div class="page-content max-w-5xl">
    <div class="page-heading">
      <div>
        <h1 class="page-title min-w-0 break-words">{{ $t('ui.notifications') }}</h1>
        <p class="page-subtitle">{{ $t('ui.invitationsAssignmentsAndUpdatesFromYourTeam') }}</p>
      </div>
      <div class="page-actions">
        <ContextHelp topic="inbox" :section="connection === 'offline' ? 'reconnect' : 'read'" />
        <Button variant="outline" :disabled="busy" @click="load()"><RefreshCw aria-hidden="true" /> {{ $t('ui.refresh') }}</Button>
      </div>
    </div>
    <p v-if="connection === 'offline'" class="mb-4 text-sm text-muted-foreground" role="status">{{ $t('ui.reconnectingToLiveUpdates') }}</p>
    <FeedbackAlert v-if="error">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <Card v-else-if="busy && !notifications.length" class="gap-3 p-4 shadow-none" role="status">
      <span class="text-sm text-muted-foreground">{{ $t('ui.loadingNotifications') }}</span>
      <Skeleton v-for="row in 3" :key="row" class="h-10 w-full motion-reduce:animate-none" aria-hidden="true" />
    </Card>
    <EmptyState v-else-if="!notifications.length" :title="$t('ui.youreCaughtUp')"><template #icon><Bell /></template></EmptyState>
    <div v-else class="space-y-5">
      <section v-for="{ day, items } in notificationGroups" :key="day" class="space-y-2">
        <h2 class="text-sm font-semibold">{{ dateHeading.format(new Date(items[0]!.created_at)) }}</h2>
        <Card as="ul" class="block divide-y gap-0 py-0 shadow-none">
          <li v-for="item in items" :key="item.sequence" class="flex flex-wrap items-center gap-x-3 px-3 py-1.5 sm:px-4">
            <Button as-child variant="ghost" class="h-auto min-h-12 min-w-0 flex-[1_1_14rem] justify-start whitespace-normal px-2 py-2 text-start">
              <NuxtLink :to="item.link" @click="read(item)">
                <span class="min-w-0 flex-1 [overflow-wrap:anywhere]">
                  <span class="block" :class="item.read_at ? 'font-medium' : 'font-semibold'">{{ notificationText(item) }}</span>
                  <time :datetime="item.created_at" class="mt-0.5 block text-xs font-normal text-muted-foreground">{{ timestampLabel(item.created_at) }}</time>
                </span>
                <Badge v-if="!item.read_at" variant="secondary">{{ $t('ui.unread') }}</Badge>
              </NuxtLink>
            </Button>
            <Button v-if="!item.read_at" size="sm" variant="ghost" class="ms-auto min-h-11" @click="read(item)">{{ $t('ui.markRead') }}</Button>
          </li>
        </Card>
      </section>
    </div>
    <Button v-if="next" variant="outline" class="mt-4" :disabled="busy" @click="load(next)">{{ $t('ui.loadOlderNotifications') }}</Button>
  </div>
</template>

<style scoped>
.page-title { overflow-wrap: anywhere; }
</style>
