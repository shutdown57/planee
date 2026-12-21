<script setup lang="ts">
const { workspace } = usePlanee()
onMounted(() => { if (workspace.value) void navigateTo('/w/' + workspace.value.id, { replace: true }) })
</script>
<template>
  <div class="page-content">
    <EmptyState as="h1" :title="$t('ui.yourWorkspaces')" :description="$t('ui.acceptAWorkspaceInvitationToGetStarted')" />
  </div>
</template>
