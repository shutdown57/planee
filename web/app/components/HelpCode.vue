<script setup lang="ts">
import { Button } from '~/components/ui/button'
import { Card } from '~/components/ui/card'
import { Copy } from '@lucide/vue'

const props = defineProps<{ text: string; prompt?: boolean; shell?: string }>()
const status = ref('')
async function copy() {
  status.value = ''
  try {
    await navigator.clipboard.writeText(props.text)
    status.value = 'help.copied'
  } catch {
    status.value = 'help.copyFailed'
  }
}
</script>

<template>
  <Card class="min-w-0 gap-0 py-0 shadow-none">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2">
      <span class="text-sm font-medium text-muted-foreground">{{ prompt ? $t('help.prompt') : shell }}</span>
      <Button type="button" variant="outline" size="sm" class="min-h-11" @click="copy"><Copy :size="14" aria-hidden="true" /> {{ $t(prompt ? 'help.copyPrompt' : 'help.copy') }}</Button>
    </div>
    <p v-if="prompt" dir="auto" class="whitespace-pre-wrap break-words p-4 leading-relaxed">{{ text }}</p>
    <pre v-else dir="ltr" class="max-w-full overflow-auto p-4 text-start text-xs leading-relaxed focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:text-sm" tabindex="0" :aria-label="$t('help.command')"><code>{{ text }}</code></pre>
    <div role="status" :class="{ 'border-t px-4 py-2 text-sm': status }">
      <p v-if="status" class="copy-feedback" data-motion="fade" :class="status === 'help.copied' ? 'text-primary' : 'text-destructive'">{{ $t(status) }}</p>
    </div>
  </Card>
</template>

<style scoped>
.copy-feedback {
  animation: copy-feedback-appear 120ms var(--motion-ease-out);
}

@keyframes copy-feedback-appear {
  from { opacity: 0; }
  to { opacity: 1; }
}

</style>
