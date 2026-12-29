<script setup lang="ts">
import { Field, FieldLabel, FieldError } from '~/components/ui/field'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
import { Separator } from '~/components/ui/separator'
definePageMeta({ layout: false })
const route = useRoute()
const { loadSession } = usePlanee()
const company = useCompanyAccount()
const email = ref('')
const password = ref('')
const waiting = ref(false)
const recovery = ref(route.query.recover === '1')
const message = ref('')
const connecting = ref(route.query.sso === 'ssoConnect')
const error = ref(route.query.sso && !connecting.value ? problemKey(route.query.sso) : '')

// Someone already signed in to their company account goes straight in. Otherwise the provider sends them back here, or
// shows its sign-in page if they chose the company account on another address of this installation.
const checking = ref(!route.query.sso && !route.query.local && !recovery.value)

onMounted(async () => {
  if (route.query.local && afterSignIn('') === '/invite') return navigateTo('/invite')
  try {
    if (await company.load() && checking.value) return await company.open('login', afterSignIn(route.query.next), !route.query.company, true)
  } catch (cause) { error.value = errorKey(cause) }
  checking.value = false
})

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
      // The company sign-in returns to Planee with both accounts connected.
      if (connecting.value) return await company.open('connect', afterSignIn(route.query.next))
      await loadSession()
    }
  } catch (cause) { error.value = errorKey(cause) }
  finally { waiting.value = false }
}

async function companySignIn() {
  waiting.value = true
  error.value = ''
  try { await company.open('login', afterSignIn(route.query.next)) }
  catch (cause) { error.value = errorKey(cause) }
  finally { waiting.value = false }
}
</script>

<template>
  <AuthCard :title="recovery ? $t('ui.resetYourPassword') : $t('ui.signInToPlanee')" :description="recovery ? $t('ui.wellSendAResetLinkToYourEmail') : $t('ui.useTheEmailAddressOnYourInvitation')">
    <p v-if="checking" class="text-sm text-muted-foreground" role="status">{{ $t('ui.loadingPlanee') }}</p>
    <template v-else>
      <FeedbackAlert v-if="connecting && !recovery" variant="default" role="status" class="mb-4">{{ $t('company.connectOnce') }}</FeedbackAlert>
      <template v-else-if="company.enabled.value && !recovery">
        <Button type="button" class="w-full" :disabled="waiting" @click="companySignIn">{{ $t('company.signIn') }}</Button>
        <div class="my-4 flex items-center gap-3 text-sm text-muted-foreground"><Separator class="flex-1" />{{ $t('company.orPassword') }}<Separator class="flex-1" /></div>
      </template>
      <form class="space-y-4" @submit.prevent="submit">
        <Field class="gap-2"><FieldLabel for="email">{{ $t('ui.email') }}</FieldLabel><Input dir="ltr" id="email" v-model="email" type="email" autocomplete="email" required /></Field>
        <Field v-if="!recovery" class="gap-2"><FieldLabel for="password">{{ $t('ui.password') }}</FieldLabel><Input dir="ltr" id="password" v-model="password" type="password" autocomplete="current-password" required /></Field>
        <FieldError v-if="error">{{ $t(error, $t('errors.generic')) }}</FieldError>
        <p v-if="message" class="text-sm text-muted-foreground" role="status">{{ $t(message) }}</p>
        <p v-if="recovery && message" class="text-sm text-muted-foreground">{{ $t('help.auth.resetEmail') }}</p>
        <p v-else-if="!recovery && error === 'errors.invalidCredentials'" class="text-sm text-muted-foreground">{{ $t('help.auth.signIn') }}</p>
        <Button type="submit" class="w-full" :variant="company.enabled.value && !recovery && !connecting ? 'outline' : 'default'" :disabled="waiting">{{ recovery ? $t('ui.sendResetLink') : $t('ui.signIn') }}</Button>
        <Button type="button" variant="ghost" class="w-full" @click="recovery = !recovery; error = ''; message = ''">{{ recovery ? $t('ui.backToSignIn') : $t('ui.forgotPassword') }}</Button>
      </form>
      <NuxtLink v-if="error && route.query.next === '/invite'" to="/invite" class="mt-4 inline-block text-sm underline">{{ $t('company.backToInvitation') }}</NuxtLink>
    </template>
  </AuthCard>
</template>
