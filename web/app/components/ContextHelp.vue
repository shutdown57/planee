<script setup lang="ts">
import { CircleHelp } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { helpPath, type HelpSection, type HelpTopic } from '~/help/catalog'

defineProps<{ topic: HelpTopic; section?: HelpSection }>()
</script>

<template>
  <Button as-child variant="ghost" size="sm" class="min-h-11 min-w-11 gap-1.5 text-muted-foreground">
    <NuxtLink :to="helpPath(topic, section)">
      <CircleHelp :size="15" aria-hidden="true" />
      <span class="section-help-label">{{ $t('help.sectionHelp') }}</span>
    </NuxtLink>
  </Button>
</template>
