<script setup lang="ts">
import { PanelsTopLeft } from '@lucide/vue'
import { Button } from '~/components/ui/button'

const { workspace, workspaces } = usePlanee()
const creating = ref(false)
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
      <div class="mt-4 flex flex-wrap items-center justify-center gap-2">
        <Button @click="creating = true">{{ $t('ui.newWorkspace') }}</Button>
        <ContextHelp topic="account" section="join" />
      </div>
      <NewWorkspaceDialog v-model:open="creating" />
    </div>
  </div>
</template>
