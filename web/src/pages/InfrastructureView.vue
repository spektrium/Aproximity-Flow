<script setup lang="ts">
import { onMounted, ref } from 'vue'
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
const { csrf, user } = storeToRefs(session)
const orgs = ref<Organization[]>([])
const orgID = ref('')
const profiles = ref<NetworkProfile[]>([])
const trust = ref<TrustBundle>({ ca_pem: '', http_proxy: '', https_proxy: '', no_proxy: '', registry_ca_pem: '', git_ca_pem: '', job_ca_pem: '', ssh_known_hosts: '', private_dns: '' })
const storageClasses = ref<{ class: string; objects: number; bytes: number }[]>([])
const pendingCleanup = ref(0)
const backend = ref('')
const report = ref('')
const error = ref('')
const ready = ref(false)
const pending = ref('')
const admin = () => user.value?.platform_role === 'admin'
const manager = () => orgs.value.find(item => item.id === orgID.value)?.role ? canManage(orgs.value.find(item => item.id === orgID.value)!.role) : false

onMounted(() => { void load() })

async function load() {
  error.value = ''
  try {
    const listed = await listOrganizations()
    if (listed.status === 200 && Array.isArray(listed.body?.items)) {
      orgs.value = listed.body.items.filter(item => canManage(item.role))
      orgID.value = orgs.value[0]?.id ?? ''
    }
    if (orgID.value) await profilesFor()
    const stored = await storageBackend()
    if (stored.status === 200) {
      backend.value = stored.body.backend
      storageClasses.value = stored.body.classes ?? []
      pendingCleanup.value = stored.body.pending_cleanup ?? 0
    }
    if (admin()) {
      const current = await getTrust()
      if (current.status === 200) trust.value = { ...trust.value, ...current.body }
    }
  } catch {
    error.value = errorText('network')
  } finally {
    ready.value = true
  }
}

async function profilesFor() {
  const result = await listProfiles(orgID.value)
  profiles.value = result.status === 200 && Array.isArray(result.body?.items) ? result.body.items : []
  if (result.status !== 200) error.value = errorText(apiCode(result.body) || 'unknown')
}

async function toggle(profile: NetworkProfile) {
  if (pending.value || !manager()) return
  pending.value = profile.name
  error.value = ''
  try {
    const result = await setProfile(csrf.value, orgID.value, profile.name, !profile.enabled)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
    await profilesFor()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function saveTrust() {
  if (pending.value || !admin()) return
  pending.value = 'trust'
  error.value = ''
  try {
    const result = await putTrust(csrf.value, trust.value)
    if (result.status !== 204) error.value = errorText(apiCode(result.body) || 'unknown')
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function migrate(dryRun: boolean) {
  if (pending.value || !admin()) return
  pending.value = dryRun ? 'dry' : 'migrate'
  error.value = ''
  try {
    const result = await migrateStorage(csrf.value, dryRun)
    if (result.status !== 200) error.value = errorText(apiCode(result.body) || 'unknown')
    else report.value = `${result.body.copied} / ${result.body.failed}`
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
      <header class="page-head">
        <div>
          <h1>{{ t('deployments.network') }}</h1>
          <p class="summary">
            {{ t('deployments.summary') }}
          </p>
        </div>
      </header>
      <p
        v-if="error"
        class="caption"
        role="alert"
      >
        {{ error }}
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
            @change="profilesFor"
          >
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
            <tr><th>{{ t('deployments.name') }}</th><th>{{ t('deployments.result') }}</th><th /></tr>
          </thead>
          <tbody>
            <tr
              v-for="item in profiles"
              :key="item.name"
            >
              <td>{{ item.name }}</td>
              <td>{{ item.enforced ? item.enforcement : 'not-enforced' }} · {{ item.enabled ? t('status.yes') : t('status.no') }}</td>
              <td>
                <AppButton
                  v-if="manager()"
                  type="button"
                  :disabled="pending !== ''"
                  @click="toggle(item)"
                >
                  {{ pending === item.name ? t('deployments.pending') : (item.enabled ? t('status.no') : t('status.yes')) }}
                </AppButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <section class="panel">
        <h2>{{ t('deployments.storage') }}</h2>
        <p>{{ backend || t('deployments.empty') }}</p>
        <dl
          v-if="storageClasses.length"
          class="facts"
        >
          <div
            v-for="item in storageClasses"
            :key="item.class"
          >
            <dt>{{ t('storageClass.' + item.class) }}</dt>
            <dd>{{ item.objects }} · {{ t('storageClass.size', { bytes: item.bytes }) }}</dd>
          </div>
          <div><dt>{{ t('storageClass.cleanup') }}</dt><dd>{{ pendingCleanup }}</dd></div>
        </dl>
        <p v-if="report">
          {{ report }}
        </p>
        <AppButton
          v-if="admin()"
          type="button"
          :disabled="pending !== ''"
          @click="migrate(true)"
        >
          {{ pending === 'dry' ? t('deployments.pending') : 'dry-run' }}
        </AppButton>
      </section>
      <form
        v-if="admin()"
        class="panel"
        @submit.prevent="saveTrust"
      >
        <h2>{{ t('deployments.trust') }}</h2>
        <label>job CA <textarea
          v-model="trust.job_ca_pem"
          class="app-control"
          rows="6"
        /></label>
        <label>HTTP_PROXY <input
          v-model="trust.http_proxy"
          class="app-control"
        ></label>
        <label>HTTPS_PROXY <input
          v-model="trust.https_proxy"
          class="app-control"
        ></label>
        <label>NO_PROXY <input
          v-model="trust.no_proxy"
          class="app-control"
        ></label>
        <AppButton
          type="submit"
          :disabled="pending !== ''"
        >
          {{ pending === 'trust' ? t('deployments.pending') : t('deployments.save') }}
        </AppButton>
      </form>
    </section>
  </AuthGate>
</template>
