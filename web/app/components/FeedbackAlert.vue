<script setup lang="ts">
import { Alert, AlertDescription } from '~/components/ui/alert'
import { CircleAlert, Info } from '@lucide/vue'

withDefaults(defineProps<{ variant?: 'default' | 'destructive'; role?: 'alert' | 'status' }>(), {
  variant: 'destructive',
  role: 'alert',
})
</script>

<template>
  <Alert :variant="variant" :role="role">
    <CircleAlert v-if="variant === 'destructive'" aria-hidden="true" />
    <Info v-else aria-hidden="true" />
    <AlertDescription class="min-w-0 [overflow-wrap:anywhere]"><slot /></AlertDescription>
  </Alert>
</template>
