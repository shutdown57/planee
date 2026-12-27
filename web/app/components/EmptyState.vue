<script setup lang="ts">
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'

defineProps<{ title: string; description?: string; as?: 'h1' | 'h2' }>()
</script>

<template>
  <Empty class="min-w-0 gap-3 rounded-xl border bg-card p-6 sm:p-8">
    <EmptyHeader class="min-w-0 gap-2">
      <EmptyMedia v-if="$slots.icon" variant="icon" aria-hidden="true" class="mb-1 bg-accent text-accent-foreground"><slot name="icon" /></EmptyMedia>
      <EmptyTitle :as="as" class="min-w-0 text-base [overflow-wrap:anywhere]">{{ title }}</EmptyTitle>
      <EmptyDescription v-if="description" class="max-w-sm [overflow-wrap:anywhere]">{{ description }}</EmptyDescription>
    </EmptyHeader>
  </Empty>
</template>
