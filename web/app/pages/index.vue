<script setup lang="ts">
import { PanelsTopLeft } from '@lucide/vue'

const { workspace, workspaces } = usePlanee()
onMounted(() => {
  const destination = workspace.value ?? workspaces.value[0]
  if (destination) void navigateTo('/w/' + destination.id, { replace: true })
})
</script>
<template>
  <div class="page-content">
    <div class="mx-auto max-w-xl py-12 sm:py-20">
      <EmptyState as="h1" :title="$t('ui.yourWorkspaces')" :description="$t('ui.acceptAWorkspaceInvitationToGetStarted')">
        <template #icon><PanelsTopLeft /></template>
      </EmptyState>
      <div class="mt-4 flex justify-center">
        <ContextHelp topic="account" section="join" />
      </div>
    </div>
  </div>
</template>
