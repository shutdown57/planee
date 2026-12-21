<script setup lang="ts">
import { Field, FieldLabel, FieldError } from '~/components/ui/field'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
definePageMeta({ layout: false })
const route = useRoute()
const { loadSession } = usePlanee()
const email = ref('')
const password = ref('')
const waiting = ref(false)
const recovery = ref(route.query.recover === '1')
const message = ref('')
const error = ref('')

async function submit() {
  waiting.value = true
  error.value = ''
  message.value = ''
  try {
    if (recovery.value) {
      await api('/auth/forgot-password', { method: 'POST', body: { email: email.value } })
      message.value = 'ui.ifAnAccountMatchesThisEmailAResetLinkWillArriveShortly'
    } else {
      await api('/auth/login', { method: 'POST', body: { email: email.value, password: password.value } })
      await loadSession()
      await navigateTo('/')
    }
  } catch (cause) { error.value = errorKey(cause) }
  finally { waiting.value = false }
}
</script>

<template>
  <AuthCard :title="recovery ? $t('ui.resetYourPassword') : $t('ui.signInToPlanee')" :description="recovery ? $t('ui.wellSendAResetLinkToYourEmail') : $t('ui.useTheEmailAddressOnYourInvitation')">
    <form class="space-y-4" @submit.prevent="submit">
      <Field class="gap-2"><FieldLabel for="email">{{ $t('ui.email') }}</FieldLabel><Input dir="ltr" id="email" v-model="email" type="email" autocomplete="email" required /></Field>
      <Field v-if="!recovery" class="gap-2"><FieldLabel for="password">{{ $t('ui.password') }}</FieldLabel><Input dir="ltr" id="password" v-model="password" type="password" autocomplete="current-password" required /></Field>
      <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
      <p v-if="message" class="text-sm text-muted-foreground" role="status">{{ $t(message) }}</p>
      <p v-if="recovery && message" class="text-sm text-muted-foreground">{{ $t('help.auth.resetEmail') }}</p>
      <p v-else-if="!recovery && error === 'errors.invalidCredentials'" class="text-sm text-muted-foreground">{{ $t('help.auth.signIn') }}</p>
      <Button type="submit" class="w-full" :disabled="waiting">{{ recovery ? $t('ui.sendResetLink') : $t('ui.signIn') }}</Button>
      <Button type="button" variant="ghost" class="w-full" @click="recovery = !recovery; error = ''; message = ''">{{ recovery ? $t('ui.backToSignIn') : $t('ui.forgotPassword') }}</Button>
    </form>
  </AuthCard>
</template>
