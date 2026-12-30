<script setup lang="ts">
import { computed } from 'vue'
import {
  SelectContent, SelectItem, SelectItemIndicator, SelectItemText, SelectPortal,
  SelectRoot, SelectTrigger, SelectValue,
} from 'reka-ui'
import AppIcon from './AppIcon.vue'

const empty = '__empty__'
const props = defineProps<{
  modelValue: string
  label: string
  options: { value: string; label: string }[]
  id?: string
  disabled?: boolean
  liveLabel?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const selected = computed({
  get: () => props.modelValue || empty,
  set: (value: string) => emit('update:modelValue', value === empty ? '' : value),
})
const items = computed(() => props.options.map(item => ({ ...item, value: item.value || empty })))
</script>

<template>
  <SelectRoot
    v-model="selected"
    :disabled="disabled"
  >
    <SelectTrigger
      :id="id"
      type="button"
      class="app-control app-select"
      :aria-label="label"
      :disabled="disabled"
    >
      <!-- Reka caches item text on registration. A live attempt can change
           status without changing its ID or reopening the list. -->
      <SelectValue v-if="liveLabel">
        {{ items.find(item => item.value === selected)?.label }}
      </SelectValue>
      <SelectValue v-else />
      <AppIcon
        name="down"
        :size="13"
      />
    </SelectTrigger>
    <SelectPortal>
      <SelectContent
        class="app-select-panel"
        position="popper"
        :side-offset="4"
      >
        <!-- Reka's SelectViewport injects an inline stylesheet blocked by the
             production CSP. Popper positioning uses the panel as its anchor. -->
        <div
          class="app-select-viewport"
          role="presentation"
        >
          <SelectItem
            v-for="item in items"
            :key="item.value"
            class="app-select-option"
            :value="item.value"
          >
            <SelectItemText>{{ item.label }}</SelectItemText>
            <SelectItemIndicator>
              <AppIcon
                name="check"
                :size="13"
              />
            </SelectItemIndicator>
          </SelectItem>
        </div>
      </SelectContent>
    </SelectPortal>
  </SelectRoot>
</template>
