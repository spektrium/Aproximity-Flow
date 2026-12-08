<script setup lang="ts">
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import AppIcon from './AppIcon.vue'

defineProps<{
  label: string
  icon?: string
  size?: 'xs' | 'sm' | 'md' | 'lg'
  disabled?: boolean
  items: { id: string; label: string; icon: string; disabled?: boolean; hint?: string }[]
}>()
defineEmits<{ select: [id: string] }>()
</script>

<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger
      class="icon-button menu-trigger"
      :data-size="size"
      :aria-label="label"
      :title="label"
      :disabled="disabled"
    >
      <AppIcon :name="icon ?? 'dots'" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent
        class="action-menu"
        align="end"
        :side-offset="5"
        :aria-label="label"
      >
        <DropdownMenuItem
          v-for="item in items"
          :key="item.id"
          class="action-menu-item"
          :disabled="item.disabled"
          :title="item.hint"
          @select="$emit('select', item.id)"
        >
          <AppIcon :name="item.icon" />
          <span>{{ item.label }}<small v-if="item.hint">{{ item.hint }}</small></span>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
