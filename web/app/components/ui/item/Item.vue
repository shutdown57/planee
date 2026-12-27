<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { Primitive, type PrimitiveProps } from 'reka-ui'
import { cn } from 'cn'

const props = defineProps<PrimitiveProps & { class?: HTMLAttributes['class'] }>()
</script>

<template>
  <Primitive
    :as="props.as"
    :as-child="props.asChild"
    data-slot="item"
    :class="cn('group/item flex min-w-0 items-center gap-3 rounded-md px-4 py-3 text-start text-sm [&:is(a,button)]:hover:bg-muted [&:is(a,button)]:focus-visible:bg-muted', props.class)"
  >
    <slot />
  </Primitive>
</template>
