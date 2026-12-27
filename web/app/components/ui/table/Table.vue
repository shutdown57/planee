<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from 'cn'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ class?: HTMLAttributes['class']; scrollLabel?: string }>()
</script>

<template>
  <div
    data-slot="table-container"
    class="relative w-full min-w-0 overflow-auto focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    :tabindex="scrollLabel ? 0 : undefined"
    :role="scrollLabel ? 'region' : undefined"
    :aria-label="scrollLabel"
  >
    <table data-slot="table" :class="cn('w-full caption-bottom text-sm', props.class)" v-bind="$attrs"><slot /></table>
  </div>
</template>
