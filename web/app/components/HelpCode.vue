<script setup lang="ts">
import { Button } from '~/components/ui/button'
import { Copy } from 'lucide-vue-next'

const props = defineProps<{ text: string }>()
const status = ref('')
async function copy() {
  try {
    await navigator.clipboard.writeText(props.text)
    status.value = 'help.copied'
  } catch {
    status.value = 'help.copyFailed'
  }
}
</script>

<template>
  <div class="min-w-0 rounded-lg border bg-muted/40">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b px-3 py-1">
      <span class="text-xs font-medium text-muted-foreground">Bash / Zsh</span>
      <Button type="button" variant="ghost" size="sm" @click="copy"><Copy :size="14" aria-hidden="true" /> {{ $t('help.copy') }}</Button>
    </div>
    <pre dir="ltr" class="max-w-full overflow-auto p-4 text-left text-xs leading-relaxed sm:text-sm" tabindex="0" :aria-label="$t('help.command')"><code>{{ text }}</code></pre>
    <p v-if="status" role="status" class="px-3 pb-2 text-sm text-muted-foreground">{{ $t(status) }}</p>
  </div>
</template>
