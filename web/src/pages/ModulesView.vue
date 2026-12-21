<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ModuleBuilder from '../components/ModuleBuilder.vue'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import AppButton from '../components/AppButton.vue'
import { apiCode } from '../api/identity'
import { listModules, type ModuleDescriptor } from '../api/modules'
import { useIdentityText } from '../composables/identityText'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { errorText } = useIdentityText()
const items = ref<ModuleDescriptor[]>([])
const query = ref('')
const category = ref('all')
const selected = computed(() => route.query.module)
watch(selected, name => {
  if (!visible.value.some(item => item.namespace+'.'+item.name === name)) {
    query.value = ''
    category.value = 'all'
  }
})
function select(name:string) {
  void router.push({query:{...route.query,module:name}})
}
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
    return `${item.namespace}.${item.name} ${item.description} ${JSON.stringify(item.inputs)}`.toLowerCase().includes(needle)
  })
})

const current = computed(() => visible.value.find(item => `${item.namespace}.${item.name}` === selected.value) ?? visible.value[0])

onMounted(() => {
  void load()
})

async function load() {
  ready.value = false
  error.value = ''
  try {
    const result = await listModules()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      items.value = result.body.items
    } else error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    ready.value = true
  }
}

</script>

<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="!ready"
    >
      <PageHeader
        :title="t('polish.modules.title')"
        :summary="t('polish.modules.summary')"
      />
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
        <AppButton
          variant="secondary"
          @click="load"
        >
          {{ t('status.refresh') }}
        </AppButton>
      </p>
      <p
        v-if="!ready"
        class="summary"
      >
        {{ t('git.loading') }}
      </p>
      <div
        v-else-if="!error"
        class="modules"
      >
        <div class="card module-catalog">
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
          <label class="field">
            <span>{{ t('ux.category') }} · {{ visible.length }} / {{ items.length }}</span>
            <select
              v-model="category"
              class="app-control"
            >
              <option
                v-for="name in categories"
                :key="name"
                :value="name"
              >
                {{ name === 'all' ? t('polish.modules.all') : name }} ({{ name === 'all' ? items.length : items.filter(item => item.namespace === name).length }})
              </option>
            </select>
          </label>
          <p
            v-if="visible.length === 0"
            class="summary"
          >
            {{ t('polish.modules.empty') }}
            <AppButton
              variant="secondary"
              @click="category='all';query=''"
            >
              {{ t('ux.reset') }}
            </AppButton>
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
                @click="select(item.namespace + '.' + item.name)"
              >
                <strong>{{ item.namespace }}.{{ item.name }}</strong>
                <span>{{ item.version }}</span>
              </button>
            </li>
          </ul>
        </div>
        <ModuleBuilder
          v-if="current"
          :key="current.namespace+'.'+current.name"
          :item="current"
          :catalog="items"
        />
      </div>
    </section>
  </AuthGate>
</template>

<style scoped>
.modules {
  display: grid;
  grid-template-columns: minmax(16rem, 20rem) minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}
.module-list {
  list-style: none;
  margin: 8px 0 0;
  padding: 0;
  max-height: min(54vh, 640px);
  overflow: auto;
}
.module-list button {
  display: flex;
  justify-content: space-between;
  width: 100%;
  text-align: start;
  gap: 8px;
  min-height: 36px;
  padding: 6px 8px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--af-text);
  cursor: pointer;
  overflow-wrap: anywhere;
}
.module-list button[aria-current="true"] { background:var(--af-tint); color:var(--af-primary); }
.module-list button:hover { background:var(--af-subtle); }
@media (max-width: 900px) {
  .module-list { max-height: 10rem; }
  .modules { grid-template-columns: minmax(0, 1fr); }
}
</style>
