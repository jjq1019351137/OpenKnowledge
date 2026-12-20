import { createRouter, createWebHistory } from 'vue-router'
import { isConfigured } from '@/stores/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/setup', name: 'setup', component: () => import('@/views/SetupView.vue') },
    {
      path: '/',
      component: () => import('@/layouts/MainLayout.vue'),
      children: [
        { path: '', name: 'home', component: () => import('@/views/DocumentListView.vue') },
        { path: 'documents/new', name: 'doc-new', component: () => import('@/views/DocumentEditView.vue') },
        { path: 'documents/:id', name: 'doc-view', component: () => import('@/views/DocumentDetailView.vue') },
        { path: 'documents/:id/edit', name: 'doc-edit', component: () => import('@/views/DocumentEditView.vue') },
        { path: 'tags', name: 'tags', component: () => import('@/views/TagsView.vue') },
        { path: 'search', name: 'search', component: () => import('@/views/SearchView.vue') },
        { path: 'export', name: 'export', component: () => import('@/views/ExportView.vue') },
        { path: 'calendar', name: 'calendar', component: () => import('@/views/CalendarView.vue') },
        { path: 'admin/marks', name: 'admin-marks', component: () => import('@/views/AdminMarksView.vue') },
        { path: 'admin/keys', name: 'admin-keys', component: () => import('@/views/AdminKeysView.vue') },
      ],
    },
  ],
})

router.beforeEach((to) => {
  if (to.name !== 'setup' && !isConfigured()) {
    return { name: 'setup' }
  }
  if (to.name === 'setup' && isConfigured()) {
    return { name: 'home' }
  }
})

export default router
