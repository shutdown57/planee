<script setup lang="ts">
import { Primitive, type PrimitiveProps } from 'reka-ui'

const props = withDefaults(defineProps<PrimitiveProps>(), { as: 'a' })
</script>

<template>
  <Primitive data-slot="breadcrumb-link" class="rounded-sm underline-offset-4 hover:text-foreground hover:underline" v-bind="props"><slot /></Primitive>
</template>
