<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { storeToRefs } from 'pinia'
import { VisuallyHidden } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import AppButton from '../components/AppButton.vue'
import SourceNotice from '../components/SourceNotice.vue'
import { useSystemStore } from '../stores/system'

const { t, locale } = useI18n()
const documentationURL = (() => {
  const value = import.meta.env.VITE_AFLOW_DOCS_URL?.trim()
  if (!value) return undefined
  try {
    const url = new URL(value)
    if ((url.protocol === 'https:' || url.protocol === 'http:') && !url.username && !url.password) {
      return url.href
    }
  } catch {
    return undefined
  }
  return undefined
})()

const store = useSystemStore()
const { loading, pending, errorCode, requestID, liveness, readiness, features } = storeToRefs(store)

onMounted(() => {
  if (features.value.length === 0) {
    void store.load()
  }
})

const errorText = computed(() => {
  if (!errorCode.value) return ''
  const key = `errors.${errorCode.value}`
  const translated = t(key)
  return translated === key ? t('errors.unknown') : translated
})

function featureLabel(id: string) {
  const key = `features.${id}`
  const translated = t(key)
  return translated === key ? id : translated
}

function labeled(group: string, value: string | undefined) {
  if (!value) return t('status.none')
  const key = `${group}.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}

function formatTime(value: string) {
  const stamp = new Date(value)
  return Number.isNaN(stamp.getTime()) ? value : stamp.toLocaleString(locale.value)
}

function dependencyLabel(ids: string[]) {
  if (ids.length === 0) return t('status.none')
  return ids.map((id) => featureLabel(id)).join(', ')
}
</script>

<template>
  <section :aria-busy="pending">
    <header class="page-head">
      <div>
        <h1>{{ t('status.title') }}</h1>
        <p class="summary">
          {{ t('status.summary') }}
        </p>
        <a
          v-if="documentationURL"
          :href="documentationURL"
        >{{ t('shell.documentation') }}</a>
      </div>
      <AppButton
        class="button"
        data-testid="refresh"
        :pending="pending"
        :aria-describedby="pending ? 'refresh-reason' : undefined"
        @click="store.load()"
      >
        {{ pending ? t('status.checking') : t('status.refresh') }}
      </AppButton>
    </header>
    <p
      v-if="pending"
      id="refresh-reason"
      class="caption"
    >
      {{ t('status.pendingReason') }}
    </p>

    <div
      v-if="errorCode"
      class="alert"
      role="alert"
    >
      <div>
        <p>{{ errorText }}</p>
        <p
          v-if="requestID"
          class="caption"
        >
          {{ t('status.request') }} <span class="mono">{{ requestID }}</span>
        </p>
      </div>
    </div>

    <div
      v-if="loading && !liveness"
      class="cards"
      role="status"
    >
      <VisuallyHidden>{{ t('status.loading') }}</VisuallyHidden>
      <article
        v-for="name in ['process', 'database', 'schema']"
        :key="name"
        class="card skeleton"
        aria-hidden="true"
      >
        <span /><span /><span />
      </article>
    </div>

    <div
      v-else-if="liveness && readiness"
      class="cards"
    >
      <article
        class="card"
        data-testid="check-process"
      >
        <h2>{{ t('status.process') }}</h2>
        <p :class="liveness.live ? 'state state-ok' : 'state state-draining'">
          {{ liveness.live ? t('live.ok') : t('live.draining') }}
        </p>
        <dl>
          <div class="metric">
            <dt>{{ t('status.version') }}</dt>
            <dd class="mono">
              {{ liveness.version }}
              <template v-if="liveness.revision">
                · {{ liveness.revision }}
              </template>
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.time') }}</dt>
            <dd>
              <time
                class="mono"
                :datetime="liveness.time"
                :title="liveness.time"
              >{{ formatTime(liveness.time) }}</time>
            </dd>
          </div>
        </dl>
        <SourceNotice :offered="liveness.source_url" />
      </article>

      <article
        class="card"
        data-testid="check-database"
      >
        <h2>{{ t('status.database') }}</h2>
        <p :class="readiness.checks.database.status === 'up' ? 'state state-up' : 'state state-down'">
          {{ readiness.checks.database.status === 'up' ? t('check.up') : t('check.down') }}
        </p>
        <dl>
          <div
            v-if="readiness.checks.database.latency_ms !== undefined"
            class="metric"
          >
            <dt>{{ t('status.latency') }}</dt>
            <dd class="mono">
              {{ readiness.checks.database.latency_ms }} ms
            </dd>
          </div>
        </dl>
      </article>

      <article
        class="card"
        data-testid="check-schema"
      >
        <h2>{{ t('status.schema') }}</h2>
        <p :class="readiness.checks.schema.status === 'up' ? 'state state-up' : 'state state-down'">
          {{ readiness.checks.schema.status === 'up' ? t('check.up') : t('check.down') }}
        </p>
        <dl>
          <div class="metric">
            <dt>{{ t('status.schemaVersion') }}</dt>
            <dd class="mono">
              {{ readiness.checks.schema.version ?? t('status.none') }}
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.requiredSchema') }}</dt>
            <dd class="mono">
              {{ readiness.checks.schema.required ?? t('status.none') }}
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.migration') }}</dt>
            <dd class="mono">
              {{ labeled('migrationState', readiness.checks.schema.migration) }}
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.phase') }}</dt>
            <dd class="mono">
              {{ readiness.checks.schema.phase || t('status.none') }}
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.revision') }}</dt>
            <dd class="mono">
              {{ readiness.checks.schema.revision || t('status.none') }}
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.channel') }}</dt>
            <dd class="mono">
              {{ labeled('channelName', readiness.checks.schema.channel) }}
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.runnerProtocol') }}</dt>
            <dd class="mono">
              {{ readiness.checks.schema.runner_protocol ?? t('status.none') }}
            </dd>
          </div>
          <div class="metric">
            <dt>{{ t('status.moduleAbi') }}</dt>
            <dd class="mono">
              {{ readiness.checks.schema.module_abi_min ?? t('status.none') }}–{{ readiness.checks.schema.module_abi_max ?? t('status.none') }}
            </dd>
          </div>
        </dl>
      </article>
    </div>

    <h2>{{ t('status.features') }}</h2>
    <p class="caption">
      {{ t('status.featuresHelp') }}
    </p>
    <div class="panel">
      <p
        v-if="!loading && features.length === 0"
        class="empty"
      >
        {{ t('status.noFeatures') }}
      </p>
      <div
        v-else
        class="table-wrap"
      >
        <table>
          <thead>
            <tr>
              <th scope="col">
                {{ t('status.name') }}
              </th>
              <th scope="col">
                {{ t('status.state') }}
              </th>
              <th scope="col">
                {{ t('status.enabled') }}
              </th>
              <th scope="col">
                {{ t('status.dependencies') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="feature in features"
              :key="feature.id"
            >
              <th scope="row">
                {{ featureLabel(feature.id) }}
              </th>
              <td>
                <span :class="feature.status === 'implemented' ? 'state state-ok' : 'state state-planned'">
                  {{ feature.status === 'implemented' ? t('featureStatus.implemented') : t('featureStatus.planned') }}
                </span>
              </td>
              <td>{{ feature.enabled ? t('status.yes') : t('status.no') }}</td>
              <td>{{ dependencyLabel(feature.dependencies) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>
