<script setup lang="ts">
const route = useRoute()
const workspaceId = computed(() => String(route.params.workspace))
</script>

<template>
  <AssignedTasksList :workspace-id="workspaceId" />
</template>
