<script setup lang="ts">
import { CircleHelp } from '@lucide/vue'
import { helpPath, type HelpSection, type HelpTopic } from '~/help/catalog'

defineProps<{ topic: HelpTopic; section?: HelpSection }>()
</script>

<template>
  <NuxtLink
    :to="helpPath(topic, section)"
    class="inline-flex min-h-8 items-center gap-1.5 rounded-sm text-sm font-medium text-muted-foreground underline-offset-4 hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-ring"
  >
    <CircleHelp :size="15" aria-hidden="true" />
    <span class="section-help-label">{{ $t('help.sectionHelp') }}</span>
  </NuxtLink>
</template>
