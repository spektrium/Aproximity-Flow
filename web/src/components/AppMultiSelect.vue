<script setup lang="ts">
import {
  ComboboxAnchor, ComboboxContent, ComboboxEmpty, ComboboxInput, ComboboxItem,
  ComboboxItemIndicator, ComboboxPortal, ComboboxRoot, ComboboxTrigger, ComboboxViewport,
} from 'reka-ui'
import AppIcon from './AppIcon.vue'

type Option = string | { value: string; label: string }
const props = defineProps<{ id: string; label: string; options: Option[]; disabled?: boolean }>()
const selected = defineModel<string[]>({ required: true })

function optionValue(option: Option) {
  return typeof option === 'string' ? option : option.value
}
function optionLabel(option: Option) {
  return typeof option === 'string' ? option : option.label
}
function selectedLabel(value: string) {
  const match = props.options.find(option => optionValue(option) === value)
  return match ? optionLabel(match) : value
}
</script>

<template>
  <ComboboxRoot
    v-model="selected"
    multiple
    open-on-click
    :disabled="disabled"
    class="multi-select"
  >
    <ComboboxAnchor class="app-control multi-select-control">
      <ComboboxInput
        :id="id"
        :placeholder="$t('selection.search')"
      />
      <ComboboxTrigger
        type="button"
        class="icon-button"
        :aria-label="label"
      >
        <AppIcon name="down" />
      </ComboboxTrigger>
    </ComboboxAnchor>
    <ul
      v-if="selected.length"
      class="multi-select-values"
      :aria-label="label"
    >
      <li
        v-for="value in selected"
        :key="value"
      >
        {{ selectedLabel(value) }}
      </li>
    </ul>
    <ComboboxPortal>
      <ComboboxContent
        class="selection-popover"
        position="popper"
        :side-offset="4"
        :collision-padding="8"
      >
        <ComboboxViewport>
          <ComboboxEmpty class="selection-empty">
            {{ $t('selection.empty') }}
          </ComboboxEmpty>
          <ComboboxItem
            v-for="option in options"
            :key="optionValue(option)"
            :value="optionValue(option)"
            class="selection-option"
          >
            <span>{{ optionLabel(option) }}</span>
            <ComboboxItemIndicator><AppIcon name="check" /></ComboboxItemIndicator>
          </ComboboxItem>
        </ComboboxViewport>
      </ComboboxContent>
    </ComboboxPortal>
  </ComboboxRoot>
</template>
