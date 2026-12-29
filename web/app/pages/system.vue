<script setup lang="ts">
import { Building2, Globe, Network } from '@lucide/vue'
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardHeader } from '~/components/ui/card'
import { Checkbox } from '~/components/ui/checkbox'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { Skeleton } from '~/components/ui/skeleton'
import { Textarea } from '~/components/ui/textarea'
import type { SystemSettings } from '~/lib/types'

type Section = 'address' | 'sso' | 'proxies'

// The field that each refusal is about. Any other problem is shown below the form.
const problemFields: Record<string, string> = {
  invalidAddress: 'address', invalidProxies: 'proxies', invalidIssuer: 'issuer', ssoCheckFailed: 'issuer',
  invalidClientID: 'client-id', ssoClientRefused: 'client-secret', secretRequired: 'client-secret',
}

const { user, loadSession, signOut } = usePlanee()
const { load: loadCompanyAccount } = useCompanyAccount()
const { locale } = useI18n()
const settings = ref<SystemSettings>()
const error = ref('')
const busy = ref<Section>()
const saved = ref<Section>()
const failure = ref<{ section: Section; text: string; field?: string }>()
const changedElsewhere = ref(false)
const leaving = ref(false)
const confirming = ref(false)
const copied = ref('')
const address = ref('')
const proxies = ref('')
const sso = reactive({ enabled: false, issuer: '', clientId: '', secret: '' })
const heading = useTemplateRef<HTMLHeadingElement>('heading')
const ssoSave = useTemplateRef<HTMLElement>('ssoSave')
const allowed = computed(() => user.value?.platform_admin)
const locked = computed(() => !settings.value?.recent_sign_in)
const count = (value: number) => new Intl.NumberFormat(locale.value).format(value)

// What the browser would open: people often leave out https:// or add a final slash.
function asOrigin(value: string) {
  const text = value.trim()
  if (!text) return ''
  try {
    const url = new URL(/^[a-z][a-z\d+.-]*:\/\//i.test(text) ? text : 'https://' + text)
    return url.pathname === '/' && !url.search && !url.hash && !url.username ? url.origin : text
  } catch { return text }
}

function asIssuer(value: string) {
  const text = value.trim().replace(/\/+$/, '')
  return !text || /^[a-z][a-z\d+.-]*:\/\//i.test(text) ? text : 'https://' + text
}

const newProvider = computed(() => !!settings.value?.sso.issuer && asIssuer(sso.issuer) !== settings.value.sso.issuer)
const secretKept = computed(() => !!settings.value?.sso.secret_saved && !newProvider.value && sso.clientId.trim() === settings.value.sso.client_id)

function show(value: SystemSettings, section?: Section) {
  settings.value = value
  if (!section || section === 'address') address.value = value.public_address
  if (!section || section === 'proxies') proxies.value = value.trusted_proxies.map(item => item.replace(/\/(32|128)$/, '')).join('\n')
  if (!section || section === 'sso') Object.assign(sso, { enabled: value.sso.enabled, issuer: value.sso.issuer, clientId: value.sso.client_id, secret: '' })
}

function fail(cause: unknown) {
  // The host can revoke Platform Admin at any time. Reload the session so the menu and page follow.
  if (cause instanceof RequestError && cause.code === 'forbidden') void loadSession()
  return errorKey(cause)
}

async function load() {
  error.value = ''
  failure.value = saved.value = undefined
  changedElsewhere.value = false
  try { show(await api<SystemSettings>('/admin/system-settings')) }
  catch (cause) { error.value = fail(cause) }
}

async function save(section: Section, body: object) {
  if (busy.value || !settings.value) return
  busy.value = section
  failure.value = saved.value = undefined
  changedElsewhere.value = false
  try {
    show(await api<SystemSettings>('/admin/system-settings/' + section, { method: 'PUT', body: { version: settings.value.version, ...body } }), section)
    saved.value = section
    if (section === 'sso') void loadCompanyAccount()
  } catch (cause) {
    const code = cause instanceof RequestError ? cause.code ?? '' : ''
    if (code === 'signInAgain') settings.value.recent_sign_in = false
    changedElsewhere.value = code === 'settingsChanged'
    failure.value = { section, text: fail(cause), field: problemFields[code] }
  } finally { busy.value = undefined }
  await nextTick()
  if (failure.value?.field) document.getElementById(failure.value.field)?.focus()
}

function askOrSaveSSO() {
  if ((settings.value?.sso.enabled && !sso.enabled) || (sso.enabled && newProvider.value)) confirming.value = true
  else saveSSO()
}

function saveSSO() {
  confirming.value = false
  void save('sso', { enabled: sso.enabled, issuer: asIssuer(sso.issuer), client_id: sso.clientId, client_secret: sso.secret })
}

async function signInAgain() {
  leaving.value = true
  try { await signOut('/login?local=1&next=/system') }
  catch (cause) { error.value = fail(cause); leaving.value = false }
}

async function copy(name: string, value: string) {
  try { await navigator.clipboard.writeText(value); copied.value = name }
  catch { copied.value = '' }
}

const problemOf = (field: string) => failure.value?.field === field ? failure.value.text : ''
const describe = (...ids: (string | false)[]) => ids.filter(Boolean).join(' ') || undefined

watch(allowed, value => { if (value) void load() }, { immediate: true })
onMounted(() => heading.value?.focus({ preventScroll: true }))
</script>

<template>
  <div class="page-content max-w-4xl">
    <div class="page-heading">
      <div>
        <h1 ref="heading" tabindex="-1" class="page-title w-fit min-w-0 break-words">{{ $t('system.title') }}</h1>
        <p class="page-subtitle">{{ $t('system.subtitle') }}</p>
      </div>
      <ContextHelp topic="permissions" section="system" />
    </div>
    <EmptyState v-if="!allowed" :title="$t('errors.forbidden')" :description="$t('system.adminsOnly')" />
    <div v-else class="space-y-4">
      <LoadFailure v-if="error" :error="error" @retry="load" />
      <Card v-if="!settings && !error" class="gap-3 p-4 shadow-none" role="status">
        <span class="text-sm text-muted-foreground">{{ $t('system.loading') }}</span>
        <Skeleton v-for="row in 3" :key="row" class="h-10 w-full motion-reduce:animate-none" aria-hidden="true" />
      </Card>
      <template v-if="settings">
        <FeedbackAlert v-if="locked" variant="default" role="status">
          <p>{{ $t('system.signInAgainFirst') }}</p>
          <Button type="button" variant="outline" class="mt-2 min-h-11" :disabled="leaving" @click="signInAgain">{{ $t('system.signInAgain') }}</Button>
        </FeedbackAlert>

        <Card as="section" class="gap-4 p-4 shadow-none sm:p-6" aria-labelledby="address-title">
          <CardHeader class="gap-1 px-0">
            <h2 id="address-title" class="flex items-center gap-2.5 font-semibold"><Globe :size="18" class="shrink-0 text-primary" aria-hidden="true" /> {{ $t('system.address.title') }}</h2>
            <p class="max-w-prose text-sm text-muted-foreground">{{ $t('system.address.description') }}</p>
          </CardHeader>
          <CardContent class="px-0">
            <form @submit.prevent="save('address', { address: asOrigin(address) })">
              <fieldset :disabled="locked || !!busy" class="min-w-0 space-y-4">
                <Field class="gap-2" :data-invalid="!!problemOf('address')">
                  <FieldLabel for="address">{{ $t('system.address.label') }}</FieldLabel>
                  <Input id="address" v-model="address" dir="ltr" inputmode="url" autocomplete="off" spellcheck="false" maxlength="300" :placeholder="settings.installation_address" :aria-invalid="!!problemOf('address')" :aria-describedby="describe('address-hint', !!problemOf('address') && 'address-error')" />
                  <FieldDescription id="address-hint" class="[overflow-wrap:anywhere]">
                    <i18n-t keypath="system.address.hint" scope="global"><template #address><bdi dir="ltr">{{ settings.installation_address }}</bdi></template></i18n-t>
                  </FieldDescription>
                  <FieldError v-if="problemOf('address')" id="address-error">{{ $t(problemOf('address')) }}</FieldError>
                </Field>
                <Button type="submit" class="min-h-11">{{ $t(busy === 'address' ? 'system.saving' : 'system.address.save') }}</Button>
              </fieldset>
              <div v-if="saved === 'address'" role="status" class="mt-3 text-sm text-primary [overflow-wrap:anywhere]">
                {{ $t('system.saved') }}
                <a v-if="settings.public_address" :href="settings.public_address" target="_blank" rel="noopener" class="underline underline-offset-4">{{ $t('system.address.check') }}</a>
              </div>
            </form>
          </CardContent>
        </Card>

        <Card as="section" class="gap-4 p-4 shadow-none sm:p-6" aria-labelledby="sso-title">
          <CardHeader class="gap-1 px-0">
            <h2 id="sso-title" class="flex items-center gap-2.5 font-semibold"><Building2 :size="18" class="shrink-0 text-primary" aria-hidden="true" /> {{ $t('system.sso.title') }}</h2>
            <p class="max-w-prose text-sm text-muted-foreground">{{ $t('system.sso.description') }}</p>
          </CardHeader>
          <CardContent class="px-0">
            <FeedbackAlert v-if="!settings.sso.key_available" class="mb-4" role="status">{{ $t('system.sso.noKey') }}</FeedbackAlert>
            <FeedbackAlert v-else-if="settings.sso.enabled && !settings.sso.secret_saved" class="mb-4" role="status">{{ $t('system.sso.unreadable') }}</FeedbackAlert>
            <form @submit.prevent="askOrSaveSSO">
              <fieldset :disabled="locked || !!busy" class="min-w-0 space-y-4">
                <div class="flex min-h-11 items-center gap-2.5">
                  <Checkbox id="sso-enabled" v-model="sso.enabled" :disabled="locked || !!busy || (!settings.sso.key_available && !settings.sso.enabled)" />
                  <FieldLabel for="sso-enabled">{{ $t('system.sso.enable') }}</FieldLabel>
                </div>
                <template v-if="sso.enabled">
                  <div class="space-y-4 rounded-md border p-4">
                    <p class="text-sm text-muted-foreground">{{ $t('system.sso.register') }}</p>
                    <Field v-for="item in [{ name: 'redirect', value: settings.sso.redirect_url }, { name: 'logout', value: settings.sso.logout_url }]" :key="item.name" class="gap-2">
                      <FieldLabel :for="'sso-' + item.name">{{ $t('system.sso.' + item.name) }}</FieldLabel>
                      <div class="flex flex-wrap gap-2">
                        <Input :id="'sso-' + item.name" :model-value="item.value" dir="ltr" readonly class="min-w-0 flex-[1_1_14rem]" />
                        <Button type="button" variant="outline" class="min-h-11 sm:min-h-9" :aria-label="$t('system.sso.copyNamed', { name: $t('system.sso.' + item.name) })" @click="copy(item.name, item.value)">{{ $t(copied === item.name ? 'agents.copied' : 'system.sso.copy') }}</Button>
                      </div>
                    </Field>
                  </div>
                  <Field class="gap-2" :data-invalid="!!problemOf('issuer')">
                    <FieldLabel for="issuer">{{ $t('system.sso.issuer') }}</FieldLabel>
                    <Input id="issuer" v-model="sso.issuer" dir="ltr" inputmode="url" autocomplete="off" spellcheck="false" maxlength="300" placeholder="https://sso.example.com" required :aria-invalid="!!problemOf('issuer')" :aria-describedby="describe(!!problemOf('issuer') && 'issuer-error')" />
                    <FieldError v-if="problemOf('issuer')" id="issuer-error">{{ $t(problemOf('issuer')) }}</FieldError>
                  </Field>
                  <Field class="gap-2" :data-invalid="!!problemOf('client-id')">
                    <FieldLabel for="client-id">{{ $t('system.sso.clientId') }}</FieldLabel>
                    <Input id="client-id" v-model="sso.clientId" dir="ltr" autocomplete="off" spellcheck="false" maxlength="200" required :aria-invalid="!!problemOf('client-id')" :aria-describedby="describe(!!problemOf('client-id') && 'client-id-error')" />
                    <FieldError v-if="problemOf('client-id')" id="client-id-error">{{ $t(problemOf('client-id')) }}</FieldError>
                  </Field>
                  <Field class="gap-2" :data-invalid="!!problemOf('client-secret')">
                    <FieldLabel for="client-secret">{{ $t('system.sso.secret') }}</FieldLabel>
                    <Input id="client-secret" v-model="sso.secret" type="password" dir="ltr" autocomplete="new-password" maxlength="1000" :required="!secretKept" :aria-invalid="!!problemOf('client-secret')" :aria-describedby="describe('client-secret-hint', !!problemOf('client-secret') && 'client-secret-error')" />
                    <FieldDescription id="client-secret-hint">{{ $t(secretKept ? 'system.sso.secretSaved' : 'system.sso.secretHint') }}</FieldDescription>
                    <FieldError v-if="problemOf('client-secret')" id="client-secret-error">{{ $t(problemOf('client-secret')) }}</FieldError>
                  </Field>
                </template>
                <div ref="ssoSave"><Button type="submit" class="min-h-11">{{ $t(busy === 'sso' ? 'system.saving' : 'system.sso.save') }}</Button></div>
              </fieldset>
              <p v-if="saved === 'sso'" role="status" class="mt-3 text-sm text-primary">{{ $t(settings.sso.enabled ? 'system.sso.savedOn' : 'system.sso.savedOff') }}</p>
            </form>
          </CardContent>
        </Card>

        <Card as="section" class="gap-4 p-4 shadow-none sm:p-6" aria-labelledby="proxies-title">
          <CardHeader class="gap-1 px-0">
            <h2 id="proxies-title" class="flex items-center gap-2.5 font-semibold"><Network :size="18" class="shrink-0 text-primary" aria-hidden="true" /> {{ $t('system.proxies.title') }}</h2>
            <p class="max-w-prose text-sm text-muted-foreground">{{ $t('system.proxies.description') }}</p>
          </CardHeader>
          <CardContent class="px-0">
            <form @submit.prevent="save('proxies', { proxies: proxies.split(/[\s,،]+/).filter(Boolean) })">
              <fieldset :disabled="locked || !!busy" class="min-w-0 space-y-4">
                <Field class="gap-2" :data-invalid="!!problemOf('proxies')">
                  <FieldLabel for="proxies">{{ $t('system.proxies.label') }}</FieldLabel>
                  <Textarea id="proxies" v-model="proxies" dir="ltr" rows="3" autocomplete="off" spellcheck="false" maxlength="1000" placeholder="192.0.2.43" :aria-invalid="!!problemOf('proxies')" :aria-describedby="describe('proxies-hint', !!problemOf('proxies') && 'proxies-error')" />
                  <FieldDescription id="proxies-hint">{{ $t('system.proxies.hint') }}</FieldDescription>
                  <FieldError v-if="problemOf('proxies')" id="proxies-error">{{ $t(problemOf('proxies')) }}</FieldError>
                </Field>
                <Button type="submit" class="min-h-11">{{ $t(busy === 'proxies' ? 'system.saving' : 'system.proxies.save') }}</Button>
              </fieldset>
              <p v-if="saved === 'proxies'" role="status" class="mt-3 text-sm text-primary">{{ $t('system.saved') }}</p>
            </form>
          </CardContent>
        </Card>

        <FeedbackAlert v-if="failure && !failure.field">
          <p>{{ $t(failure.text, $t('errors.generic')) }}</p>
          <Button v-if="changedElsewhere" type="button" variant="outline" class="mt-2 min-h-11" @click="load">{{ $t('system.reload') }}</Button>
        </FeedbackAlert>
        <p class="text-sm text-muted-foreground">{{ $t('system.history') }} <NuxtLink to="/users" class="text-primary underline underline-offset-4">{{ $t('users.title') }}</NuxtLink></p>
      </template>
    </div>

    <AlertDialog v-model:open="confirming">
      <AlertDialogContent v-if="settings" @close-auto-focus="event => { event.preventDefault(); ssoSave?.querySelector('button')?.focus() }">
        <AlertDialogHeader>
          <AlertDialogTitle>{{ $t(sso.enabled ? 'system.sso.confirmChange' : 'system.sso.confirmOff') }}</AlertDialogTitle>
          <AlertDialogDescription>{{ $t(sso.enabled ? 'system.sso.explainChange' : 'system.sso.explainOff') }}</AlertDialogDescription>
        </AlertDialogHeader>
        <ul class="list-disc space-y-1 ps-5 text-sm">
          <li>{{ $t('system.sso.connected', { count: count(settings.sso.connected) }) }}</li>
          <li>{{ $t('system.sso.withoutPassword', { count: count(settings.sso.without_password) }) }}</li>
        </ul>
        <p v-if="settings.sso.without_password" class="text-sm">{{ $t('system.sso.resetAdvice') }}</p>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('ui.cancel') }}</AlertDialogCancel>
          <AlertDialogAction @click="saveSSO">{{ $t(sso.enabled ? 'system.sso.change' : 'system.sso.turnOff') }}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </div>
</template>
