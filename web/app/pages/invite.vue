<script setup lang="ts">
import { Field, FieldLabel } from '~/components/ui/field'
import { Button } from '~/components/ui/button'
import { Input } from '~/components/ui/input'
definePageMeta({ layout: false })
const { user, loadSession } = usePlanee()
const invitation = ref<{ email: string; workspace: string; project: string; existing_account: boolean }>()
const token = ref('')
const name = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
const waiting = ref(true)
const matching = computed(() => invitation.value?.email === user.value?.email)

onMounted(async () => {
  token.value = window.location.hash.slice(1)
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

async function signOut() {
  await api('/auth/logout', { method: 'POST' })
  await loadSession()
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
        <Button type="button" variant="outline" @click="signOut">{{ $t('ui.signOut') }}</Button>
      </template>
      <template v-else>
        <Field v-if="!invitation.existing_account" class="gap-2"><FieldLabel for="name">{{ $t('ui.yourName') }}</FieldLabel><Input dir="auto" id="name" v-model="name" autocomplete="name" required /></Field>
        <Field v-if="!matching" class="gap-2"><FieldLabel for="password">{{ invitation.existing_account ? $t('ui.yourPassword') : $t('ui.createAPassword') }}</FieldLabel><Input dir="ltr" id="password" v-model="password" type="password" :minlength="invitation.existing_account ? undefined : 12" :autocomplete="invitation.existing_account ? 'current-password' : 'new-password'" required /></Field>
        <Button type="submit" :disabled="busy" class="w-full">{{ $t('ui.acceptInvitation') }}</Button>
      </template>
    </form>
    <FeedbackAlert v-if="error" class="mt-3">{{ $t(error, $t('errors.generic')) }}</FeedbackAlert>
    <p v-if="!invitation && error === 'errors.invitationExpired'" class="mt-3 text-sm text-muted-foreground">{{ $t('help.auth.invitationLink') }}</p>
    <NuxtLink v-if="!invitation && !waiting" to="/login" class="mt-4 inline-block text-sm underline">{{ $t('ui.backToSignIn') }}</NuxtLink>
  </AuthCard>
</template>
