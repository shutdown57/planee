<script setup lang="ts">
import { Button } from '~/components/ui/button'

defineProps<{ error: string }>()
defineEmits<{ retry: [] }>()
</script>

<template>
  <div class="space-y-3">
    <FeedbackAlert>{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <div class="flex flex-wrap gap-2">
      <Button type="button" variant="outline" @click="$emit('retry')">{{ $t('ui.tryAgain') }}</Button>
      <Button as-child variant="ghost"><NuxtLink to="/">{{ $t('ui.home') }}</NuxtLink></Button>
    </div>
  </div>
</template>
