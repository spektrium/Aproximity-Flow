<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import { apiCode } from '../api/identity'
import { listModules, type ModuleDescriptor } from '../api/modules'
import { useIdentityText } from '../composables/identityText'

const { t } = useI18n()
const { errorText } = useIdentityText()
const items = ref<ModuleDescriptor[]>([])
const query = ref('')
const category = ref('all')
const selected = ref('')
const error = ref('')
const ready = ref(false)

const categories = computed(() => {
  const names = new Set(items.value.map(item => item.namespace))
  return ['all', ...Array.from(names).sort()]
})

const visible = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return items.value.filter(item => {
    if (category.value !== 'all' && item.namespace !== category.value) return false
    if (!needle) return true
    return `${item.namespace}.${item.name} ${item.description}`.toLowerCase().includes(needle)
  })
})

const current = computed(() => visible.value.find(item => `${item.namespace}.${item.name}` === selected.value) ?? visible.value[0])

const snippet = computed(() => {
  const item = current.value
  if (!item) return ''
  const lines = [`- uses: ${item.namespace}.${item.name}@1`]
  const required = item.inputs.filter(input => input.required)
  if (required.length) {
    lines.push('  with:')
    for (const input of required) {
      lines.push(`    ${input.name}:`)
    }
  }
  return lines.join('\n')
})

onMounted(() => {
  void load()
})

async function load() {
  error.value = ''
  try {
    const result = await listModules()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items
      selected.value = items.value[0] ? `${items.value[0].namespace}.${items.value[0].name}` : ''
    } else error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    ready.value = true
  }
}

async function copySnippet() {
  if (!snippet.value || !navigator.clipboard) return
  await navigator.clipboard.writeText(snippet.value)
}
</script>

<template>
  <AuthGate>
    <section
      class="page"
      :aria-busy="!ready"
    >
      <header class="page-head">
        <div>
          <p class="caption">
            {{ t('polish.modules.caption') }}
          </p>
          <h1>{{ t('polish.modules.title') }}</h1>
          <p class="summary">
            {{ t('polish.modules.summary') }}
          </p>
        </div>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-if="!ready"
        class="summary"
      >
        {{ t('git.loading') }}
      </p>
      <div
        v-else
        class="modules"
      >
        <div class="panel">
          <label
            class="field"
            for="module-search"
          >
            <span>{{ t('polish.modules.search') }}</span>
            <input
              id="module-search"
              v-model="query"
              type="search"
            >
          </label>
          <div
            class="tabs"
            role="tablist"
          >
            <button
              v-for="name in categories"
              :key="name"
              type="button"
              role="tab"
              :aria-selected="category === name"
              @click="category = name"
            >
              {{ name === 'all' ? t('polish.modules.all') : name }}
            </button>
          </div>
          <p
            v-if="visible.length === 0"
            class="summary"
          >
            {{ t('polish.modules.empty') }}
          </p>
          <ul
            v-else
            class="module-list"
          >
            <li
              v-for="item in visible"
              :key="item.namespace + item.name"
            >
              <button
                type="button"
                :aria-current="current && current.namespace === item.namespace && current.name === item.name ? 'true' : undefined"
                @click="selected = item.namespace + '.' + item.name"
              >
                <strong>{{ item.namespace }}.{{ item.name }}</strong>
                <span>{{ item.version }}</span>
              </button>
            </li>
          </ul>
        </div>
        <article
          v-if="current"
          class="panel"
        >
          <h2>{{ current.namespace }}.{{ current.name }}@{{ current.version }}</h2>
          <p>{{ current.description }}</p>
          <p class="summary">
            {{ t('polish.modules.contexts') }}: {{ current.contexts.join(', ') || '—' }}
          </p>
          <p class="summary">
            {{ t('polish.modules.effect') }}: {{ current.side_effect }}
          </p>
          <h3>{{ t('polish.modules.inputs') }}</h3>
          <ul>
            <li
              v-for="input in current.inputs"
              :key="input.name"
            >
              <code>{{ input.name }}</code>
              {{ input.type }}
              <span v-if="input.required">{{ t('polish.modules.required') }}</span>
              <span v-if="input.sensitive">{{ t('polish.modules.secret') }}</span>
            </li>
          </ul>
          <h3>{{ t('polish.modules.example') }}</h3>
          <pre>{{ snippet }}</pre>
          <button
            type="button"
            @click="copySnippet"
          >
            {{ t('polish.modules.copy') }}
          </button>
        </article>
      </div>
    </section>
  </AuthGate>
</template>

<style scoped>
.modules {
  display: grid;
  grid-template-columns: minmax(16rem, 22rem) minmax(0, 1fr);
  gap: 1rem;
}
.module-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.module-list button {
  display: flex;
  justify-content: space-between;
  width: 100%;
  text-align: start;
}
@media (max-width: 800px) {
  .modules { grid-template-columns: 1fr; }
}
</style>
