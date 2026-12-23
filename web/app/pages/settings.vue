<script setup lang="ts">
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
import { Label } from '~/components/ui/label'
import { RadioGroup, RadioGroupItem } from '~/components/ui/radio-group'

const colorMode = useColorMode()
const { locale, locales, changing, failed, change } = useLanguagePreference()
const { preference, setCalendar } = useCalendarPreference()
const calendars = [
  { value: 'auto', label: 'account.calendarAuto' },
  { value: 'gregory', label: 'account.calendarGregorian' },
  { value: 'persian', label: 'account.calendarJalali' },
] as const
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

onMounted(() => heading.value?.focus({ preventScroll: true }))
</script>

<template>
  <div class="page-content">
    <div class="page-heading">
      <div>
        <h1 id="settings-heading" ref="heading" tabindex="-1" class="page-title w-fit min-w-0 break-words">{{ $t('account.settings') }}</h1>
        <p class="page-subtitle">{{ $t('account.browserPreferences') }}</p>
      </div>
      <ContextHelp topic="account" section="settings" />
    </div>
    <div class="grid max-w-2xl gap-4">
      <Card>
        <CardHeader class="gap-1.5">
          <h2 id="appearance-label" class="min-w-0 break-words font-semibold">{{ $t('account.appearance') }}</h2>
          <p id="appearance-description" class="text-sm text-muted-foreground">{{ $t('account.appearanceDescription') }}</p>
        </CardHeader>
        <CardContent>
          <RadioGroup
            :model-value="colorMode.preference"
            aria-labelledby="appearance-label"
            aria-describedby="appearance-description"
            @update:model-value="setTheme"
          >
            <div v-for="theme in themes" :key="theme.value" class="flex min-h-9 items-center gap-2.5">
              <RadioGroupItem :id="`theme-${theme.value}`" :aria-labelledby="`theme-${theme.value}-label`" :value="theme.value" />
              <Label :id="`theme-${theme.value}-label`" :for="`theme-${theme.value}`">{{ $t(theme.label) }}</Label>
            </div>
          </RadioGroup>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <h2 id="language-label" class="font-semibold">{{ $t('ui.language') }}</h2>
        </CardHeader>
        <CardContent>
          <RadioGroup
            :model-value="locale"
            :aria-busy="changing"
            aria-labelledby="language-label"
            @update:model-value="change"
          >
            <div v-for="item in locales" :key="item.code" class="flex min-h-9 items-center gap-2.5">
              <RadioGroupItem :id="`language-${item.code}`" :aria-labelledby="`language-${item.code}-label`" :value="item.code" />
              <Label :id="`language-${item.code}-label`" :for="`language-${item.code}`" :lang="item.language" :dir="item.dir">{{ item.name }}</Label>
            </div>
          </RadioGroup>
          <p v-if="changing" class="mt-3 text-sm text-muted-foreground" role="status">{{ $t('account.changingLanguage') }}</p>
          <Alert v-if="failed" class="mt-3" variant="destructive">
            <AlertDescription>{{ $t('ui.languageFailed') }}</AlertDescription>
          </Alert>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <h2 id="calendar-label" class="font-semibold">{{ $t('account.calendar') }}</h2>
        </CardHeader>
        <CardContent>
          <RadioGroup :model-value="preference" aria-labelledby="calendar-label" @update:model-value="setCalendar">
            <div v-for="item in calendars" :key="item.value" class="flex min-h-9 items-center gap-2.5">
              <RadioGroupItem :id="`calendar-${item.value}`" :aria-labelledby="`calendar-${item.value}-label`" :value="item.value" />
              <Label :id="`calendar-${item.value}-label`" :for="`calendar-${item.value}`">{{ $t(item.label) }}</Label>
            </div>
          </RadioGroup>
        </CardContent>
      </Card>
    </div>
  </div>
</template>

<style scoped>
h1, h2 { overflow-wrap: anywhere; text-wrap: balance; }
</style>
