<script setup lang="ts">
import { FieldDescription, FieldError } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { parsePersianDate, persianDateText } from '~/lib/persianDate'

const model = defineModel<string>({ required: true })
const props = defineProps<{ id: string; required?: boolean }>()
const { t } = useI18n()
const { calendar, dateLocale } = useCalendarPreference()
const draft = ref('')
const invalid = ref(false)

watch([model, calendar, dateLocale], ([value, selectedCalendar, language]) => {
  if (selectedCalendar !== 'persian') return
  if (parsePersianDate(draft.value) !== value || !value) draft.value = value ? persianDateText(value, language) : ''
  invalid.value = false
}, { immediate: true })

function update(event: Event) {
  const input = event.target as HTMLInputElement
  draft.value = input.value
  const iso = parsePersianDate(draft.value)
  invalid.value = Boolean(draft.value && !iso)
  input.setCustomValidity(invalid.value ? t('ui.invalidDate') : '')
  if (!invalid.value) model.value = iso ?? ''
}
</script>

<template>
  <Input v-if="calendar !== 'persian'" :id="props.id" v-model="model" type="date" :required="required" />
  <div v-else>
    <Input
      :id="props.id"
      :model-value="draft"
      dir="ltr"
      class="text-start"
      :placeholder="$t('ui.persianDatePlaceholder')"
      :required="required"
      :aria-invalid="invalid || undefined"
      :aria-describedby="props.id + '-date-help'"
      @input="update"
    />
    <FieldError v-if="invalid" :id="props.id + '-date-help'" class="mt-1 text-xs">{{ $t('ui.invalidDate') }}</FieldError>
    <FieldDescription v-else :id="props.id + '-date-help'" class="mt-1 text-xs">{{ $t('ui.persianDateHelp') }}</FieldDescription>
  </div>
</template>
