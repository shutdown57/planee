<script setup lang="ts">
import { Field, FieldLabel, FieldError } from '~/components/ui/field'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
definePageMeta({ layout: false })
const { loadSession } = usePlanee()
const token = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

onMounted(() => {
  token.value = window.location.hash.slice(1)
  if (token.value) window.history.replaceState(null, '', window.location.pathname)
  else error.value = 'ui.openTheResetLinkFromYourEmail'
})

async function reset() {
  busy.value = true
  error.value = ''
  try {
    await api('/auth/reset-password', { method: 'POST', body: { token: token.value, password: password.value } })
    await loadSession()
    await navigateTo('/login')
  } catch (e) { error.value = errorKey(e) }
  finally { busy.value = false }
}
</script>

<template>
  <AuthCard :title="$t('ui.chooseANewPassword')">
    <form class="space-y-4" @submit.prevent="reset">
      <Field class="gap-2"><FieldLabel for="password">{{ $t('ui.newPassword') }}</FieldLabel><Input dir="ltr" id="password" v-model="password" type="password" autocomplete="new-password" minlength="12" required /></Field>
      <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
      <Button type="submit" class="w-full" :disabled="busy || !token">{{ $t('ui.updatePassword') }}</Button>
      <NuxtLink v-if="error" to="/login?recover=1" class="inline-block text-sm underline">{{ $t('help.auth.newResetLink') }}</NuxtLink>
    </form>
  </AuthCard>
</template>
