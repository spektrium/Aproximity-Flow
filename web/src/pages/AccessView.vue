<script setup lang="ts">
import { permissionGroups } from '../composables/permissionGroups'
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getJSON, sendJSON } from '../api/client'
import { getOrganization, listProjects, type Member, type Project } from '../api/identity'
import { useSessionStore } from '../stores/session'
import AppButton from '../components/AppButton.vue'
import AppDrawer from '../components/AppDrawer.vue'
import SkeletonBlock from '../components/SkeletonBlock.vue'

interface Group { can_edit:boolean; id:string; name:string; description:string; slug:string; parent_id:string|null }
interface Role { id:string; name:string; description:string; scope:string; permissions:string[] }
interface Binding { id:string; user_id:string; subject_group:string; group_id:string; project_id:string; builtin:string; role_id:string }
interface Activity { id:string; actor_id:string; action:string; object_id:string; created_at:string }
interface Directory { activity:Activity[]; manage:boolean; groups:Group[]; roles:Role[]; bindings:Binding[]; catalog:string[] }
interface Preview { confirm:string; impact:Record<string,[string,string]> }
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const { t, te } = useI18n()
const org = String(route.params.id)
const group = String(route.params.group || '')
const base = '/organizations/'+encodeURIComponent(org)+'/access'
const api = '/api/v1'+base
const orgName = ref('')
const directory = ref<Directory>()
const members = ref<Member[]>([])
const projects = ref<Project[]>([])
const current = computed(() => directory.value?.groups.find(g => g.id === group))
const children = computed(() => {
  const groups = directory.value?.groups ?? []
  const visible = new Set(groups.map(g => g.id))
  return groups.filter(g => (g.parent_id && visible.has(g.parent_id) ? g.parent_id : '') === group)
})
const local = computed(() => {
  const visible = new Set(directory.value?.groups.map(g => g.id))
  return projects.value.filter(p => (p.group_id && visible.has(p.group_id) ? p.group_id : '') === group)
})
const parent = computed(() => directory.value?.groups.find(g => g.id === current.value?.parent_id))
const failure = ref('')
const saved = ref(false)
const pending = ref(false)
const tab = ref('groups')
const search = ref('')
const matches = (name:string) => name.toLowerCase().includes(search.value.trim().toLowerCase())
const tabs = computed(() => directory.value?.manage ? ['groups','members','roles','effective','activity'] : ['groups'])
async function load() {
  failure.value = ''
  try {
    const [res, list] = await Promise.all([getJSON<Directory>(api),listProjects()])
    if (res.status !== 200 || list.status !== 200) throw Error()
    const detail = await getOrganization(org)
    if (detail.status !== 200) throw Error()
    orgName.value = detail.body.organization.name
    members.value = res.body.manage ? detail.body.members : []
    projects.value = list.body.items.filter(p => p.organization_id === org)
    directory.value = res.body
    if (group && !current.value) directory.value = undefined
    if (!directory.value) throw Error()
  } catch { directory.value = undefined; failure.value = t('access.error') }
}
onMounted(load)
const action = ref('')
const target = ref('')
const name = ref('')
const slug = ref('')
const description = ref('')
const scope = ref('group')
const permissions = ref<string[]>([])
const destination = ref('')
const subject = ref('')
const selectedRole = ref('')
const projectID = ref('')
const preview = ref<Preview>()
const draft = ref<Record<string,unknown>>({})
const message = ref('')
const available = computed(() => directory.value?.roles.filter(r => r.scope === scope.value) ?? [])
const subjectLabel = (item:Binding) => members.value.find(m => m.user_id === item.user_id)?.username || directory.value?.groups.find(g => g.id === item.subject_group)?.name || '—'
const scopeLabel = (item:Binding) => projects.value.find(p => p.id === item.project_id)?.name || directory.value?.groups.find(g => g.id === item.group_id)?.name || orgName.value
const roleLabel = (item:Binding) => item.builtin ? t('access.'+(item.builtin === 'admin' ? 'maintainer' : item.builtin)) : directory.value?.roles.find(r => r.id === item.role_id)?.name
const permissionSearch = ref('')
const describe = (key:string) => {
  const path = 'access.'+key.replaceAll('.', '_')
  return te(path) ? t(path) : t('ux.unknown')
}
const catalog = computed(() => directory.value?.catalog.filter(key => (key+' '+describe(key)).toLowerCase().includes(permissionSearch.value.trim().toLowerCase())) ?? [])
const page = ref(1)
const pageSize = 25
watch([tab,search,directory], () => { page.value = 1 })
const ancestors = computed(() => {
  const ids = new Set<string>()
  let node = current.value?.parent_id
  while (node && !ids.has(node)) {
    ids.add(node)
    node = directory.value?.groups.find(g => g.id === node)?.parent_id
  }
  return ids
})
const inherited = (b:Binding) => !!group && ((!b.group_id && !b.project_id) || ancestors.value.has(b.group_id))
const memberName = (id:string) => members.value.find(m => m.user_id === id)?.display_name
const memberLabel = (id:string) => members.value.find(m => m.user_id === id)?.username ?? id
const eventTarget = (id:string) => directory.value?.groups.find(g => g.id === id)?.name || directory.value?.roles.find(r => r.id === id)?.name || projects.value.find(p => p.id === id)?.name || id
const events = computed(() => (directory.value?.activity ?? []).filter(a => matches([a.action,eventTarget(a.object_id),memberLabel(a.actor_id)].join(' '))))
const bindings = computed(() => directory.value?.bindings.filter(b => (!group || inherited(b) || b.group_id === group || b.subject_group === group || local.value.some(p => p.id === b.project_id)) && matches([memberName(b.user_id),subjectLabel(b),scopeLabel(b),roleLabel(b)].join(' '))) ?? [])
const inspectUser = ref('')
const inspectProject = ref('')
function open(kind:string, item?:Group|Role|Project|Binding, clone=false) {
  permissionSearch.value = ''
  action.value = kind
  target.value = item && !clone ? item.id : crypto.randomUUID()
  name.value = item && 'name' in item ? item.name : item && 'user_id' in item ? [subjectLabel(item),scopeLabel(item),roleLabel(item)].join(' · ') : ''
  description.value = item && 'description' in item ? item.description : ''
  slug.value = item && 'slug' in item ? item.slug : ''
  permissions.value = item && 'permissions' in item ? [...(item.permissions ?? [])] : []
  scope.value = item && 'scope' in item ? item.scope : group ? 'group' : 'organization'
  projectID.value = ''
  destination.value = kind === 'group.create' || kind === 'grant' ? group : ''
  subject.value = ''
  selectedRole.value = 'read'
  message.value = ''
  preview.value = undefined
  saved.value = false
}
async function submit() {
  if (pending.value) return
  pending.value = true
  message.value = ''
  try {
    if (!preview.value) {
      const change:Record<string,unknown> = { action:action.value,id:target.value }
      if (action.value.endsWith('.create') || action.value.endsWith('.edit')) {
        Object.assign(change, { name:name.value,description:description.value })
        if (action.value.startsWith('group')) change.slug = slug.value
        else Object.assign(change,{ scope:scope.value,permissions:permissions.value })
      }
      if (action.value.endsWith('.move') || action.value === 'group.create') change.group_id = destination.value || null
      if (action.value === 'grant') {
        if (scope.value === 'group') change.group_id = destination.value
        if (scope.value === 'project') change.project_id = projectID.value
        if (subject.value.startsWith('group:')) change.subject_group = subject.value.slice(6)
        else change.user_id = subject.value
        const binding:Binding = { id:target.value, user_id:String(change.user_id || ''), subject_group:String(change.subject_group || ''), project_id:String(change.project_id || ''), group_id:String(change.group_id || ''), builtin:'', role_id:'' }
        if (selectedRole.value.includes('-')) binding.role_id = selectedRole.value
        else binding.builtin = selectedRole.value
        name.value = [subjectLabel(binding),scopeLabel(binding),roleLabel(binding)].join(' · ')
        change[selectedRole.value.includes('-') ? 'role_id' : 'builtin'] = selectedRole.value
      }
      draft.value = change
    }
    const res = await sendJSON<Preview>(api,'POST',{...draft.value,confirm:preview.value?.confirm},session.csrf)
    if (res.status === 403 || res.status === 404) { directory.value = undefined; failure.value = t('access.error'); return }
    if (res.status !== 200) { preview.value = undefined; message.value = t('access.invalid'); return }
    if (!preview.value) { preview.value = res.body; return }
    action.value = ''
    saved.value = true
    await load()
  } catch { message.value = t('access.error') } finally { pending.value = false }
}
function impactName(key:string) {
  if (key.includes(' / ')) return key
  const [p,u] = key.split('/')
  return [projects.value.find(x => x.id === p)?.name ?? p, members.value.find(x => x.user_id === u)?.username ?? u].join(' / ')
}
</script>
<template>
  <section class="directory">
    <p
      v-if="failure"
      class="alert"
      role="alert"
    >
      {{ failure }}
      <button
        type="button"
        class="btn"
        data-variant="secondary"
        @click="load"
      >
        {{ t('status.refresh') }}
      </button>
    </p>
    <SkeletonBlock v-else-if="!directory" />
    <template v-else>
      <ol class="crumbs">
        <li><RouterLink :to="'/organizations/'+org">{{ orgName }}</RouterLink></li>
        <li><RouterLink :to="base">{{ t('access.groups') }}</RouterLink></li>
        <li v-if="parent">
          <RouterLink :to="base+'/'+parent.id">{{ parent.name }}</RouterLink>
        </li>
        <li v-if="current">
          {{ current.name }}
        </li>
      </ol>
      <header class="page-head">
        <div>
          <h1>{{ current?.name || t('access.groups') }}</h1><p class="summary">
            {{ current?.description || orgName }}
          </p>
        </div>
        <AppButton
          v-if="current?.can_edit && tab === 'groups'"
          variant="secondary"
          @click="open('group.edit',current)"
        >
          {{ t('access.edit') }}
        </AppButton>
        <AppButton
          v-if="tab === 'groups' ? (directory.manage || current?.can_edit) : directory.manage && ['members','roles'].includes(tab)"
          @click="open(tab === 'groups' ? 'group.create' : tab === 'roles' ? 'role.create' : 'grant')"
        >
          {{ t(tab === 'members' ? 'access.grant' : 'access.create') }}
        </AppButton>
      </header>
      <div class="toolbar">
        <AppButton
          v-for="key in tabs"
          :key="key"
          :variant="tab === key ? 'secondary' : 'ghost'"
          :pressed="tab === key"
          @click="tab=key; search=''"
        >
          {{ t('access.'+key) }}
        </AppButton>
        <input
          v-if="tab !== 'effective'"
          v-model="search"
          type="search"
          class="app-control"
          :aria-label="t('access.search')"
          :placeholder="t('access.search')"
        >
      </div>
      <p
        v-if="saved"
        role="status"
      >
        {{ t('access.saved') }}
      </p>
      <div
        v-if="tab === 'groups'"
        class="card"
      >
        <h2>{{ t('access.group') }}</h2>
        <p
          v-if="!children.length"
          class="summary"
        >
          {{ t('access.empty') }}
        </p>
        <div
          v-for="g in children.filter(g => matches(g.name))"
          :key="g.id"
          class="entry"
        >
          <div>
            <RouterLink :to="base+'/'+g.id">{{ g.name }}</RouterLink><p class="summary">
              {{ g.description || g.slug }}
            </p>
          </div>
          <template v-if="g.can_edit">
            <AppButton
              v-for="key in directory.manage ? ['edit','move','delete'] : ['edit']"
              :key="key"
              variant="ghost"
              @click="open('group.'+key,g)"
            >
              {{ t('access.'+key) }}
            </AppButton>
          </template>
        </div>
        <h2>{{ t('nav.projects') }}</h2>
        <p
          v-if="!local.length"
          class="summary"
        >
          {{ t('access.empty') }}
        </p>
        <div
          v-for="p in local.filter(p => matches(p.name))"
          :key="p.id"
          class="entry"
        >
          <RouterLink :to="'/projects/'+p.id">{{ p.name }}</RouterLink>
          <RouterLink :to="'/projects/'+p.id+'/access'">{{ t('access.effective') }}</RouterLink>
          <AppButton
            v-if="directory.manage"
            variant="ghost"
            @click="open('project.move',p)"
          >
            {{ t('access.move') }}
          </AppButton>
        </div>
      </div>
      <div
        v-else-if="tab === 'roles'"
        class="card"
      >
        <p v-if="!directory.roles.length">
          {{ t('access.empty') }}
        </p>
        <div
          v-for="role in directory.roles.filter(r => matches(r.name))"
          :key="role.id"
          class="entry"
        >
          <div>
            <strong>{{ role.name }}</strong> · {{ t('access.'+role.scope) }} · {{ t('access.members') }} ({{ directory.bindings.filter(b => b.role_id === role.id).length }})
            <p class="summary">
              {{ role.description }} · {{ role.permissions.join(', ') }}
            </p>
          </div>
          <AppButton
            variant="ghost"
            @click="open('role.edit',role)"
          >
            {{ t('access.edit') }}
          </AppButton>
          <AppButton
            variant="ghost"
            @click="open('role.create',role,true)"
          >
            {{ t('access.clone') }}
          </AppButton>
          <AppButton
            variant="ghost"
            :disabled="directory.bindings.some(b => b.role_id === role.id)"
            @click="open('role.delete',role)"
          >
            {{ t('access.delete') }}
          </AppButton>
        </div>
      </div>
      <div
        v-else-if="tab === 'activity'"
        class="card"
      >
        <p class="summary">
          {{ t('access.latest') }}
        </p>
        <p v-if="!events.length">
          {{ t('access.empty') }}
        </p>
        <div
          v-for="event in events"
          :key="event.id"
          class="entry"
        >
          <strong>{{ memberLabel(event.actor_id) }}</strong>
          <span>{{ event.action }}</span>
          <span>{{ eventTarget(event.object_id) }}</span>
          <time :datetime="event.created_at">{{ new Date(event.created_at).toLocaleString($i18n.locale) }}</time>
        </div>
      </div>
      <form
        v-else-if="tab === 'effective'"
        class="card access-form"
        @submit.prevent="router.push({path:'/projects/'+inspectProject+'/access',query:{user:inspectUser}})"
      >
        <label>{{ t('access.user') }}
          <select
            v-model="inspectUser"
            class="app-control"
            required
          >
            <option
              v-for="m in members"
              :key="m.user_id"
              :value="m.user_id"
            >{{ m.username }} · {{ m.display_name }}</option>
          </select>
        </label>
        <label>{{ t('access.project') }}
          <select
            v-model="inspectProject"
            class="app-control"
            required
          >
            <option
              v-for="p in projects"
              :key="p.id"
              :value="p.id"
            >{{ p.name }}</option>
          </select>
        </label>
        <AppButton
          type="submit"
          :disabled="!inspectUser || !inspectProject"
        >
          {{ t('access.effective') }}
        </AppButton>
      </form>
      <div
        v-else
        class="card"
      >
        <p v-if="!bindings.length">
          {{ t('access.empty') }}
        </p>
        <div
          v-for="b in bindings.slice((page-1)*pageSize,page*pageSize)"
          :key="b.id"
          class="entry"
        >
          <div>
            <strong>{{ subjectLabel(b) }}</strong>
            <p class="summary">
              {{ b.subject_group ? t('access.group') : memberName(b.user_id) }}
            </p>
          </div>
          <RouterLink
            v-if="inherited(b)"
            :to="b.group_id ? base+'/'+b.group_id : base"
          >{{ t('access.inherited') }} · {{ scopeLabel(b) }}</RouterLink>
          <span v-else>{{ t('access.direct') }} · {{ scopeLabel(b) }}</span><span>{{ roleLabel(b) }}</span>
          <AppButton
            v-if="b.user_id && b.project_id"
            variant="ghost"
            @click="router.push({path:'/projects/'+b.project_id+'/access',query:{user:b.user_id}})"
          >
            {{ t('access.effective') }}
          </AppButton>
          <AppButton
            v-if="!inherited(b)"
            variant="ghost"
            @click="open('revoke',b)"
          >
            {{ t('access.revoke') }}
          </AppButton>
        </div>
        <div
          v-if="bindings.length > pageSize"
          class="toolbar"
        >
          <AppButton
            :disabled="page === 1"
            @click="page--"
          >
            {{ t('access.previous') }}
          </AppButton>
          <span>{{ page }} / {{ Math.ceil(bindings.length/pageSize) }}</span>
          <AppButton
            :disabled="page*pageSize >= bindings.length"
            @click="page++"
          >
            {{ t('access.next') }}
          </AppButton>
        </div>
      </div>
      <AppDrawer
        :open="!!action"
        :title="action ? t('access.'+action.split('.').pop()) : ''"
        :close-disabled="pending"
        @update:open="action=''"
      >
        <form
          class="access-form"
          @submit.prevent="submit"
        >
          <p
            v-if="message"
            role="alert"
          >
            {{ message }}
          </p>
          <template v-if="preview">
            <h2>{{ t('access.impact') }}</h2>
            <strong>{{ name || target }}</strong>
            <p v-if="!Object.keys(preview.impact).length">
              {{ t('access.unchanged') }}
            </p>
            <div
              v-for="(values,key) in preview.impact"
              :key="key"
            >
              <strong>{{ impactName(key) }}</strong><p>{{ values[0] || '—' }} → {{ values[1] || '—' }}</p>
            </div>
            <p class="summary">
              {{ t('access.policy') }}
            </p>
          </template>
          <template v-else>
            <template v-if="action.endsWith('.create') || action.endsWith('.edit')">
              <label>{{ t('access.name') }}<input
                v-model="name"
                class="app-control"
                required
                maxlength="80"
              ></label>
              <label v-if="action.startsWith('group')">{{ t('access.slug') }}<input
                v-model="slug"
                class="app-control"
                required
                pattern="[a-z0-9][a-z0-9\-]{0,62}"
              ></label>
              <label>{{ t('access.description') }}<textarea
                v-model="description"
                class="app-control"
                maxlength="500"
              /></label>
            </template>
            <template v-else-if="action !== 'grant'">
              <strong>{{ name || target }}</strong>
            </template>
            <label v-if="action === 'grant' || ['role.create','role.edit'].includes(action)">{{ t('access.scope') }}
              <select
                v-model="scope"
                class="app-control"
                @change="subject=''; selectedRole='read'"
              >
                <option
                  v-for="key in ['organization','group','project']"
                  :key="key"
                  :value="key"
                >{{ t('access.'+key) }}</option>
              </select>
            </label>
            <template v-if="['role.create','role.edit'].includes(action)">
              <p class="summary">
                {{ t('access.viewer') }}
              </p>
              <input
                v-model="permissionSearch"
                type="search"
                class="app-control"
                :aria-label="t('access.search')"
                :placeholder="t('access.search')"
              >
              <p v-if="!catalog.length">
                {{ t('access.empty') }}
              </p>
              <p>{{ t('identity.permissions') }} · {{ permissions.length }}</p>
              <section
                v-for="family in permissionGroups(catalog)"
                :key="family.label"
              >
                <h3>{{ t(family.label) }}</h3>
                <label
                  v-for="key in family.items"
                  :key="key" 
                  style="display:block"
                ><input
                  v-model="permissions"
                  type="checkbox"
                  :value="key"
                > {{ describe(key) }} <small>{{ key }}</small></label>
              </section>
              <p
                v-if="permissions.some(p => p !== 'pipeline.cancel')"
                class="summary"
              >
                {{ t('access.executionRisk') }}
              </p>
            </template>
            <label v-if="action.endsWith('.move') || action === 'group.create' || (action === 'grant' && scope === 'group')">{{ t('access.target') }}
              <select
                v-model="destination"
                class="app-control"
                :required="action === 'grant'"
              >
                <option
                  v-if="action !== 'grant' && directory.manage"
                  value=""
                >{{ orgName }}</option>
                <option
                  v-for="g in directory.groups.filter(g => g.id !== target && (directory?.manage || g.can_edit))"
                  :key="g.id"
                  :value="g.id"
                >{{ g.name }}</option>
              </select>
            </label>
            <template v-if="action === 'grant'">
              <label v-if="scope === 'project'">{{ t('access.project') }}
                <select
                  v-model="projectID"
                  class="app-control"
                  required
                >
                  <option
                    v-for="p in projects"
                    :key="p.id"
                    :value="p.id"
                  >{{ p.name }}</option>
                </select>
              </label>
              <label>{{ t('access.user') }}
                <select
                  v-model="subject"
                  class="app-control"
                  required
                >
                  <option
                    v-for="m in members"
                    :key="m.user_id"
                    :value="m.user_id"
                  >{{ m.username }} · {{ m.display_name }}</option>
                  <template v-if="scope === 'project'"><option
                    v-for="g in directory.groups"
                    :key="g.id"
                    :value="'group:'+g.id"
                  >{{ t('access.group') }} · {{ g.name }}</option></template>
                </select>
              </label>
              <label>{{ t('access.role') }}
                <select
                  v-model="selectedRole"
                  class="app-control"
                  required
                >
                  <option
                    v-for="r in ['read','write','admin',...(scope === 'group' ? ['manager'] : [])]"
                    :key="r"
                    :value="r"
                  >{{ t('access.'+(r === 'admin' ? 'maintainer' : r)) }}</option>
                  <option
                    v-for="r in available"
                    :key="r.id"
                    :value="r.id"
                  >{{ r.name }}</option>
                </select>
              </label>
            </template>
          </template>
          <AppButton
            type="submit"
            :pending="pending"
          >
            {{ t(preview ? 'access.confirm' : 'access.preview') }}
          </AppButton>
          <AppButton
            variant="secondary"
            :disabled="pending"
            @click="action=''"
          >
            {{ t('access.cancel') }}
          </AppButton>
        </form>
      </AppDrawer>
    </template>
  </section>
</template>
<style scoped>
.toolbar,.entry { display:flex; align-items:center; gap:12px; flex-wrap:wrap }
.toolbar { margin:18px 0 }
.toolbar input { width:min(250px,100%); margin-left:auto }
.entry { padding:12px 0; border-bottom:1px solid var(--af-border); overflow-wrap:anywhere }
.entry > :first-child { margin-right:auto }
.directory .card { padding:20px }
.directory h2 { margin:16px 0 8px }
.directory h2:first-child { margin-top:0 }
.access-form { display:grid; grid-template-columns:minmax(0,1fr); gap:16px; padding:18px; overflow-wrap:anywhere }
.access-form .app-control { display:block; width:100%; margin-top:6px }
</style>
