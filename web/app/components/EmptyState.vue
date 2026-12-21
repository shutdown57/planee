<script setup lang="ts">
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '~/components/ui/empty'

defineProps<{ title: string; description?: string; as?: 'h1' | 'h2' }>()
</script>

<template>
  <Empty class="gap-3 rounded-xl border bg-card p-6">
    <EmptyHeader class="gap-2">
      <EmptyMedia v-if="$slots.icon" variant="icon" aria-hidden="true"><slot name="icon" /></EmptyMedia>
      <EmptyTitle :as="as" class="text-base">{{ title }}</EmptyTitle>
      <EmptyDescription v-if="description">{{ description }}</EmptyDescription>
    </EmptyHeader>
  </Empty>
</template>
