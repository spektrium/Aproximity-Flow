<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import AppSelect from '../components/AppSelect.vue'
import AuthGate from '../components/AuthGate.vue'
import { apiCode } from '../api/identity'
import { createDownloadGrant, getDistribution, saveDistribution, type DistributionView } from '../api/distribution'
import { useDistributionText } from '../composables/distributionText'
import { useIdentityText } from '../composables/identityText'
import { useSessionStore } from '../stores/session'

const { t } = useI18n()
const { errorText } = useIdentityText()
const { catalogText } = useDistributionText()
const session = useSessionStore()
const { csrf } = storeToRefs(session)
const view = ref<DistributionView | null>(null)
const error = ref('')
const notice = ref('')
const loaded = ref(false)
const pending = ref('')
const distributionURL = ref('')
const manifestURL = ref('')
const channel = ref('stable')
const image = ref('')
const registry = ref('')
const aptURL = ref('')
const aptDistribution = ref('')
const aptComponent = ref('')
const aptKeyURL = ref('')
const aptFingerprint = ref('')
const aptPackage = ref('')
const token = ref('')
const osName = ref('linux')
const arch = ref('amd64')
const command = ref('')
const downloadToken = ref('')

onMounted(() => { void load() })

async function load() {
  error.value = ''
  try {
    const result = await getDistribution()
    if (result.status !== 200 || !result.body) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    view.value = result.body
    distributionURL.value = result.body.distribution_url || ''
    manifestURL.value = result.body.manifest_url || ''
    channel.value = result.body.channel || 'stable'
    image.value = result.body.image || ''
    registry.value = result.body.registry || ''
    aptURL.value = result.body.apt_url || ''
    aptDistribution.value = result.body.apt_distribution || ''
    aptComponent.value = result.body.apt_component || ''
    aptKeyURL.value = result.body.apt_key_url || ''
    aptFingerprint.value = result.body.apt_fingerprint || ''
    aptPackage.value = result.body.apt_package || ''
  } catch {
    error.value = errorText('network')
  } finally {
    loaded.value = true
  }
}

async function save() {
  if (pending.value || !view.value) return
  pending.value = 'save'
  error.value = ''
  notice.value = ''
  const body: Record<string, unknown> = {}
  if (!view.value.managed.distribution_url) body.distribution_url = distributionURL.value
  if (!view.value.managed.manifest_url) body.manifest_url = manifestURL.value
  if (!view.value.managed.channel) body.channel = channel.value
  if (!view.value.managed.image) body.image = image.value
  if (!view.value.managed.registry) body.registry = registry.value
  if (!view.value.managed.apt_url) body.apt_url = aptURL.value
  if (!view.value.managed.apt_distribution) body.apt_distribution = aptDistribution.value
  if (!view.value.managed.apt_component) body.apt_component = aptComponent.value
  if (!view.value.managed.apt_key_url) body.apt_key_url = aptKeyURL.value
  if (!view.value.managed.apt_fingerprint) body.apt_fingerprint = aptFingerprint.value
  if (!view.value.managed.apt_package) body.apt_package = aptPackage.value
  if (!view.value.managed.token && token.value) body.token = token.value
  try {
    const result = await saveDistribution(csrf.value, body)
    token.value = ''
    if (result.status !== 204) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    notice.value = t('distribution.saved')
    await load()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function savePublicCatalog(enabled: boolean) {
  if (pending.value || !view.value || view.value.managed.public_catalog) return
  pending.value = 'save'
  error.value = ''
  try {
    const result = await saveDistribution(csrf.value, { public_catalog: enabled ? 'on' : 'off' })
    if (result.status !== 204) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    notice.value = t('distribution.saved')
    await load()
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

async function grant() {
  if (pending.value || !view.value?.available) return
  pending.value = 'grant'
  error.value = ''
  command.value = ''
  downloadToken.value = ''
  try {
    const result = await createDownloadGrant(csrf.value, osName.value, arch.value)
    if (result.status !== 201 || !result.body?.command) {
      error.value = errorText(apiCode(result.body) || 'unknown')
      return
    }
    command.value = result.body.command
    downloadToken.value = result.body.download_token
  } catch {
    error.value = errorText('network')
  } finally {
    pending.value = ''
  }
}

function distributionState(value: DistributionView) {
  if (value.source === 'github') return value.available ? 'distribution.publicReady' : 'distribution.publicCatalogBadge'
  if (value.source === 'manual') return 'distribution.publicDisabled'
  if (value.available) return 'distribution.verified'
  switch (value.detail) {
    case 'distribution_unavailable': return 'distribution.unreachable'
    case 'invalid_signature': return 'distribution.invalidSignature'
    case 'missing_artifact': return 'distribution.missingArtifact'
    case 'incompatible': return 'distribution.incompatible'
    default: return value.distribution_url || value.apt_url || value.image ? 'distribution.configured' : 'distribution.unavailable'
  }
}

async function copy(value: string) {
  try { await navigator.clipboard.writeText(value) } catch { error.value = t('redesign.copyError') }
}
</script>

<template>
  <AuthGate admin>
    <section
      class="admin-page"
      :aria-busy="!loaded || pending !== ''"
    >
      <header class="page-head">
        <div>
          <h1>{{ t('distribution.title') }}</h1>
          <p class="summary">
            {{ t('distribution.summary') }}
          </p>
        </div>
        <span
          v-if="view"
          class="badge"
          :data-tone="view.available ? 'success' : view.source === 'github' || view.source === 'manual' ? 'neutral' : 'failure'"
        >{{ t(distributionState(view)) }}</span>
      </header>
      <p
        v-if="error"
        class="alert"
        role="alert"
      >
        {{ error }}
      </p>
      <p
        v-if="notice"
        class="alert"
        role="status"
      >
        {{ notice }}
      </p>
      <p v-if="!loaded">
        {{ t('distribution.loading') }}
      </p>
      <template v-else-if="view">
        <p
          v-if="view.detail"
          class="alert"
          role="status"
        >
          {{ t(`distribution.detail.${view.detail}`) }}
        </p>
        <p class="caption">
          {{ t('distribution.activeSource') }}: {{ catalogText('sourceLabel', view.source) }}
          · {{ t('distribution.policy') }}: {{ catalogText('policyLabel', view.policy) }}
          · {{ t('distribution.trust') }}: {{ catalogText('trustLabel', view.trust) }}
          · {{ t('distribution.serverVersion') }}: {{ view.server_version || '—' }}
        </p>
        <label
          class="check"
          for="dist-public"
        >
          <input
            id="dist-public"
            type="checkbox"
            :checked="view.public_catalog !== 'off'"
            :disabled="view.managed.public_catalog"
            @change="savePublicCatalog(($event.target as HTMLInputElement).checked)"
          >
          <span>{{ t('distribution.publicCatalog') }}</span>
        </label>
        <div class="admin-grid distribution-grid">
          <article class="card distribution-source">
            <h2>{{ t('distribution.settings') }}</h2>
            <label
              class="field"
              for="dist-url"
            ><span>{{ t('distribution.url') }}</span>
              <input
                id="dist-url"
                v-model="distributionURL"
                :disabled="view.managed.distribution_url"
              >
            </label>
            <p
              v-if="view.managed.distribution_url"
              class="caption"
            >
              {{ t('distribution.managed') }}
            </p>
            <label
              class="field"
              for="dist-manifest"
            ><span>{{ t('distribution.manifest') }}</span>
              <input
                id="dist-manifest"
                v-model="manifestURL"
                :disabled="view.managed.manifest_url"
              >
            </label>
            <label
              class="field"
              for="dist-channel"
            ><span>{{ t('distribution.channel') }}</span>
              <AppSelect
                id="dist-channel"
                v-model="channel"
                :label="t('distribution.channel')"
                :disabled="view.managed.channel"
                :options="[
                  { value: 'stable', label: 'stable' },
                  { value: 'testing', label: 'testing' },
                  { value: 'beta', label: 'beta' },
                ]"
              />
            </label>
            <label
              class="field"
              for="dist-registry"
            ><span>{{ t('distribution.registry') }}</span>
              <input
                id="dist-registry"
                v-model="registry"
                :disabled="view.managed.registry"
              >
            </label>
            <label
              class="field"
              for="dist-apt"
            ><span>{{ t('distribution.aptUrl') }}</span>
              <input
                id="dist-apt"
                v-model="aptURL"
                :disabled="view.managed.apt_url"
              >
            </label>
            <label
              class="field"
              for="dist-apt-dist"
            ><span>{{ t('distribution.aptDistribution') }}</span>
              <input
                id="dist-apt-dist"
                v-model="aptDistribution"
                :disabled="view.managed.apt_distribution"
              >
            </label>
            <label
              class="field"
              for="dist-apt-component"
            ><span>{{ t('distribution.aptComponent') }}</span>
              <input
                id="dist-apt-component"
                v-model="aptComponent"
                :disabled="view.managed.apt_component"
              >
            </label>
            <label
              class="field"
              for="dist-apt-package"
            ><span>{{ t('distribution.aptPackage') }}</span>
              <input
                id="dist-apt-package"
                v-model="aptPackage"
                :disabled="view.managed.apt_package"
              >
            </label>
            <label
              class="field"
              for="dist-apt-key"
            ><span>{{ t('distribution.aptKey') }}</span>
              <input
                id="dist-apt-key"
                v-model="aptKeyURL"
                :disabled="view.managed.apt_key_url"
              >
            </label>
            <label
              class="field"
              for="dist-apt-fp"
            ><span>{{ t('distribution.aptFingerprint') }}</span>
              <input
                id="dist-apt-fp"
                v-model="aptFingerprint"
                :disabled="view.managed.apt_fingerprint"
              >
            </label>
            <label
              class="field"
              for="dist-image"
            ><span>{{ t('distribution.image') }}</span>
              <input
                id="dist-image"
                v-model="image"
                :disabled="view.managed.image"
              >
            </label>
            <label
              class="field"
              for="dist-token"
            ><span>{{ t('distribution.credential') }}</span>
              <input
                id="dist-token"
                v-model="token"
                type="password"
                autocomplete="off"
                :disabled="view.managed.token"
                :placeholder="view.credential_configured ? t('distribution.credentialSet') : ''"
              >
            </label>
            <p class="caption">
              {{ t('distribution.credentialHelp') }}
            </p>
            <div class="panel-actions">
              <AppButton
                :pending="pending === 'save'"
                :disabled="pending !== ''"
                @click="save"
              >
                {{ t('distribution.save') }}
              </AppButton>
            </div>
          </article>
          <article
            v-if="view.manifest"
            class="card"
          >
            <h2>{{ view.manifest.version }} · {{ view.manifest.channel }}</h2>
            <p>{{ t('distribution.protocol') }} {{ view.manifest.protocol_version }}</p>
            <p>{{ t('distribution.released') }} {{ view.manifest.released_at }}</p>
            <ul>
              <li
                v-for="artifact in view.manifest.artifacts"
                :key="artifact.os + artifact.arch + artifact.kind"
              >
                {{ artifact.os }}/{{ artifact.arch }} {{ artifact.kind }} · {{ artifact.sha256.slice(0, 12) }}
              </li>
            </ul>
            <p
              v-for="imageRef in view.manifest.images"
              :key="imageRef.digest"
              class="mono"
            >
              {{ imageRef.reference }} {{ imageRef.digest }}
            </p>
          </article>
          <article
            v-if="view.source === 'custom'"
            class="card distribution-install"
          >
            <h2>{{ t('distribution.install') }}</h2>
            <p class="summary">
              {{ t('distribution.installHelp') }}
            </p>
            <label
              class="field"
              for="dist-os"
            ><span>{{ t('distribution.os') }}</span>
              <AppSelect
                id="dist-os"
                v-model="osName"
                :label="t('distribution.os')"
                :options="[{ value: 'linux', label: 'Linux' }]"
              />
            </label>
            <label
              class="field"
              for="dist-arch"
            ><span>{{ t('distribution.arch') }}</span>
              <AppSelect
                id="dist-arch"
                v-model="arch"
                :label="t('distribution.arch')"
                :options="[{ value: 'amd64', label: 'amd64' }, { value: 'arm64', label: 'arm64' }]"
              />
            </label>
            <AppButton
              variant="secondary"
              :pending="pending === 'grant'"
              :disabled="!view.available || pending !== ''"
              @click="grant"
            >
              {{ t('distribution.command') }}
            </AppButton>
            <div
              v-if="command"
              class="code-copy"
            >
              <pre>{{ command }}</pre>
              <button
                type="button"
                class="icon-button"
                :aria-label="t('redesign.copy')"
                @click="copy(command)"
              >
                {{ t('redesign.copy') }}
              </button>
            </div>
            <p
              v-if="downloadToken"
              class="alert"
              role="status"
            >
              AFLOW_DOWNLOAD_TOKEN={{ downloadToken }}
            </p>
          </article>
        </div>
      </template>
    </section>
  </AuthGate>
</template>
