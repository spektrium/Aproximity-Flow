<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import AppButton from '../../components/AppButton.vue'
import AppModal from '../../components/AppModal.vue'
import Breadcrumbs from '../../components/Breadcrumbs.vue'
import DataTable from '../../components/DataTable.vue'
import FeatureGate from '../../components/FeatureGate.vue'
import FormField from '../../components/FormField.vue'
import ScreenState from '../../components/ScreenState.vue'
import { useToasts } from '../../stores/toasts'
import { can, delay } from '../actions'
import { catalog, palette, type CatalogSpec } from '../catalog'
import {
  artifacts,
  audit,
  deliveries,
  environments,
  integrations,
  jobs,
  lintSample,
  organizations,
  pipelines,
  previewToken,
  projects,
  queue,
  runners,
  type TableRow,
} from '../fixtures'
import { usePreviewStore } from '../store'
import { useExampleView } from '../view'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const store = usePreviewStore()
const toasts = useToasts()
const { role, users, schedules, pending } = storeToRefs(store)
const { view, pending: viewPending, clearView } = useExampleView()
const values = reactive<Record<string, string>>({})
const errors = reactive<Record<string, string>>({})
const formPending = ref(false)
const tokenOpen = ref(false)
const inviteOpen = ref(false)
const pauseOpen = ref(false)
const inviteName = ref('')
const inviteEmail = ref('')
const inviteError = ref('')
const lintText = ref(lintSample)
const lintError = ref('')

const staticTables: Record<string, TableRow[]> = {
  projects, pipelines, jobs, runners, organizations, integrations, artifacts, environments, queue, audit, deliveries,
}

const spec = computed(() => catalog.find((item) => item.id === route.meta.screen) ?? catalog[0] as CatalogSpec)
const crumbs = computed(() => spec.value.crumbs.map((crumb) => ({ label: t(crumb.labelKey), to: crumb.to })))
const columns = computed(() => (spec.value.columns ?? []).map((column) => ({ key: column.key, label: t(column.labelKey) })))
const allowed = computed(() => !spec.value.permission || can(role.value, spec.value.permission))
const rows = computed(() => {
  if (spec.value.table === 'users') {
    return users.value.map((user) => ({ id: user.id, cells: { name: user.name, email: user.email, role: user.role, status: user.status } }))
  }
  if (spec.value.table === 'schedules') {
    return schedules.value.map((item) => ({ id: item.id, cells: { name: item.name, cron: item.cron, state: item.state } }))
  }
  return spec.value.table ? staticTables[spec.value.table] ?? [] : []
})

watch(() => spec.value.id, () => {
  Object.keys(values).forEach((key) => { delete values[key] })
  Object.keys(errors).forEach((key) => { delete errors[key] })
  if (spec.value.id === 'projectSettings') {
    values.name = String(route.params.id ?? 'web')
    values.branch = 'main'
    values.timeout = '60'
  }
  if (spec.value.id === 'profile') values.name = 'Ada'
}, { immediate: true })

function validate() {
  Object.keys(errors).forEach((key) => { delete errors[key] })
  for (const field of spec.value.fields ?? []) {
    if (field.required && !values[field.name]?.trim()) errors[field.name] = t('preview.errors.required')
  }
  if (spec.value.id === 'setup' && values.password && values.password.length < 8) errors.password = t('preview.errors.short')
  if (spec.value.id === 'setup' && values.password !== values.confirm) errors.confirm = t('preview.errors.mismatch')
  if (spec.value.id === 'integrationNew' && values.url && !values.url.startsWith('https://')) errors.url = t('preview.errors.https')
  return Object.keys(errors).length === 0
}

async function submit() {
  if (formPending.value || pending.value) return
  if (!allowed.value || !validate()) return
  formPending.value = true
  await delay(250)
  formPending.value = false
  if (spec.value.id === 'login' && values.password === 'wrong') {
    errors.password = t('preview.errors.credentials')
    return
  }
  if (spec.value.id === 'runnerNew') {
    tokenOpen.value = true
    return
  }
  toasts.push('success', t('preview.toast.saved'))
  if (spec.value.id === 'login' || spec.value.id === 'setup') await router.push('/')
}

async function sendInvite() {
  inviteError.value = ''
  if (!inviteName.value.trim() || !inviteEmail.value.trim()) {
    inviteError.value = t('preview.errors.required')
    return
  }
  const code = await store.invite(inviteName.value.trim(), inviteEmail.value.trim())
  if (code === 'ok') {
    inviteOpen.value = false
    inviteName.value = ''
    inviteEmail.value = ''
    toasts.push('success', t('preview.toast.saved'))
    return
  }
  if (code !== 'busy') toasts.push('error', t(`preview.errors.${code}`))
}

async function pause() {
  const code = await store.pauseSchedule('nightly')
  if (code !== 'busy') pauseOpen.value = false
  if (code === 'ok') toasts.push('success', t('preview.toast.paused'))
  else if (code !== 'busy') toasts.push('error', t(`preview.errors.${code}`))
}

async function checkLint() {
  if (formPending.value) return
  lintError.value = ''
  if (!lintText.value.includes('image:')) {
    lintError.value = t('preview.errors.lint')
    return
  }
  formPending.value = true
  await delay(200)
  formPending.value = false
  toasts.push('success', t('preview.toast.saved'))
}

async function savedToken() {
  tokenOpen.value = false
  await router.push('/runners')
}
</script>

<template>
  <Breadcrumbs :items="crumbs" />
  <ScreenState
    :view="view"
    :pending="viewPending"
    @retry="clearView"
  >
    <header class="page-head">
      <div>
        <h1>{{ t(spec.titleKey) }}</h1>
        <p
          v-if="spec.id === 'projectSettings'"
          class="summary"
        >
          {{ route.params.id }}
        </p>
      </div>
      <div class="action-row">
        <FeatureGate :allowed="spec.id === 'runners' && can(role, 'runners:write')">
          <RouterLink
            class="btn"
            data-variant="primary"
            to="/runners/new"
          >{{ t('preview.actions.newRunner') }}</RouterLink>
        </FeatureGate>
        <FeatureGate :allowed="spec.id === 'integrations' && can(role, 'integrations:write')">
          <RouterLink
            class="btn"
            data-variant="primary"
            to="/admin/integrations/new"
          >{{ t('preview.actions.addIntegration') }}</RouterLink>
        </FeatureGate>
        <FeatureGate :allowed="spec.id === 'integrations'">
          <RouterLink
            class="btn"
            data-variant="secondary"
            to="/admin/integrations/deliveries"
          >{{ t('preview.actions.deliveries') }}</RouterLink>
        </FeatureGate>
        <FeatureGate :allowed="spec.id === 'users' && can(role, 'identity:write')">
          <AppButton @click="inviteOpen = true">
            {{ t('preview.actions.invite') }}
          </AppButton>
        </FeatureGate>
        <FeatureGate :allowed="spec.id === 'schedules' && can(role, 'pipelines:write')">
          <AppButton
            variant="secondary"
            :disabled="schedules[0]?.state !== 'active'"
            @click="pauseOpen = true"
          >
            {{ t('preview.actions.pause') }}
          </AppButton>
        </FeatureGate>
      </div>
    </header>

    <template v-if="spec.kind === 'dashboard'">
      <p class="caption">
        {{ t('preview.sample') }}
      </p>
      <div class="stat-grid">
        <article class="card">
          <h2>{{ t('preview.cards.running') }}</h2><p>1</p>
        </article>
        <article class="card">
          <h2>{{ t('preview.cards.failed') }}</h2><p>3</p>
        </article>
        <article class="card">
          <h2>{{ t('preview.cards.runners') }}</h2><p>1</p>
        </article>
        <article class="card">
          <h2>{{ t('preview.cards.queue') }}</h2><p>2</p>
        </article>
      </div>
      <h2>{{ t('preview.screens.pipelines') }}</h2>
      <DataTable
        :columns="[
          { key: 'number', label: t('preview.columns.number') },
          { key: 'title', label: t('preview.columns.title') },
          { key: 'status', label: t('preview.columns.status') },
        ]"
        :rows="pipelines"
        link-key="number"
      />
      <h2>{{ t('preview.allScreens') }}</h2>
      <ul class="screen-index">
        <li
          v-for="item in palette"
          :key="item.path"
        >
          <RouterLink :to="item.path">{{ t(item.titleKey) }}</RouterLink>
        </li>
      </ul>
    </template>

    <DataTable
      v-else-if="spec.kind === 'table'"
      :columns="columns"
      :rows="rows"
      :link-key="columns[0]?.key"
    />

    <form
      v-else-if="spec.kind === 'form'"
      class="form-card"
      @submit.prevent="submit"
    >
      <p
        v-if="!allowed"
        class="summary"
      >
        {{ t('preview.reasons.noWrite') }}
      </p>
      <FormField
        v-for="field in spec.fields"
        :key="field.name"
        :label="t(field.labelKey)"
        :name="field.name"
        :error="errors[field.name]"
      >
        <textarea
          v-if="field.type === 'textarea'"
          :id="field.name"
          v-model="values[field.name]"
          :disabled="!allowed"
          :aria-invalid="errors[field.name] ? 'true' : undefined"
          :aria-describedby="errors[field.name] ? `${field.name}-error` : undefined"
        />
        <input
          v-else
          :id="field.name"
          v-model="values[field.name]"
          :type="field.type === 'password' ? 'password' : 'text'"
          :autocomplete="field.autocomplete"
          :disabled="!allowed"
          :aria-invalid="errors[field.name] ? 'true' : undefined"
          :aria-describedby="errors[field.name] ? `${field.name}-error` : undefined"
        >
      </FormField>
      <FeatureGate :allowed="allowed">
        <AppButton
          type="submit"
          :pending="formPending"
        >
          {{ t(spec.submitKey ?? 'preview.actions.save') }}
        </AppButton>
      </FeatureGate>
    </form>

    <section v-else-if="spec.kind === 'analytics'">
      <div
        class="bars"
        aria-hidden="true"
      >
        <span /><span /><span />
      </div>
      <p class="caption">
        {{ t('preview.layoutSample') }}
      </p>
    </section>

    <section v-else-if="spec.kind === 'features'">
      <p
        id="feature-reason"
        class="summary"
      >
        {{ t('preview.featuresLater') }}
      </p>
      <label class="check-row">
        <input
          type="checkbox"
          disabled
          aria-describedby="feature-reason"
        >
        {{ t('preview.screens.pipelines') }}
      </label>
    </section>

    <section v-else-if="spec.kind === 'health'">
      <div class="cards">
        <article class="card">
          <h2>{{ t('status.process') }}</h2><p>{{ t('live.ok') }}</p>
        </article>
        <article class="card">
          <h2>{{ t('status.database') }}</h2><p>{{ t('check.up') }}</p>
        </article>
        <article class="card">
          <h2>{{ t('status.schema') }}</h2><p>01</p>
        </article>
      </div>
      <p class="summary">
        {{ t('preview.healthNote') }}
      </p>
    </section>

    <section v-else-if="spec.kind === 'lint'">
      <p class="summary">
        {{ t('preview.lintHelp') }}
      </p>
      <FormField
        :label="t('preview.screens.lint')"
        name="lint"
        :error="lintError"
      >
        <textarea
          id="lint"
          v-model="lintText"
          :aria-invalid="lintError ? 'true' : undefined"
          :aria-describedby="lintError ? 'lint-error' : undefined"
        />
      </FormField>
      <AppButton
        :pending="formPending"
        @click="checkLint"
      >
        {{ t('preview.actions.check') }}
      </AppButton>
    </section>
  </ScreenState>

  <AppModal
    :open="tokenOpen"
    :title="t('preview.screens.runnerNew')"
    :description="t('preview.tokenOnce')"
    @update:open="tokenOpen = $event"
  >
    <p class="mono">
      {{ previewToken }}
    </p>
    <div class="modal-actions">
      <AppButton @click="savedToken">
        {{ t('preview.actions.savedToken') }}
      </AppButton>
    </div>
  </AppModal>
  <AppModal
    :open="inviteOpen"
    :title="t('preview.inviteTitle')"
    @update:open="inviteOpen = $event"
  >
    <FormField
      :label="t('preview.fields.name')"
      name="invite-name"
      :error="inviteError"
    >
      <input
        id="invite-name"
        v-model="inviteName"
        type="text"
      >
    </FormField>
    <FormField
      :label="t('preview.fields.email')"
      name="invite-email"
    >
      <input
        id="invite-email"
        v-model="inviteEmail"
        type="text"
        autocomplete="off"
      >
    </FormField>
    <div class="modal-actions">
      <AppButton
        :pending="pending === 'invite'"
        @click="sendInvite"
      >
        {{ t('preview.actions.sendInvite') }}
      </AppButton>
    </div>
  </AppModal>
  <AppModal
    :open="pauseOpen"
    :title="t('preview.pauseTitle')"
    :description="t('preview.pauseBody')"
    @update:open="pauseOpen = $event"
  >
    <div class="modal-actions">
      <AppButton
        variant="secondary"
        @click="pauseOpen = false"
      >
        {{ t('preview.actions.keepActive') }}
      </AppButton>
      <AppButton
        variant="danger"
        :pending="pending === 'pause'"
        @click="pause"
      >
        {{ t('preview.actions.confirmPause') }}
      </AppButton>
    </div>
  </AppModal>
</template>
