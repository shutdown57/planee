<script setup lang="ts">
import type { HTMLAttributes } from "vue"
import { Check, Minus } from "@lucide/vue"
import { reactiveOmit } from "@vueuse/core"
import { cn } from "cn"
import { CheckboxIndicator, CheckboxRoot, useForwardPropsEmits, type CheckboxRootEmits, type CheckboxRootProps } from "reka-ui"

const props = withDefaults(defineProps<CheckboxRootProps & { class?: HTMLAttributes["class"] }>(), {
  modelValue: undefined,
})
const emits = defineEmits<CheckboxRootEmits>()
const forwarded = useForwardPropsEmits(reactiveOmit(props, "class"), emits)
</script>

<template>
  <CheckboxRoot
    v-bind="forwarded"
    data-slot="checkbox"
    :class="cn('peer inline-flex size-4 shrink-0 items-center justify-center rounded-sm border border-input bg-background text-primary-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=indeterminate]:border-primary data-[state=indeterminate]:bg-primary', props.class)"
  >
    <CheckboxIndicator data-slot="checkbox-indicator" class="group/checkbox-indicator flex items-center justify-center">
      <Minus class="hidden size-3.5 group-data-[state=indeterminate]/checkbox-indicator:block" aria-hidden="true" />
      <Check class="size-3.5 group-data-[state=indeterminate]/checkbox-indicator:hidden" aria-hidden="true" />
    </CheckboxIndicator>
  </CheckboxRoot>
</template>
