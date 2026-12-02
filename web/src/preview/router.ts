import { createRouter, createWebHashHistory, type RouteRecordRaw } from 'vue-router'
import { catalog } from './catalog'
import CatalogScreen from './pages/CatalogScreen.vue'
import JobDetail from './pages/JobDetail.vue'
import PipelineDetail from './pages/PipelineDetail.vue'
import PreviewMissing from './pages/PreviewMissing.vue'
import RunnerDetail from './pages/RunnerDetail.vue'

declare module 'vue-router' {
  interface RouteMeta {
    screen?: string
    bare?: boolean
  }
}

const routes: RouteRecordRaw[] = [
  ...catalog.map((screen) => ({
    path: screen.path,
    name: screen.id,
    component: CatalogScreen,
    meta: { screen: screen.id, bare: screen.bare ?? false },
  })),
  { path: '/pipelines/:id', name: 'pipeline', component: PipelineDetail },
  { path: '/jobs/:id', name: 'job', component: JobDetail },
  { path: '/runners/:id', name: 'runner', component: RunnerDetail },
  { path: '/:pathMatch(.*)*', name: 'missing', component: PreviewMissing },
]

export function createPreviewRouter() {
  return createRouter({ history: createWebHashHistory(), routes })
}
