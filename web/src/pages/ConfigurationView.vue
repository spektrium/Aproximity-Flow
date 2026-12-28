<script setup lang="ts">
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'

import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import PageHeader from '../components/PageHeader.vue'
import { insertStep, takeStep } from '../features/stepTransfer'
import AppButton from '../components/AppButton.vue'
import AppModal from '../components/AppModal.vue'
import AuthGate from '../components/AuthGate.vue'
import {
  apiCode,
  fieldNames,
  latestPipeline,
  lintPipeline,
  savePipeline,
  type PipelineSnapshot,
} from '../api/compiler'
import { listDefinitions, previewLaunch, type PipelineDefinition } from '../api/definitions'
import { allows, listProjects, type Project } from '../api/identity'
import { useApiFailure } from '../composables/apiFailure'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText, fieldText } = useIdentityText()
const { describe } = useApiFailure()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const route = useRoute()
const router = useRouter()
const projects = ref<Project[]>([])
const listing = ref(true)
const editor = ref<HTMLTextAreaElement>()
const gutter = ref<HTMLElement>()
const search = ref('')
const noMatch = ref(false)
const pane = ref<'source'|'problems'|'graph'>('source')
watch(search, () => { noMatch.value = false })
const line = ref(1)
const snippet = ref(takeStep(session.user?.id ?? '',String(route.query.project ?? '')))
if (snippet.value) pane.value = 'problems'
const insertionError = ref(false)
const projectID = ref('')
const definition = ref<PipelineDefinition>()
const definitionLocked = computed(() => definition.value?.source === 'git')
const source = ref('')
const savedSource = ref('')
const validatedSource = ref('')
const loading = ref(false)
const dirty = computed(() => source.value !== savedSource.value)
const version = computed(() => source.value.match(/^version:[ \t]*([0-9]+)[ \t]*(?:#.*)?$/m)?.[1])
const stale = computed(() => !!snapshot.value && validatedSource.value !== source.value)
const lineNumbers = computed(() => source.value.split('\n').map((_,i)=>i+1).join('\n'))
function syncLine() {
  const input = editor.value
  if (!input) return
  line.value = input.value.slice(0,input.selectionStart).split('\n').length
  if (gutter.value) gutter.value.scrollTop = input.scrollTop
}
function find() {
  const input = editor.value
  if (!input || !search.value) return
  let pos = input.value.indexOf(search.value,input.selectionEnd)
  if (pos < 0) pos = input.value.indexOf(search.value)
  noMatch.value = pos < 0
  if (noMatch.value) { input.focus(); return }
  input.focus()
  input.setSelectionRange(pos,pos+search.value.length)
  syncLine()
  input.scrollTop = Math.max(0, (line.value - 4) * 21)
}
function indent(event: KeyboardEvent) {
  const input = editor.value
  if (!input || event.isComposing || event.ctrlKey || event.metaKey || event.shiftKey ||
    event.altKey || input.selectionStart !== input.selectionEnd) return
  const current = input.value.slice(0,input.selectionStart).split('\n').pop() ?? ''
  const spaces = current.match(/^ */)?.[0] ?? ''
  const padding = spaces + (/:[ \t]*$/.test(current) ? '  ' : '')
  // Native insertion preserves the browser's undo stack. Fall back to ordinary Enter.
  if (padding && document.execCommand('insertText', false, '\n'+padding)) event.preventDefault()
}
function insert() {
  const input = editor.value
  if (!input || !snippet.value || !writable.value || loading.value || pending.value) return
  const prefix = input.value.slice(0,input.selectionStart)
  const offset = source.value.includes('\r\n') ? prefix.replaceAll('\n','\r\n').length : prefix.length
  const next = insertStep(source.value,offset,snippet.value)
  if (next === undefined || input.selectionStart !== input.selectionEnd) { insertionError.value = true; return }
  pane.value = 'source'
  source.value = next
  snippet.value = undefined
  void nextTick(() => input.focus())
}
function unload(event:BeforeUnloadEvent) {
  if (dirty.value) { event.preventDefault(); event.returnValue = true }
}
onMounted(()=>window.addEventListener('beforeunload',unload))
onUnmounted(()=>window.removeEventListener('beforeunload',unload))
const allowChange = () => !dirty.value || window.confirm(t('compiler.unsaved'))
onBeforeRouteLeave(allowChange)
onBeforeRouteUpdate((to, from) => to.query.project === from.query.project || allowChange())

const snapshot = ref<PipelineSnapshot | null>(null)
const pending = ref('')
const error = ref('')
const fields = ref<string[]>([])
const confirm = ref(false)
const saved = ref(false)
const writable = computed(() => {
  const project = projects.value.find((item) => item.id === projectID.value)
  return allows(project, 'pipeline.write') && !definitionLocked.value
})
function warningText(warning: { code: string; message: string }) {
  const key = `compiler.warnings.${warning.code}`
  const translated = t(key)
  return translated === key ? warning.message : translated
}

onMounted(() => {
  void loadProjects()
})

async function loadProjects() {
  error.value = ''
  try {
    const result = await listProjects()
    if (result.status === 200 && Array.isArray(result.body?.items)) {
      projects.value = result.body.items
      const requested = projects.value.find(item => item.id === route.query.project)?.id ?? ''
      projectID.value = requested || (projects.value.length === 1 ? projects.value[0].id : '')
      if (!requested && projectID.value) void router.replace({ query: { ...route.query, project: projectID.value } })
      return
    }
    error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    listing.value = false
  }
}

watch(source, () => {
  saved.value = false
  confirm.value = false
  insertionError.value = false
  noMatch.value = false
  error.value = ''
  fields.value = []
  void nextTick(syncLine)
}, {flush:'sync'})
watch([projectID, () => route.query.definition], () => {
  snapshot.value = null
  saved.value = false
  void loadLatest()
})

async function loadLatest() {
  const id = projectID.value
  if (!id) return
  source.value = ''
  savedSource.value = ''
  validatedSource.value = ''
  error.value = ''
  fields.value = []
  definition.value = undefined
  loading.value = true
  try {
    const requested = typeof route.query.definition === 'string' ? route.query.definition : ''
    if (requested) {
      const listed = await listDefinitions(id)
      if (id !== projectID.value) return
      const match = listed.status === 200 ? listed.body.items.find(item => item.id === requested) : undefined
      if (!match) {
        error.value = errorText(listed.status === 200 ? 'not_found' : apiCode(listed.body) || 'unknown')
        return
      }
      definition.value = match
      if (match.source === 'git') {
        const preview = await previewLaunch(csrf.value, id, match.id, '')
        if (id !== projectID.value) return
        if (preview.status === 200 && typeof preview.body?.source_preview === 'string') {
          source.value = preview.body.source_preview
          savedSource.value = preview.body.source_preview
          validatedSource.value = preview.body.source_preview
          return
        }
        error.value = errorText(apiCode(preview.body) || 'unknown')
        return
      }
    }
    const result = await latestPipeline(id)
    if (id !== projectID.value) return
    if (result.status === 200 && typeof result.body?.source === 'string') {
      source.value = result.body.source
      savedSource.value = result.body.source
      validatedSource.value = result.body.source
      snapshot.value = result.body.snapshot
      return
    }
    if (result.status !== 404) error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (id === projectID.value) error.value = errorText('network')
  } finally {
    if (id === projectID.value) loading.value = false
  }
}

async function validate() {
  if (pending.value || loading.value || !projectID.value) return
  pane.value = 'problems'
  pending.value = 'lint'
  error.value = ''
  fields.value = []
  saved.value = false
  try {
    const id = projectID.value
    const draft = source.value
    const result = await lintPipeline(csrf.value, id, draft)
    if (id !== projectID.value || draft !== source.value) return
    if (result.status === 200 && result.body?.snapshot) {
      pane.value = 'graph'
      snapshot.value = result.body.snapshot
      validatedSource.value = source.value
      return
    }
    snapshot.value = null
    const described = describe(result.status, result.body, result.requestID)
    error.value = described.text
    fields.value = described.failure.diagnostics.map(item => [item.file, item.field, item.line ? String(item.line) : '', item.message, item.suggestion].filter(Boolean).join(' · '))
    if (!fields.value.length) fields.value = fieldNames(result.body).map((name) => `${name}: ${fieldText(name)}`)
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function store() {
  if (pending.value || loading.value || !projectID.value || !writable.value || !snapshot.value || validatedSource.value !== source.value) return
  pending.value = 'save'
  error.value = ''
  confirm.value = false
  try {
    const id = projectID.value
    const draft = source.value
    const result = await savePipeline(csrf.value, id, draft)
    if (id !== projectID.value || draft !== source.value) return
    if (result.status === 201 && result.body?.snapshot) {
      snapshot.value = result.body.snapshot
      savedSource.value = source.value
      saved.value = true
      return
    }
    const described = describe(result.status, result.body, result.requestID)
    error.value = described.text
    fields.value = described.failure.diagnostics.map(item => [item.file, item.field, item.line ? String(item.line) : '', item.message, item.suggestion].filter(Boolean).join(' · '))
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function jobsFor(stage: string) {
  return snapshot.value?.jobs.filter((job) => job.stage === stage) ?? []
}
</script>

<template>
  <AuthGate>
    <section
      class="compiler"
      :aria-busy="pending !== ''"
    >
      <PageHeader
        :title="definition?.name || t('compiler.title')"
        :summary="definition ? definition.path : t('ux.snapshot')"
      >
        <span
          v-if="version"
          class="badge"
        >v{{ version }}</span>
        <span v-if="dirty">{{ t('ux.dirty') }}</span>
        <span v-if="snapshot && !stale">{{ t('ux.check') }}</span>
        <RouterLink
          class="btn"
          data-variant="secondary"
          :to="{name:'modules',query:{project:projectID || undefined}}"
        >{{ t('polish.modules.title') }}</RouterLink>
      </PageHeader>
      <p
        v-if="listing"
        role="status"
      >
        {{ t('compiler.loading') }}
      </p>
      <p
        v-else-if="!projects.length && error"
        role="alert"
      >
        {{ error }} <AppButton @click="loadProjects">
          {{ t('status.refresh') }}
        </AppButton>
      </p>
      <p
        v-else-if="!projects.length"
        class="summary"
      >
        {{ t('compiler.noProjects') }}
      </p>
      <div
        v-else-if="!projectID"
        class="card"
      >
        <p class="summary">
          {{ t('ux05.pickProject') }}
        </p>
        <ul class="plain-list">
          <li
            v-for="project in projects"
            :key="project.id"
          >
            <RouterLink :to="{ name: 'configuration', query: { project: project.id } }">
              {{ projects.some(other => other.id !== project.id && other.name === project.name) ? project.organization_name + ' / ' + project.name : project.name }}
            </RouterLink>
          </li>
        </ul>
      </div>
      <div
        v-else
        class="split"
      >
        <div
          class="mobile-panes"
          role="group"
          :aria-label="t('compiler.title')"
        >
          <AppButton
            v-for="tab in (['source','problems','graph'] as const)"
            :key="tab"
            :variant="pane === tab ? 'primary' : 'secondary'"
            :pressed="pane === tab"
            @click="pane=tab"
          >
            {{ t('ux.' + tab) }}
          </AppButton>
        </div>
        <form
          :class="{inactive:pane !== 'source'}"
          class="panel"
          @submit.prevent="validate"
        >
          <div
            class="ux-tools"
          >
            <label for="pipeline-source">{{ t('compiler.source') }}</label>
            <span class="caption">{{ t('ux.line',{n:line}) }}</span>
            <input
              v-model="search"
              type="search"
              class="app-control"
              :aria-label="t('ux.find')"
              :placeholder="t('ux.find')"
              @keydown.enter.prevent="find"
            >
            <AppButton
              variant="secondary"
              :disabled="!search"
              @click="find"
            >
              {{ t('access.search') }}
            </AppButton>
          </div>
          <p
            v-if="projectID && noMatch"
            role="status"
          >
            {{ t('ux.notFound') }}
          </p>
          <div
            v-if="projectID"
            class="editor-area"
          >
            <pre
              ref="gutter"
              aria-hidden="true"
            >{{ lineNumbers }}</pre>
            <textarea
              id="pipeline-source"
              ref="editor"
              v-model="source"
              :disabled="loading || pending !== '' || !projectID"
              :readonly="definitionLocked"
              spellcheck="false"
              wrap="off"
              autocapitalize="off"
              autocomplete="off"
              @scroll="syncLine"
              @keyup="syncLine"
              @keydown.enter.exact="indent"
              @click="syncLine"
              @keydown.ctrl.enter.prevent="validate"
              @keydown.meta.enter.prevent="validate"
            />
          </div>
          <div
            v-if="projectID"
            class="modal-actions"
          >
            <AppButton
              type="submit"
              :pending="pending === 'lint'"
              :disabled="!projectID || loading || pending !== ''"
            >
              {{ t('compiler.validate') }}
            </AppButton>
            <AppButton
              variant="secondary"
              :disabled="!writable || !snapshot || validatedSource !== source || loading || pending !== ''"
              @click="confirm = true"
            >
              {{ t('compiler.save') }}
            </AppButton>
          </div>
          <p
            v-if="projectID && !writable"
            class="caption"
          >
            {{ t('compiler.readOnly') }}
          </p>
        </form>
        <div
          v-if="projectID"
          class="panel"
          :class="{inactive:pane === 'source'}"
        >
          <section
            v-if="snippet && writable"
            :class="{inactive:pane !== 'problems'}"
          >
            <h2>{{ t('polish.modules.title') }} · v3</h2>
            <pre class="step-preview">{{ snippet }}</pre>
            <p
              :role="insertionError ? 'alert' : undefined"
              :class="{alert:insertionError}"
            >
              {{ t('ux.blank') }}
            </p>
            <div class="ux-tools">
              <AppButton
                :disabled="loading || !!pending || (!!version && version !== '3')"
                @click="insert"
              >
                {{ t('ux.insert') }}
              </AppButton>
              <AppButton
                variant="ghost"
                @click="snippet=undefined"
              >
                {{ t('ux.close') }}
              </AppButton>
            </div>
          </section>
          <h2>{{ t('compiler.result') }}</h2>
          <p
            v-if="pending === 'lint'"
            role="status"
          >
            {{ t('compiler.loading') }}
          </p>
          <p
            v-if="stale"
            role="status"
          >
            {{ t('ux.stale') }}
          </p>
          <p
            v-if="error"
            class="alert"
            role="alert"
          >
            {{ error }}
          </p>
          <ul v-if="fields.length">
            <li
              v-for="field in fields"
              :key="field"
            >
              {{ field }}
            </li>
          </ul>
          <p
            v-if="saved"
            role="status"
          >
            {{ t('compiler.saved') }}
          </p>
          <p
            v-if="!snapshot && !error"
            class="summary"
          >
            {{ t('compiler.empty') }}
          </p>
          <template v-if="snapshot && !stale">
            <p class="caption mono">
              {{ snapshot.compiler_version }} · {{ snapshot.digest.slice(0, 12) }}
            </p>
            <ul>
              <li
                v-for="warning in snapshot.warnings"
                :key="warning.code + warning.job"
              >
                {{ warning.job ? `${t('compiler.warning')} ${warning.job}` : t('compiler.warning') }}: {{ warningText(warning) }}
              </li>
            </ul>
            <div
              class="stage-board"
              :class="{inactive:pane !== 'graph'}"
            >
              <section
                v-for="stage in snapshot.stages"
                :key="stage"
              >
                <h3>{{ stage }}</h3>
                <article
                  v-for="job in jobsFor(stage)"
                  :key="job.name"
                  class="dag-node"
                >
                  <strong>{{ job.name }}</strong>
                  <p class="caption">
                    {{ job.needs.length ? job.needs.join(', ') : t('compiler.noNeeds') }}
                  </p>
                  <p
                    v-if="job.manual"
                    class="caption"
                  >
                    {{ job.optional ? t('compiler.optionalManual') : t('compiler.manual') }}
                  </p>
                </article>
              </section>
            </div>
          </template>
        </div>
      </div>
      <AppModal
        :open="confirm"
        :title="t('compiler.saveTitle')"
        :description="t('compiler.saveBody')"
        @update:open="confirm = $event"
      >
        <div class="modal-actions">
          <AppButton
            variant="secondary"
            @click="confirm = false"
          >
            {{ t('identity.cancel') }}
          </AppButton>
          <AppButton
            :pending="pending === 'save'"
            @click="store"
          >
            {{ t('compiler.save') }}
          </AppButton>
        </div>
      </AppModal>
    </section>
  </AuthGate>
</template>

<style scoped>
.mobile-panes { display:none; }
.compiler .split { grid-template-columns: minmax(0, 1.85fr) minmax(18rem, 1fr); align-items:start; }
.compiler .panel { padding:16px; min-width:0; overflow-wrap:anywhere; }
.editor-area { position:relative; display:flex; margin-top:12px; border:1px solid var(--af-border); border-radius:6px; background:var(--af-subtle); }
.editor-area pre, .editor-area textarea { font: 14px/21px var(--af-mono); padding:12px; margin:0; border:0; color:var(--af-text); background:transparent; }
.editor-area textarea { flex:1; min-width:0; height:clamp(360px,calc(100dvh - 370px),1100px); resize:vertical; tab-size:2; }
.editor-area pre { text-align:right; color:var(--af-muted); border-right:1px solid var(--af-border); overflow:hidden; box-sizing:border-box; position:absolute; inset-block:0; width:5em; height:100%; }
.editor-area textarea { margin-left:5em; }
.step-preview { white-space:pre-wrap; padding:8px; background:var(--af-subtle); }
@media (max-width: 760px) {
  .mobile-panes { display:flex; gap:4px; flex-wrap:wrap; }
  .compiler .inactive { display:none; }
}
@media (max-width: 1000px) {
  .compiler .split { grid-template-columns: minmax(0,1fr); }
  .editor-area pre { width:3.5em; padding-inline:4px; }
  .editor-area textarea { margin-left:3.5em; }
}
</style>
