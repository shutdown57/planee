<script setup lang="ts">
import { PanelsTopLeft } from 'lucide-vue-next'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
defineProps<{ title: string; description?: string }>()
</script>

<template>
  <main class="auth-background min-h-dvh px-5 py-12 grid place-items-center">
    <div class="w-full max-w-md">
      <div class="mb-4 flex items-center justify-between gap-3">
        <NuxtLink to="/" class="brand flex min-h-11 items-center gap-2.5">
          <span class="brand-mark"><PanelsTopLeft :size="19" aria-hidden="true" /></span> Planee
        </NuxtLink>
        <LanguageSwitcher />
      </div>
      <Card class="rounded-2xl shadow-sm">
        <CardHeader><h1 class="min-w-0 break-words text-2xl leading-tight font-semibold tracking-tight">{{ title }}</h1><p v-if="description" class="mt-1 text-sm text-muted-foreground">{{ description }}</p></CardHeader>
        <CardContent><slot /></CardContent>
      </Card>
    </div>
  </main>
</template>
