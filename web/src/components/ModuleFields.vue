<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { ModuleField } from '../api/modules'
import { supported, type Draft } from '../features/moduleDraft'
const props = defineProps<{fields:ModuleField[]; prefix:string; aliases?: {name:string; source?:string}[]}>()
const model = defineModel<Draft>({required:true})
const {t} = useI18n()
function update(key:string,event:Event) {
  const control = event.target as HTMLInputElement
  const next = {...model.value}
  if (control.value === '' && control.tagName === 'SELECT') delete next[key]
  else next[key] = control.value
  model.value = next
}
function pickAlias(key:string, event:Event) {
  const control = event.target as HTMLSelectElement
  if (!control.value) return
  model.value = {...model.value, [key]: '${{ secrets.' + control.value + ' }}'}
}
function unset(key:string) {
  const next = {...model.value}
  delete next[key]
  model.value = next
}
</script>
<template>
  <template
    v-for="f in fields"
    :key="f.name"
  >
    <details
      v-if="f.type === 'object'"
      :open="f.required"
    >
      <summary>{{ f.name }} · {{ f.type }} {{ f.required ? t('polish.modules.required') : '' }}</summary>
      <ModuleFields
        v-model="model"
        :prefix="prefix + f.name + '.'"
        :fields="f.properties ?? []"
      />
    </details>
    <div
      v-else
      class="parameter"
    >
      <label>
        <span><code>{{ f.name }}</code> · {{ f.type }}{{ f.item_type ? ' / ' + f.item_type : '' }}
          <strong v-if="f.required">{{ t('polish.modules.required') }}</strong></span>
        <small v-if="f.description">{{ f.description }}</small>
        <small v-if="f.default !== undefined">{{ t('ux.defaultValue') }} · {{ f.default }}</small>
        <small v-if="f.min != null || f.max != null">{{ f.min ?? '…' }} – {{ f.max ?? '…' }}</small>
        <small v-if="f.conflicts">{{ t('ux.conflicts') }} · {{ f.conflicts.join(', ') }}</small>
        <small v-if="f.sensitive || f.type === 'secret' || f.item_type === 'secret'">{{ t('ux.refOnly') }} <code v-text="'${{ secrets.NAME }}'" /></small>
        <select
          v-if="(f.sensitive || f.type === 'secret' || f.item_type === 'secret') && props.aliases?.length"
          class="app-control"
          :aria-label="t('variables.aliasPicker')"
          :value="''"
          @change="pickAlias(prefix+f.name, $event)"
        >
          <option value="">{{ t('variables.aliasPicker') }}</option>
          <option
            v-for="alias in props.aliases"
            :key="alias.name"
            :value="alias.name"
          >{{ alias.name }} · {{ t(alias.source === 'external' ? 'variables.sourceExternal' : 'variables.sourceBuiltin') }}</option>
        </select>
        <select
          v-if="f.enum || f.type === 'boolean'"
          class="app-control"
          :value="model[prefix+f.name] ?? ''"
          @change="update(prefix+f.name,$event)"
        >
          <option value="">—</option>
          <option
            v-for="value in f.enum ?? ['true','false']"
            :key="value"
            :value="value"
          >{{ value }}</option>
        </select>
        <textarea
          v-else-if="f.type === 'array' || f.type === 'string_map'"
          class="app-control"
          :placeholder="t(f.type === 'array' ? 'ux.lines' : 'ux.map')"
          :value="model[prefix+f.name]"
          @input="update(prefix+f.name,$event)"
        />
        <input
          v-else-if="supported.includes(f.type)"
          class="app-control"
          :type="['number','integer'].includes(f.type) ? 'number' : 'text'"
          :min="f.min"
          :max="f.max"
          :step="f.type === 'integer' ? 1 : 'any'"
          autocomplete="off"
          :value="model[prefix+f.name]"
          @input="update(prefix+f.name,$event)"
        >
        <small v-else>{{ t('ux.unsupported') }}</small>
      </label>
      <button
        v-if="model[prefix+f.name] !== undefined"
        class="btn"
        type="button"
        :aria-label="t('ux.reset')+' '+f.name"
        @click="unset(prefix+f.name)"
      >
        ×
      </button>
    </div>
  </template>
</template>
<style scoped>
.parameter { display:flex; align-items:end; gap:4px; padding:6px 0; }
label { flex:1; min-width:0; display:grid; gap:4px; }
small { color:var(--af-muted); }
strong { margin-inline-start:8px; color:var(--af-primary); font-size:12px; }
details { padding:10px; border-inline-start:2px solid var(--af-border); }
summary { cursor:pointer; font-weight:600; }
</style>
