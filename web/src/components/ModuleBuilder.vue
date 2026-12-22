<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { ModuleDescriptor } from '../api/modules'
import { apiCode, listProjects, type Project } from '../api/identity'
import { lintPipeline } from '../api/compiler'
import { listVariables, type ProjectVariable } from '../api/variables'
import { useSessionStore } from '../stores/session'
import { useWorkspaceStore } from '../stores/workspace'
import { useIdentityText } from '../composables/identityText'
import { moduleDraft, type Draft } from '../features/moduleDraft'
import { stageStep, clearStep } from '../features/stepTransfer'
import AppButton from './AppButton.vue'
import ModuleFields from './ModuleFields.vue'

const props = defineProps<{item:ModuleDescriptor;catalog:ModuleDescriptor[]}>()
const { t } = useI18n()
const { errorText } = useIdentityText()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const workspace = useWorkspaceStore()
const values = ref<Draft>({})
const nestedName = ref('')
const nestedValues = ref<Draft>({})
const remote = computed(() => props.catalog.filter(entry => entry.namespace !== 'ssh' && entry.contexts?.includes('ssh')))
const nested = computed(() => remote.value.find(entry => entry.namespace+'.'+entry.name === nestedName.value))
watch(nestedName,()=>{ nestedValues.value = {} },{flush:'sync'})
const result = computed(() => moduleDraft(props.item,values.value,nested.value ? {item:nested.value,draft:nestedValues.value} : undefined))
const highlighted = computed(() => result.value.snippet.split('\n').map(line => {
  const key = line.match(/^[ -]*[\w.-]+:/)?.[0] ?? ''
  return {key, text:line.slice(key.length)}
}))
const defaults = computed(() => props.item.inputs.filter(f => !f.required))
const copyStatus = ref('')
const projects = ref<Project[]>([])
const target = ref('')
const checking = ref(false)
const feedback = ref('')
const loadError = ref('')
const aliases = ref<ProjectVariable[]>([])
const exampleFiles = import.meta.glob('../../../examples/v3/*.yaml',{query:'?raw',import:'default',eager:true}) as Record<string,string>
const examples = computed(() => props.item.examples?.length ? props.item.examples :
  Object.values(exampleFiles).filter(text => text.includes('uses: '+props.item.namespace+'.'+props.item.name+'@'+props.item.version.split('.')[0]+'\n')))
const facts = computed(() => ({
  capabilities:props.item.capabilities?.join(', '),tools:props.item.executables?.join(', '),
  network:props.item.network,retry:props.item.retry_safe,timeout:props.item.timeout,
  privilege:props.item.privilege,filesystem:props.item.filesystem,
}))
const showTargets = ref(false)
let revision = 0
watch([result,target],()=>{ revision++; feedback.value = copyStatus.value = ''; checking.value = false },{flush:'sync'})
let projectRequest = 0
watch(() => [workspace.selected, route.query.project], async () => {
  const projectID = typeof route.query.project === 'string' ? route.query.project : ''
  aliases.value = []
  if (!projectID) return
  try {
    const result = await listVariables(projectID)
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      aliases.value = result.body.items.filter(item => item.protected || item.kind === 'secret')
    }
  } catch {
    aliases.value = []
  }
}, { immediate: true })
watch(() => workspace.selected, () => {
  // A project deep link may finish resolving its organization after the picker opens.
  const reopen = showTargets.value && !!route.query.project
  projectRequest++
  target.value = ''
  projects.value = []
  loadError.value = ''
  showTargets.value = false
  revision++
  if (reopen) void choose()
})
async function choose() {
  if (showTargets.value || !workspace.ready) return
  const request = ++projectRequest
  showTargets.value = true
  loadError.value = ''
  const scope = workspace.selected
  try {
    const response = await listProjects()
    if (request !== projectRequest || scope !== workspace.selected) return
    if (response.status !== 200) { loadError.value = errorText(apiCode(response.body)||'unknown'); return }
    projects.value = response.body.items.filter(p => p.organization_id === scope && p.permissions?.includes('pipeline.write'))
    target.value = projects.value.find(p => p.id === route.query.project)?.id ?? ''
    if (!projects.value.length) loadError.value = t('compiler.readOnly')
  } catch {
    if (request === projectRequest && scope === workspace.selected) loadError.value = errorText('network')
  }
}
async function validate() {
  if (!target.value || checking.value || result.value.issues.length) return
  const request = ++revision
  checking.value = true
  feedback.value = ''
  try {
    const response = await lintPipeline(session.csrf,target.value,result.value.document)
    if (request !== revision) return
    feedback.value = response.status === 200 && response.body.snapshot ? t('ux.validated') : errorText(apiCode(response.body)||'unknown')
  } catch {
    if (request === revision) feedback.value = errorText('network')
  } finally {
    if (request === revision) checking.value = false
  }
}
async function transfer() {
  if (!session.user || !target.value || result.value.issues.length) return
  stageStep(session.user.id,target.value,result.value.snippet)
  try { await router.push({name:'configuration',query:{project:target.value}}) }
  finally { clearStep() }
}
async function copy() {
  const text = result.value.snippet
  try {
    await navigator.clipboard.writeText(text)
    if (text === result.value.snippet) copyStatus.value = t('redesign.copied')
  } catch { copyStatus.value = t('redesign.copyError') }
}
</script>

<template>
  <article class="card module-details">
    <h2>{{ item.namespace }}.{{ item.name }}@{{ item.version }}</h2>
    <strong v-if="item.deprecated">{{ t('ux.deprecated') }}</strong>
    <p>{{ item.description }}</p>
    <p class="caption">
      {{ t('polish.modules.contexts') }} · {{ item.contexts?.join(', ') || '—' }} · {{ t('polish.modules.effect') }} · {{ item.side_effect }}
    </p>
    <details>
      <summary>{{ t('ux.requirements') }}</summary>
      <dl class="facts">
        <div
          v-for="(value,name) in facts"
          :key="name"
        >
          <dt>{{ t('ux.' + name) }}</dt>
          <dd>{{ typeof value === 'boolean' ? t(value ? 'status.yes' : 'status.no') : value || '—' }}</dd>
        </div>
      </dl>
    </details>
    <details v-if="item.outputs?.length">
      <summary>{{ t('ux.outputs') }} · {{ item.outputs.length }}</summary>
      <p
        v-for="out in item.outputs"
        :key="out.name"
      >
        <code>{{ out.name }}</code> · {{ out.type }} {{ out.description }}
      </p>
    </details>
    <details v-if="examples.length">
      <summary>{{ t('ux.examples') }} · v3</summary>
      <pre
        v-for="example in examples"
        :key="example"
      >{{ example }}</pre>
    </details>
    <div class="builder">
      <section>
        <h3>{{ t('polish.modules.inputs') }}</h3>
        <ModuleFields
          v-model="values"
          prefix=""
          :fields="item.inputs.filter(f=>f.required)"
          :aliases="aliases"
        />
        <details
          v-if="defaults.length"
          :open="!item.inputs.some(f=>f.required)"
        >
          <summary>{{ t('ux.options') }} · {{ defaults.length }}</summary>
          <ModuleFields
            v-model="values"
            prefix=""
            :fields="defaults"
            :aliases="aliases"
          />
        </details>
        <section v-if="item.namespace === 'ssh' && item.name === 'session'">
          <label>{{ t('ux.child') }}
            <select
              v-model="nestedName"
              class="app-control"
            >
              <option value="">—</option>
              <option
                v-for="entry in remote"
                :key="entry.namespace+'.'+entry.name"
                :value="entry.namespace+'.'+entry.name"
              >{{ entry.namespace }}.{{ entry.name }}</option>
            </select>
          </label>
          <ModuleFields
            v-if="nested"
            v-model="nestedValues"
            prefix=""
            :fields="nested.inputs"
            :aliases="aliases"
          />
        </section>
      </section>
      <section>
        <h3>YAML</h3>
        <pre><template
v-for="(line,i) in highlighted"
                       :key="i"
        ><strong>{{ line.key }}</strong>{{ line.text }}{{ i + 1 === highlighted.length ? '' : '\n' }}</template></pre>
        <p v-if="result.issues.length">
          {{ t('ux.incomplete') }} · {{ result.issues.join(', ') }}
        </p>
        <p class="caption">
          {{ t('ux.unchecked') }}
        </p>
        <div class="ux-tools">
          <AppButton
            variant="secondary"
            @click="copy"
          >
            {{ t(result.issues.length ? 'ux.copyPartial' : 'polish.modules.copy') }}
          </AppButton>
          <AppButton
            variant="ghost"
            @click="values={}; nestedName=''; nestedValues={}"
          >
            {{ t('ux.reset') }}
          </AppButton>
          <AppButton
            v-if="!showTargets"
            :disabled="!workspace.ready || !!result.issues.length"
            @click="choose"
          >
            {{ t('ux.targetMode') }}
          </AppButton>
        </div>
        <p
          v-if="copyStatus"
          role="status"
        >
          {{ copyStatus }}
        </p>
        <p
          v-if="loadError"
          role="alert"
        >
          {{ loadError }} <AppButton
            variant="secondary"
            @click="showTargets=false;choose()"
          >
            {{ t('status.refresh') }}
          </AppButton>
        </p>
        <div
          v-else-if="showTargets"
          class="ux-tools"
        >
          <label>{{ t('ux.target') }}
            <select
              v-model="target"
              class="app-control"
              :disabled="checking"
            >
              <option value="">—</option>
              <option
                v-for="project in projects"
                :key="project.id"
                :value="project.id"
              >{{ project.name }}</option>
            </select>
          </label>
          <AppButton
            variant="secondary"
            :disabled="!target || !!result.issues.length"
            :pending="checking"
            @click="validate"
          >
            {{ t('ux.validate') }}
          </AppButton>
          <AppButton
            :disabled="!target || checking || !!result.issues.length"
            @click="transfer"
          >
            {{ t('ux.editor') }}
          </AppButton>
          <p
            v-if="feedback"
            role="status"
          >
            {{ feedback }}
          </p>
        </div>
      </section>
    </div>
  </article>
</template>

<style scoped>
.module-details { overflow-wrap:anywhere; container-type:inline-size; }
.module-details h2 { margin:0; }
details { border-top:1px solid var(--af-border); padding:10px 0; }
summary { cursor:pointer; font-weight:600; }
pre strong { color:var(--af-primary); }
.builder h3 { font-weight:650; margin:12px 0 4px; }
pre { white-space:pre-wrap; padding:12px; border-radius:6px; background:var(--af-subtle); }
.builder { display:grid; gap:16px; border-top:1px solid var(--af-border); }
.builder section { min-width:0; }
.ux-tools { margin-top:12px; }
@container (min-width: 600px) {
  .builder > section:last-child { position:sticky; top:64px; align-self:start; }
  .builder { grid-template-columns:minmax(0,1fr) minmax(0,1fr); }
}
</style>
