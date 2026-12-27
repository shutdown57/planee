<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from 'cn'

const props = withDefaults(defineProps<{ class?: HTMLAttributes['class']; scope?: 'col' | 'row' | 'colgroup' | 'rowgroup' }>(), { scope: 'col' })
</script>

<template>
  <th data-slot="table-head" :scope="scope" :class="cn('px-3 py-2 text-start align-middle font-medium text-foreground', props.class)"><slot /></th>
</template>
