<script setup lang="ts">
import type { HTMLAttributes } from "vue"
import { cn } from "cn"

const props = withDefaults(defineProps<{
  class?: HTMLAttributes["class"]
  as?: 'h1' | 'h2'
}>(), { as: 'h2' })
</script>

<template>
  <component
    :is="as"
    data-slot="empty-title"
    :class="cn('text-lg font-medium tracking-tight', props.class)"
  >
    <slot />
  </component>
</template>
