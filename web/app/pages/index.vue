<script setup lang="ts">
const { workspace, workspaces } = usePlanee()
onMounted(() => {
  const destination = workspace.value ?? workspaces.value[0]
  if (destination) void navigateTo('/w/' + destination.id, { replace: true })
})
</script>
<template>
  <div class="page-content">
    <EmptyState as="h1" :title="$t('ui.yourWorkspaces')" :description="$t('ui.acceptAWorkspaceInvitationToGetStarted')" />
  </div>
</template>
