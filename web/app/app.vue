<script setup lang="ts">
import { Button } from '~/components/ui/button'
import { ConfigProvider } from 'reka-ui'
import '@fontsource-variable/vazirmatn'
import type { Notification, NotificationPage } from '~/lib/types'

const { t, localeProperties } = useI18n()
const localeHead = useLocaleHead({ seo: false })
useHead(() => ({
  htmlAttrs: localeHead.value.htmlAttrs,
  meta: [{ name: 'description', content: t('ui.planProjectsAndManageWorkTogether') }],
}))
useLocalizedValidation()
const direction = computed(() => localeProperties.value.dir === 'rtl' ? 'rtl' : 'ltr')

const { user, workspaces, notifications, ready, issue, connection, leaving, loadSession, syncWorkspace } = usePlanee()
const router = useRouter()
const route = router.currentRoute
let stream: EventSource | undefined
let generation = 0

async function connect() {
  const attempt = ++generation
  stream?.close()
  if (!user.value) { notifications.value = []; return }
  connection.value = 'connecting'
  try {
    const page = await api<NotificationPage>('/notifications')
    if (generation !== attempt) return
    notifications.value = page.items
    stream = new EventSource('/api/v1/events?after=' + page.cursor)
    stream.onopen = () => { connection.value = 'online' }
    stream.onerror = () => {
      connection.value = 'offline'
      if (stream?.readyState === EventSource.CLOSED) void loadSession()
    }
    stream.addEventListener('notification', (event: MessageEvent<string>) => {
      const notification = JSON.parse(event.data) as Notification
      notifications.value = [notification, ...notifications.value.filter(item => item.sequence !== notification.sequence)]
    })
    stream.addEventListener('reset', () => { void connect() })
    stream.addEventListener('session-ended', () => { void loadSession() })
  } catch {
    if (generation === attempt) connection.value = 'offline'
  }
}

onMounted(() => { void loadSession() })
onBeforeUnmount(() => stream?.close())
watch(user, () => { void connect() })
watch([ready, issue, user, workspaces, () => route.value.params.workspace], () => {
  if (ready.value && !issue.value) syncWorkspace(route.value.params.workspace)
})
watch([ready, user, () => route.value.path], () => {
  if (!ready.value || issue.value || leaving.value) return
  if (!user.value && !['/login', '/invite', '/reset'].includes(route.value.path)) {
    const next = route.value.fullPath
    void router.replace({ path: '/login', query: next === '/' ? {} : { next } })
  }
  if (user.value && route.value.path === '/login') void router.replace(afterSignIn(route.value.query.next))
})
</script>

<template>
  <ConfigProvider :dir="direction" :locale="localeProperties.language">
    <div v-if="!ready" class="grid min-h-dvh place-items-center" role="status">{{ $t('ui.loadingPlanee') }}</div>
    <div v-else-if="issue" class="grid min-h-dvh place-items-center p-6">
      <div class="absolute end-4 top-4"><LanguageSwitcher /></div>
      <div class="space-y-3">
        <FeedbackAlert>{{ $t(issue, $t('errors.generic')) }}</FeedbackAlert>
        <Button variant="link" type="button" class="h-auto p-0 underline" @click="loadSession">{{ $t('ui.tryAgain') }}</Button>
      </div>
    </div>
    <NuxtLayout v-else><NuxtPage /></NuxtLayout>
  </ConfigProvider>
</template>
