<script setup lang="ts">
import { useSidebar } from '~/components/ui/sidebar'
const { setOpenMobile } = useSidebar()
const route = useRoute()
watch(() => route.path, () => setOpenMobile(false))
</script>

<template><slot /></template>
