<script setup lang="ts">
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '~/components/ui/select'
import { sortDirections, taskSortFields, type TaskSort } from '~/lib/taskSort'

const model = defineModel<TaskSort>({ required: true })
</script>

<template>
  <Select v-model="model">
    <SelectTrigger :aria-label="$t('sort.label')" class="max-w-full">
      <SelectValue />
    </SelectTrigger>
    <SelectContent>
      <SelectItem value="default">{{ $t('sort.defaultOrder') }}</SelectItem>
      <template v-for="field in taskSortFields" :key="field">
        <SelectItem v-for="direction in sortDirections" :key="direction" :value="`${field}-${direction}`">
          {{ $t('sort.option', { field: $t('sort.' + field), direction: $t('sort.' + direction) }) }}
        </SelectItem>
      </template>
    </SelectContent>
  </Select>
</template>
