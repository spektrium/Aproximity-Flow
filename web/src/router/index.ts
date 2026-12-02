import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import SystemStatus from '../pages/SystemStatus.vue'
import UnavailableView from '../pages/UnavailableView.vue'

export const routes: RouteRecordRaw[] = [
  { path: '/', name: 'status', component: SystemStatus },
  { path: '/:pathMatch(.*)*', name: 'unavailable', component: UnavailableView },
]

export function createAppRouter(history = createWebHistory()) {
  return createRouter({ history, routes })
}
