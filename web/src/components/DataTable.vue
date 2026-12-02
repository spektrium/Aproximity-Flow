<script setup lang="ts">
import { RouterLink } from 'vue-router'
import StatusBadge from './StatusBadge.vue'

defineProps<{
  columns: { key: string; label: string }[]
  rows: { id: string; href?: string; cells: Record<string, string> }[]
  linkKey?: string
}>()
</script>

<template>
  <div class="table-wrap panel">
    <table>
      <thead>
        <tr>
          <th
            v-for="column in columns"
            :key="column.key"
            scope="col"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="row in rows"
          :key="row.id"
        >
          <td
            v-for="column in columns"
            :key="column.key"
          >
            <StatusBadge
              v-if="column.key === 'status' || column.key === 'state'"
              :status="row.cells[column.key] ?? ''"
            />
            <RouterLink
              v-else-if="column.key === linkKey && row.href"
              :to="row.href"
            >
              {{ row.cells[column.key] }}
            </RouterLink>
            <template v-else>
              {{ row.cells[column.key] }}
            </template>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
