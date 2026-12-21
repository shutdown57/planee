<script setup lang="ts">
import type { NuxtError } from '#app'
import { ConfigProvider } from 'reka-ui'
import { Button } from '~/components/ui/button'

defineProps<{ error: NuxtError }>()
const { localeProperties } = useI18n()
useHead(useLocaleHead({ seo: false }))
</script>

<template>
  <ConfigProvider :dir="localeProperties.dir === 'rtl' ? 'rtl' : 'ltr'" :locale="localeProperties.language">
    <AuthCard :title="$t(error.statusCode === 404 ? 'ui.pageNotFound' : 'errors.generic')">
      <Button @click="clearError({ redirect: '/' })">{{ $t('ui.home') }}</Button>
    </AuthCard>
  </ConfigProvider>
</template>
