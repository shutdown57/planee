<script setup lang="ts">
import { Field, FieldLabel } from '~/components/ui/field'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
import { Separator } from '~/components/ui/separator'
definePageMeta({ layout: false })
const { user, loadSession, signOut } = usePlanee()
const company = useCompanyAccount()
const invitation = ref<{ email: string; workspace: string; project: string; existing_account: boolean }>()
const token = ref('')
const name = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
const waiting = ref(true)
const matching = computed(() => invitation.value?.email === user.value?.email)

onMounted(async () => {
  void company.load()
  const kept = takeInvitation()
  token.value = window.location.hash.slice(1) || kept
  if (!token.value) {
    error.value = 'errors.invitationExpired'
    waiting.value = false
    return
  }
  window.history.replaceState(null, '', window.location.pathname)
  try {
    invitation.value = await api('/auth/invite', { method: 'POST', body: { token: token.value } })
  } catch (e) { error.value = errorKey(e) }
  finally { waiting.value = false }
})

// Leaving for the company sign-in page keeps the invitation for the way back.
async function leave(work: () => Promise<void>) {
  busy.value = true
  error.value = ''
  keepInvitation(token.value)
  try { await work() }
  catch (e) { error.value = errorKey(e) }
  finally { busy.value = false }
}

async function accept() {
  busy.value = true
  error.value = ''
  try {
    const result = await api<{ redirect: string }>('/auth/accept-invite', { method: 'POST', body: { token: token.value, name: name.value, password: password.value } })
    await loadSession()
    await navigateTo(result.redirect)
  } catch (e) { error.value = errorKey(e) }
  finally { busy.value = false }
}
</script>

<template>
  <AuthCard :title="invitation ? $t('ui.joinInvitation', { name: isolate(invitation.project || invitation.workspace) }) : $t('ui.projectInvitation')">
    <p v-if="waiting" role="status">{{ $t('ui.checkingInvitation') }}</p>
    <form v-else-if="invitation" class="space-y-4" @submit.prevent="accept">
      <p class="text-sm text-muted-foreground"><i18n-t scope="global" :keypath="invitation.project ? 'ui.invitationForWorkspace' : 'ui.invitationFor'">
        <template #email><strong><bdi>{{ invitation.email }}</bdi></strong></template>
        <template #workspace><bdi>{{ invitation.workspace }}</bdi></template>
      </i18n-t></p>
      <template v-if="user && !matching">
        <p class="text-sm"><i18n-t scope="global" keypath="ui.signedInAs"><template #email><bdi>{{ user.email }}</bdi></template></i18n-t></p>
        <p class="text-sm text-muted-foreground">{{ $t('help.auth.wrongAccount') }}</p>
        <Button type="button" variant="outline" :disabled="busy" @click="leave(() => signOut('/invite'))">{{ $t('ui.signOut') }}</Button>
      </template>
      <template v-else>
        <template v-if="company.enabled.value && !user">
          <Button type="button" class="w-full" :disabled="busy" @click="leave(() => company.open('login', '/invite'))">{{ $t('company.signIn') }}</Button>
          <p class="text-sm text-muted-foreground">{{ $t('company.invitation') }}</p>
          <div class="flex items-center gap-3 text-sm text-muted-foreground"><Separator class="flex-1" />{{ $t('company.orPassword') }}<Separator class="flex-1" /></div>
        </template>
        <Field v-if="!invitation.existing_account" class="gap-2"><FieldLabel for="name">{{ $t('ui.yourName') }}</FieldLabel><Input dir="auto" id="name" v-model="name" autocomplete="name" required /></Field>
        <Field v-if="!matching" class="gap-2"><FieldLabel for="password">{{ invitation.existing_account ? $t('ui.yourPassword') : $t('ui.createAPassword') }}</FieldLabel><Input dir="ltr" id="password" v-model="password" type="password" :minlength="invitation.existing_account ? undefined : 12" :autocomplete="invitation.existing_account ? 'current-password' : 'new-password'" required /></Field>
        <Button type="submit" :variant="company.enabled.value && !user ? 'outline' : 'default'" :disabled="busy" class="w-full">{{ $t('ui.acceptInvitation') }}</Button>
      </template>
    </form>
    <FeedbackAlert v-if="error" class="mt-3">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <p v-if="!invitation && error === 'errors.invitationExpired'" class="mt-3 text-sm text-muted-foreground">{{ $t('help.auth.invitationLink') }}</p>
    <NuxtLink v-if="!invitation && !waiting" to="/login" class="mt-4 inline-block text-sm underline">{{ $t('ui.backToSignIn') }}</NuxtLink>
  </AuthCard>
</template>
