<script setup lang="ts">
import { Languages } from '@lucide/vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Button } from '~/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'

defineProps<{ nonModal?: boolean }>()
const { locale, locales, changing, failed, change } = useLanguagePreference()
</script>

<template>
  <div class="relative">
    <DropdownMenu :modal="!nonModal">
      <DropdownMenuTrigger as-child>
        <Button variant="ghost" size="icon" class="size-11" :aria-label="$t('ui.language')" :title="$t('ui.language')" :disabled="changing">
          <Languages :size="17" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup :model-value="locale" @update:model-value="change">
          <DropdownMenuRadioItem v-for="item in locales" :key="item.code" :value="item.code">
            <span :lang="item.language" :dir="item.dir"><bdi>{{ item.name }}</bdi></span>
          </DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
    <Alert v-if="failed" variant="destructive" class="absolute end-0 z-10 w-max max-w-56 bg-popover"><AlertDescription>{{ $t('ui.languageFailed') }}</AlertDescription></Alert>
  </div>
</template>
