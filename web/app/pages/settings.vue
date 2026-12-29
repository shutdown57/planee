<script setup lang="ts">
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
import { Building2, CalendarDays, Languages, Monitor, PanelsTopLeft } from '@lucide/vue'
import { Label } from '~/components/ui/label'
import { RadioGroup, RadioGroupItem } from '~/components/ui/radio-group'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'

const colorMode = useColorMode()
const { locale, locales, changing, failed, change } = useLanguagePreference()
const { preference, setCalendar } = useCalendarPreference()
const calendars = [
  { value: 'auto', label: 'account.calendarAuto' },
  { value: 'gregory', label: 'account.calendarGregorian' },
  { value: 'persian', label: 'account.calendarJalali' },
] as const
const route = useRoute()
const { user, workspaces, syncWorkspace } = usePlanee()
const automatic = 'automatic'
const savingDefault = ref(false)
const defaultError = ref('')
// A default that was deleted or is no longer accessible has no effect, so it shows as Automatic.
const defaultWorkspace = computed(() => workspaces.value.find(item => item.id === user.value?.default_workspace_id))

async function setDefaultWorkspace(value: unknown) {
  const account = user.value
  if (!account || savingDefault.value || typeof value !== 'string') return
  const id = value === automatic ? null : value
  savingDefault.value = true
  defaultError.value = ''
  try {
    await api('/default-workspace', { method: 'PUT', body: { workspace_id: id } })
    // Changes the account in place, because a new object reconnects live updates.
    account.default_workspace_id = id
    // A tab without a workspace uses the default now.
    syncWorkspace(undefined)
  } catch (cause) { defaultError.value = errorKey(cause) }
  finally { savingDefault.value = false }
}

const { enabled: companyEnabled, load, open } = useCompanyAccount()
const connecting = ref(false)
const companyError = ref(route.query.sso && route.query.sso !== 'connected' ? problemKey(route.query.sso) : '')

async function connect() {
  connecting.value = true
  companyError.value = ''
  try { await open('connect', '/settings?sso=connected') }
  catch (cause) { companyError.value = errorKey(cause) }
  finally { connecting.value = false }
}

const heading = useTemplateRef<HTMLHeadingElement>('heading')
const themes = [
  { value: 'light', label: 'account.themeLight' },
  { value: 'dark', label: 'account.themeDark' },
  { value: 'system', label: 'account.themeSystem' },
] as const

function setTheme(value: unknown) {
  const theme = themes.find(item => item.value === value)
  if (theme) colorMode.preference = theme.value
}

onMounted(() => {
  heading.value?.focus({ preventScroll: true })
  void load()
})
</script>

<template>
  <div class="page-content max-w-5xl">
    <div class="page-heading">
      <div>
        <h1 id="settings-heading" ref="heading" tabindex="-1" class="page-title w-fit min-w-0 break-words">{{ $t('account.settings') }}</h1>
        <p class="page-subtitle">{{ $t('account.browserPreferences') }}</p>
      </div>
      <ContextHelp topic="account" section="settings" />
    </div>
    <div class="preferences-list space-y-4">
      <Card v-if="workspaces.length > 1" as="section" class="preference-section" aria-labelledby="default-workspace-label">
        <CardHeader class="gap-2 px-0">
          <h2 id="default-workspace-label" class="preference-heading"><PanelsTopLeft :size="18" aria-hidden="true" /> {{ $t('account.defaultWorkspace') }}</h2>
          <p id="default-workspace-description" class="max-w-prose text-sm text-muted-foreground">{{ $t('account.defaultWorkspaceDescription') }}</p>
        </CardHeader>
        <CardContent class="min-w-0 space-y-3 px-0">
          <Select :model-value="defaultWorkspace?.id ?? automatic" @update:model-value="setDefaultWorkspace">
            <SelectTrigger class="min-h-11 w-full" :aria-busy="savingDefault" aria-labelledby="default-workspace-label" aria-describedby="default-workspace-description"><SelectValue class="min-w-0"><span class="truncate" dir="auto">{{ defaultWorkspace?.name ?? $t('account.defaultWorkspaceAutomatic') }}</span></SelectValue></SelectTrigger>
            <SelectContent>
              <SelectItem :value="automatic">{{ $t('account.defaultWorkspaceAutomatic') }}</SelectItem>
              <SelectItem v-for="item in workspaces" :key="item.id" :value="item.id"><bdi>{{ item.name }}</bdi></SelectItem>
            </SelectContent>
          </Select>
          <FeedbackAlert v-if="defaultError">{{ $t(defaultError, $t('errors.generic')) }}</FeedbackAlert>
        </CardContent>
      </Card>
      <Card as="section" class="preference-section">
        <CardHeader class="gap-2 px-0">
          <h2 id="appearance-label" class="preference-heading"><Monitor :size="18" aria-hidden="true" /> {{ $t('account.appearance') }}</h2>
          <p id="appearance-description" class="max-w-prose text-sm text-muted-foreground">{{ $t('account.appearanceDescription') }}</p>
        </CardHeader>
        <CardContent class="px-0">
          <RadioGroup
            :model-value="colorMode.preference"
            aria-labelledby="appearance-label"
            aria-describedby="appearance-description"
            class="gap-2"
            @update:model-value="setTheme"
          >
            <div v-for="theme in themes" :key="theme.value" class="preference-option">
              <RadioGroupItem :id="`theme-${theme.value}`" :aria-labelledby="`theme-${theme.value}-label`" :value="theme.value" class="relative z-10" />
              <Label :id="`theme-${theme.value}-label`" :for="`theme-${theme.value}`" class="preference-label">{{ $t(theme.label) }}</Label>
            </div>
          </RadioGroup>
        </CardContent>
      </Card>
      <Card as="section" class="preference-section">
        <CardHeader class="px-0">
          <h2 id="language-label" class="preference-heading"><Languages :size="18" aria-hidden="true" /> {{ $t('ui.language') }}</h2>
        </CardHeader>
        <CardContent class="px-0">
          <RadioGroup
            :model-value="locale"
            :aria-busy="changing"
            aria-labelledby="language-label"
            class="gap-2"
            @update:model-value="change"
          >
            <div v-for="item in locales" :key="item.code" class="preference-option">
              <RadioGroupItem :id="`language-${item.code}`" :aria-labelledby="`language-${item.code}-label`" :value="item.code" class="relative z-10" />
              <Label :id="`language-${item.code}-label`" :for="`language-${item.code}`" :lang="item.language" :dir="item.dir" class="preference-label">{{ item.name }}</Label>
            </div>
          </RadioGroup>
          <p v-if="changing" class="mt-3 text-sm text-muted-foreground" role="status">{{ $t('account.changingLanguage') }}</p>
          <Alert v-if="failed" class="mt-3" variant="destructive">
            <AlertDescription>{{ $t('ui.languageFailed') }}</AlertDescription>
          </Alert>
        </CardContent>
      </Card>
      <Card as="section" class="preference-section">
        <CardHeader class="px-0">
          <h2 id="calendar-label" class="preference-heading"><CalendarDays :size="18" aria-hidden="true" /> {{ $t('account.calendar') }}</h2>
        </CardHeader>
        <CardContent class="px-0">
          <RadioGroup :model-value="preference" aria-labelledby="calendar-label" class="gap-2" @update:model-value="setCalendar">
            <div v-for="item in calendars" :key="item.value" class="preference-option">
              <RadioGroupItem :id="`calendar-${item.value}`" :aria-labelledby="`calendar-${item.value}-label`" :value="item.value" class="relative z-10" />
              <Label :id="`calendar-${item.value}-label`" :for="`calendar-${item.value}`" class="preference-label">{{ $t(item.label) }}</Label>
            </div>
          </RadioGroup>
        </CardContent>
      </Card>
      <Card v-if="companyEnabled" as="section" class="preference-section" aria-labelledby="company-label">
        <CardHeader class="gap-2 px-0">
          <h2 id="company-label" class="preference-heading"><Building2 :size="18" aria-hidden="true" /> {{ $t('company.title') }}</h2>
          <p class="max-w-prose text-sm text-muted-foreground">{{ $t('company.description') }}</p>
        </CardHeader>
        <CardContent class="space-y-3 px-0">
          <p v-if="user?.sso_connected" class="text-sm" role="status">{{ $t('company.connected') }}</p>
          <Button v-else type="button" variant="outline" :disabled="connecting" @click="connect">{{ $t('company.connect') }}</Button>
          <FeedbackAlert v-if="companyError">{{ $t(companyError, $t('errors.generic')) }}</FeedbackAlert>
        </CardContent>
      </Card>
    </div>
  </div>
</template>

<style scoped>
h1, h2 { overflow-wrap: anywhere; text-wrap: balance; }
.preferences-list { container-type: inline-size; }
.preference-section {
  display: grid;
  gap: 1rem;
  padding: clamp(1rem, 2.5vw, 1.5rem);
  box-shadow: none;
}
.preference-heading {
  display: flex;
  gap: .625rem;
  align-items: center;
  font-weight: 600;
}
.preference-heading :deep(svg) { flex-shrink: 0; color: var(--primary); }
.preference-option {
  position: relative;
  display: flex;
  min-block-size: 2.75rem;
  padding-inline: .75rem;
  gap: .625rem;
  align-items: center;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
}
.preference-option:has([data-state="checked"]) {
  background: var(--accent);
  border-color: var(--primary);
  color: var(--accent-foreground);
}
.preference-label { min-inline-size: 0; overflow-wrap: anywhere; cursor: pointer; }
.preference-label::after { position: absolute; inset: 0; content: ""; }
@container (min-width: 36rem) {
  .preference-section { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 2rem; }
}
</style>
