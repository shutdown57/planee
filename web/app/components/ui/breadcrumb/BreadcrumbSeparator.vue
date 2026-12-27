<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
</script>

<template>
  <li data-slot="breadcrumb-separator" role="presentation" aria-hidden="true">
    <slot><ChevronRight class="size-4 rtl:rotate-180" /></slot>
  </li>
</template>
