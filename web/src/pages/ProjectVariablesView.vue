<script setup lang="ts">
import { computed, inject, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AuthGate from '../components/AuthGate.vue'
import Breadcrumbs from '../components/Breadcrumbs.vue'
import ErrorState from '../components/ErrorState.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'
import VariableList from '../components/VariableList.vue'
import { allows, apiCode, getProject, type Project } from '../api/identity'
import { useIdentityText } from '../composables/identityText'
import { shellProject } from '../composables/shell'
import { useSessionStore } from '../stores/session'

const route = useRoute()
const session = useSessionStore()
const { t } = useI18n()
const { errorText } = useIdentityText()
const project = ref<Project>()
const contextProject = inject(shellProject)
watch(project, value => { if (contextProject) contextProject.value = value })
const error = ref('')
const retry = ref(0)
const secret = computed(() => route.name === 'project-secrets')
const title = computed(() => t(secret.value ? 'variables.secrets' : 'variables.title'))
const writable = computed(() => allows(project.value, secret.value ? 'secret.manage' : 'variable.manage'))

watch([() => route.params.id, () => session.user?.id, retry], async ([id, userID], _, onCleanup) => {
  project.value = undefined
  error.value = ''
  if (typeof id !== 'string' || !userID) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const response = await getProject(id)
    if (!current) return
    if (response.status === 200 && response.body?.project) project.value = response.body.project
    else error.value = response.status === 404 ? t('identity.notFound') : errorText(apiCode(response.body) || 'unknown')
  } catch {
    if (current) error.value = errorText('network')
  }
}, { immediate: true })
</script>

<template>
  <AuthGate>
    <section>
      <h1 v-if="!project">
        {{ title }}
      </h1>
      <ErrorState
        v-if="error"
        :message="error"
        @retry="retry++"
      />
      <SkeletonBlock v-else-if="!project" />
      <template v-else>
        <Breadcrumbs
          :items="[
            { label: t('nav.projects'), to: '/projects' },
            { label: project.name, to: `/projects/${project.id}` },
            { label: title },
          ]"
        />
        <div class="panel">
          <VariableList
            :project-id="project.id"
            :secret="secret"
            :writable="writable"
            page-heading
          />
        </div>
      </template>
    </section>
  </AuthGate>
</template>
