<script setup lang="ts">
import { Alert, AlertDescription } from '~/components/ui/alert'

withDefaults(defineProps<{ variant?: 'default' | 'destructive'; role?: 'alert' | 'status' }>(), {
  variant: 'destructive',
  role: 'alert',
})
</script>

<template>
  <Alert :variant="variant" :role="role">
    <AlertDescription><slot /></AlertDescription>
  </Alert>
</template>
