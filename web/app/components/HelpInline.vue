<script setup lang="ts">
const props = defineProps<{ text: string }>()
const parts = computed(() => props.text.split('`'))
</script>

<template>
  <template v-for="(part, index) in parts" :key="index"><code v-if="index % 2" dir="ltr" class="help-inline-code">{{ part }}</code><template v-else>{{ part }}</template></template>
</template>

<style scoped>
.help-inline-code {
  unicode-bidi: isolate;
  overflow-wrap: anywhere;
  border-radius: 0.25rem;
  padding-inline: 0.25em;
  background: var(--muted);
  font-size: 0.875em;
}
</style>
