<script setup lang="ts">
import { ChevronsUpDown, LogOut, ServerCog, Settings, Users } from '@lucide/vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { Avatar, AvatarFallback } from '~/components/ui/avatar'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '~/components/ui/dropdown-menu'
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from '~/components/ui/sidebar'
import type { SessionUser } from '~/lib/types'

defineProps<{ user: SessionUser }>()
const { isMobile, setOpenMobile } = useSidebar()
const { localeProperties } = useI18n()
const route = useRoute()
const { signOut } = usePlanee()
const busy = ref(false)
const error = ref('')

async function logout() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await signOut()
  } catch (cause) {
    error.value = errorKey(cause)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <SidebarMenu>
    <SidebarMenuItem>
      <DropdownMenu :modal="false">
        <DropdownMenuTrigger as-child>
          <SidebarMenuButton size="lg" type="button" :is-active="['/settings', '/system', '/users'].includes(route.path)" :aria-description="$t('account.menu')">
            <Avatar class="size-8 rounded-md" aria-hidden="true">
              <AvatarFallback class="rounded-md bg-sidebar-accent text-xs font-semibold text-sidebar-accent-foreground">{{ user.name.slice(0, 2).toUpperCase() }}</AvatarFallback>
            </Avatar>
            <div class="min-w-0 flex-1 text-start">
              <div class="truncate font-medium"><bdi>{{ user.name }}</bdi></div>
              <div v-if="user.platform_admin" class="truncate text-xs text-muted-foreground">{{ $t('ui.platformAdmin') }}</div>
            </div>
            <ChevronsUpDown class="ms-auto" aria-hidden="true" />
          </SidebarMenuButton>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          :side="isMobile ? 'top' : localeProperties.dir === 'rtl' ? 'left' : 'right'"
          :portal-disabled="isMobile"
          align="end"
          :collision-padding="8"
          class="min-w-44"
        >
          <DropdownMenuItem as-child @select="setOpenMobile(false)">
            <NuxtLink to="/settings" :aria-current="route.path === '/settings' ? 'page' : undefined"><Settings aria-hidden="true" />{{ $t('account.settings') }}</NuxtLink>
          </DropdownMenuItem>
          <DropdownMenuItem v-if="user.platform_admin" as-child @select="setOpenMobile(false)">
            <NuxtLink to="/system" :aria-current="route.path === '/system' ? 'page' : undefined"><ServerCog aria-hidden="true" />{{ $t('system.title') }}</NuxtLink>
          </DropdownMenuItem>
          <DropdownMenuItem v-if="user.platform_admin" as-child @select="setOpenMobile(false)">
            <NuxtLink to="/users" :aria-current="route.path === '/users' ? 'page' : undefined"><Users aria-hidden="true" />{{ $t('users.title') }}</NuxtLink>
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem :disabled="busy" @select="logout"><LogOut class="rtl:-scale-x-100" aria-hidden="true" />{{ $t('ui.signOut') }}</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </SidebarMenuItem>
  </SidebarMenu>
  <Alert v-if="error" variant="destructive">
    <AlertDescription>{{ $t(error, $t('errors.generic')) }}</AlertDescription>
  </Alert>
</template>
