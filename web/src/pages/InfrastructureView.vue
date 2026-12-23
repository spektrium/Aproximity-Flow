<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { onBeforeRouteUpdate, onBeforeRouteLeave, useRoute } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import { useWorkspaceStore } from '../stores/workspace'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AuthGate from '../components/AuthGate.vue'
import { getTrust, listProfiles, migrateStorage, putTrust, setProfile, storageBackend, type NetworkProfile, type TrustBundle } from '../api/deployments'
import { apiCode, canManage, listOrganizations, type Organization } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const orgs = ref<Organization[]>([])
const orgID = ref('')
const profiles = ref<NetworkProfile[]>([])
const trust = ref<TrustBundle>({ ca_pem: '', http_proxy: '', https_proxy: '', no_proxy: '', registry_ca_pem: '', git_ca_pem: '', job_ca_pem: '', ssh_known_hosts: '', private_dns: '' })
const storageClasses = ref<{ class: string; objects: number; bytes: number }[]>([])
const pendingCleanup = ref<number>()
const backend = ref('')
const report = ref<{copied:number; skipped:number; failed:number}>()
const error = ref('')
const ready = ref(false)
const pending = ref('')
const admin = () => session.can('platform.admin.access')
const manager = () => orgs.value.find(item => item.id === orgID.value)?.role ? canManage(orgs.value.find(item => item.id === orgID.value)!.role) : false

const route = useRoute()
const workspace = useWorkspaceStore()
const sections = { network:'deployments.network', storage:'ux.storage', trust:'ux.trust' }
const section = computed(() => route.hash === '#storage' ? 'storage' : route.hash === '#trust' ? 'trust' : 'network')
const original = ref('')
const dirty = computed(() => !!original.value && original.value !== JSON.stringify(trust.value))
const saved = ref(false)
const available = ref(false)
function canLeave() {
  return !pending.value && (!dirty.value || window.confirm(t('compiler.unsaved')))
}
onBeforeRouteUpdate(canLeave)
onBeforeRouteLeave(canLeave)
let generation = 0

async function load() {
  const request = ++generation
  ready.value = available.value = saved.value = false
  fetching.value = false
  original.value = error.value = ''
  report.value = undefined
  profiles.value = []
  if (!admin()) return
  try {
    if (section.value === 'network') {
      const listed = await listOrganizations()
      if (request !== generation) return
      if (listed.status !== 200) { error.value = errorText(apiCode(listed.body) || 'unknown'); return }
      orgs.value = listed.body.items.filter(item => canManage(item.role))
      orgID.value = orgs.value.find(item => item.id === workspace.selected)?.id ?? ''
      if (orgID.value) await profilesFor()
    } else if (section.value === 'storage') {
      const stored = await storageBackend()
      if (request !== generation) return
      if (stored.status !== 200) { error.value = errorText(apiCode(stored.body) || 'unknown'); return }
      backend.value = stored.body.backend
      storageClasses.value = stored.body.classes ?? []
      pendingCleanup.value = stored.body.pending_cleanup
    } else {
      const current = await getTrust()
      if (request !== generation) return
      if (current.status !== 200) { error.value = errorText(apiCode(current.body) || 'unknown'); return }
      trust.value = { ...current.body }
      original.value = JSON.stringify(trust.value)
    }
    if (request === generation) available.value = true
  } catch {
    if (request === generation) error.value = errorText('network')
  } finally {
    if (request === generation) ready.value = true
  }
}
let sequence = 0
const fetching = ref(false)
watch(section,load,{immediate:true})
async function profilesFor() {
  const scope = generation
  const index = ++sequence
  const current = () => scope === generation && index === sequence
  profiles.value = []
  saved.value = false
  error.value = ''
  fetching.value = true
  try {
    const result = await listProfiles(orgID.value)
    if (!current()) return
    if (result.status === 200) profiles.value = result.body.items ?? []
    else error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    if (current()) error.value = errorText('network')
  } finally {
    if (current()) fetching.value = false
  }
}

async function toggle(profile: NetworkProfile) {
  if (pending.value || !manager()) return
  const target = orgs.value.find(item => item.id === orgID.value)?.name
  if (!window.confirm([target, profile.name, t(profile.enabled ? 'ux.disable' : 'ux.enable') + '?'].join(' · '))) return
  saved.value = false
  pending.value = profile.name
  error.value = ''
  try {
    const result = await setProfile(csrf.value, orgID.value, profile.name, !profile.enabled)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    else { await profilesFor(); saved.value = !error.value }
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function saveTrust() {
  if (pending.value || !admin()) return
  if (!dirty.value || !available.value) return
  saved.value = false
  for (const value of [trust.value.http_proxy,trust.value.https_proxy]) {
    if (!value?.trim()) continue
    const parsed = URL.canParse(value) ? new URL(value) : null
    if (!parsed || parsed.username || parsed.password || !['http:', 'https:'].includes(parsed.protocol)) {
      error.value = t('ux.proxy')
      return
    }
  }
  pending.value = 'trust'
  error.value = ''
  try {
    const result = await putTrust(csrf.value, trust.value)
    if (result.status === 204) { original.value = JSON.stringify(trust.value); saved.value = true }
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function previewMigration() {
  if (pending.value || !admin()) return
  pending.value = 'dry'
  report.value = undefined
  error.value = ''
  try {
    const result = await migrateStorage(csrf.value, true)
    if (result.status !== 200) error.value = errorText(apiCode(result.body) || 'unknown')
    else report.value = result.body
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}
</script>

<template>
  <AuthGate>
    <section
      class="admin-page"
      :aria-busy="!ready || pending !== ''"
    >
      <PageHeader
        :title="t('access.infrastructure')"
        :summary="t(section === 'network' ? 'ux.scope' : 'ux.instance')"
      />
      <nav
        class="ux-tools"
        :aria-label="t('access.infrastructure')"
      >
        <RouterLink
          v-for="(label,id) in sections"
          :key="id"
          class="btn"
          :data-variant="section === id ? 'primary' : 'secondary'"
          :aria-current="section === id ? 'page' : undefined"
          :to="{hash:'#'+id}"
        >{{ t(label) }}</RouterLink>
      </nav>
      <p
        v-if="!ready || fetching"
        role="status"
      >
        {{ t('git.loading') }}
      </p>
      <p
        v-if="saved && !dirty"
        role="status"
      >
        {{ t('ux.saved') }}
      </p>
      <p
        v-if="error"
        class="caption"
        role="alert"
      >
        {{ error }}
        <AppButton
          v-if="!dirty"
          variant="secondary"
          @click="load"
        >
          {{ t('status.refresh') }}
        </AppButton>
      </p>
      <template v-if="available && section === 'network'">
        <p v-if="!orgs.length">
          {{ t('access.empty') }}
        </p>
        <form
          v-if="orgs.length"
          class="page-head"
          @submit.prevent="profilesFor"
        >
          <label>
            <span class="caption">{{ t('nav.organizations') }}</span>
            <select
              v-model="orgID"
              class="app-control"
              :disabled="!!pending"
              @change="profilesFor"
            >
              <option
                value=""
                disabled
              >{{ t('ux.choose') }}</option>
              <option
                v-for="item in orgs"
                :key="item.id"
                :value="item.id"
              >{{ item.name }}</option>
            </select>
          </label>
        </form>
        <div
          v-if="profiles.length"
          class="table-wrap panel"
        >
          <table>
            <thead>
              <tr><th>{{ t('deployments.name') }}</th><th>{{ t('ux.enforcement') }}</th><th>{{ t('ux.enabled') }}</th><th /></tr>
            </thead>
            <tbody>
              <tr
                v-for="item in profiles"
                :key="item.name"
              >
                <td>{{ item.name }}</td>
                <td>{{ item.enforced ? item.enforcement : t('ux.unenforced') }}</td><td>{{ item.enabled ? t('status.yes') : t('status.no') }}</td>
                <td>
                  <AppButton
                    v-if="manager()"
                    type="button"
                    :disabled="pending !== ''"
                    @click="toggle(item)"
                  >
                    {{ pending === item.name ? t('deployments.pending') : t(item.enabled ? 'ux.disable' : 'ux.enable') }}
                  </AppButton>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-else-if="orgID && !fetching && !error">
          {{ t('access.empty') }}
        </p>
      </template>
      <section
        v-if="available && section === 'storage'"
        class="panel"
      >
        <h2>{{ t('ux.storage') }}</h2>
        <p>{{ backend || t('deployments.empty') }}</p>
        <dl class="facts">
          <div
            v-for="item in storageClasses"
            :key="item.class"
          >
            <dt>{{ t('storageClass.' + item.class) }}</dt>
            <dd>{{ item.objects }} · {{ t('storageClass.size', { bytes: item.bytes }) }}</dd>
          </div>
          <div><dt>{{ t('storageClass.cleanup') }}</dt><dd>{{ pendingCleanup ?? '—' }}</dd></div>
        </dl>
        <p v-if="report">
          {{ t('ux.report',{copy:report.copied,skip:report.skipped,fail:report.failed}) }}
        </p>
        <AppButton
          v-if="admin()"
          type="button"
          :disabled="pending !== ''"
          @click="previewMigration"
        >
          {{ pending === 'dry' ? t('deployments.pending') : t('ux.dry') }}
        </AppButton>
      </section>
      <form
        v-if="available && section === 'trust' && admin()"
        class="panel trust-form"
        @submit.prevent="saveTrust"
      >
        <h2>{{ t('deployments.trust') }}</h2>
        <fieldset :disabled="!!pending">
          <legend>{{ t('ops.caSection') }}</legend>
          <p>{{ t('ops.caScope') }}</p>
          <label>{{ t('ops.instanceCA') }} <textarea
            v-model="trust.ca_pem"
            class="app-control"
            rows="4"
          /></label>
          <label>{{ t('ux.jobCA') }} <textarea
            v-model="trust.job_ca_pem"
            class="app-control"
            rows="4"
          /></label>
          <label>{{ t('ops.registryCA') }} <textarea
            v-model="trust.registry_ca_pem"
            class="app-control"
            rows="4"
          /></label>
          <label>{{ t('ops.gitCA') }} <textarea
            v-model="trust.git_ca_pem"
            class="app-control"
            rows="4"
          /></label>
        </fieldset>
        <fieldset :disabled="!!pending">
          <legend>{{ t('ops.proxySection') }}</legend>
          <p>{{ t('ops.proxyScope') }}</p>
          <label>HTTP_PROXY <input
            v-model="trust.http_proxy"
            type="url"
            class="app-control"
          ></label>
          <label>HTTPS_PROXY <input
            v-model="trust.https_proxy"
            type="url"
            class="app-control"
          ></label>
          <label>NO_PROXY <input
            v-model="trust.no_proxy"
            class="app-control"
          ></label>
        </fieldset>
        <span v-if="dirty">{{ t('ux.dirty') }}</span>
        <AppButton
          type="submit"
          :disabled="!!pending || !dirty"
        >
          {{ pending === 'trust' ? t('deployments.pending') : t('deployments.save') }}
        </AppButton>
      </form>
    </section>
  </AuthGate>
</template>

<style scoped>
.trust-form { max-width: 52rem; }
.trust-form fieldset, .trust-form label { display: grid; min-width: 0; gap: 8px; }
.trust-form fieldset { border: 0; margin: 16px 0; padding: 0; gap: 16px; }
.trust-form textarea { min-height: 12rem; font-family: monospace; }
</style>
