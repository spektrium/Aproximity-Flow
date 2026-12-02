import { expect, test, type Page } from '@playwright/test'

const source = `version: 1
stages: [build, test, package, deploy]
defaults:
  image: alpine:3.22
jobs:
  build:
    stage: build
    steps: [{run: echo build}]
  unit-tests:
    stage: test
    needs: [build]
    steps: [{run: echo unit}]
  integration-tests:
    stage: test
    needs: [build]
    steps: [{run: echo integration}]
  docker-build:
    stage: package
    needs: [unit-tests, integration-tests]
    steps: [{run: echo package}]
  deploy-staging:
    stage: deploy
    needs: [docker-build]
    when: manual
    steps: [{run: echo staging}]
`

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
    localStorage.setItem('aflow.sidebar', 'open')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('shows the pipeline screen in both themes', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('correct horse battery')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  const token = await csrf(page)
  const projects = await page.request.get('/api/v1/projects')
  const project = (await projects.json()).items.find((item: { name: string }) => item.name === 'flow')
  const saved = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, {
    headers: { 'X-CSRF-Token': token },
    data: { source },
  })
  expect([200, 201]).toContain(saved.status())
  const created = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, {
    headers: { 'X-CSRF-Token': token },
    data: {},
  })
  expect(created.ok()).toBeTruthy()
  const run = await created.json()
  await page.goto(`/pipelines/${run.id}`)
  await expect(page.getByRole('heading', { level: 1 })).toContainText(`Run ${run.number}`)
  await expect(page.getByRole('article').filter({ hasText: 'deploy-staging' })).toBeVisible()
  await page.getByRole('article').filter({ hasText: 'deploy-staging' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/redesign/pipeline-light-1440.png', fullPage: false })
  await page.getByRole('button', { name: 'Dark' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/redesign/pipeline-dark-1440.png', fullPage: false })
  await page.getByRole('group', { name: 'Language' }).getByRole('button', { name: 'RU', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Запуск')
  await page.screenshot({ path: '../artifacts/screenshots/redesign/pipeline-dark-ru-1440.png', fullPage: false })
  await page.getByRole('button', { name: 'EN', exact: true }).click()
  await page.goto('/pipelines')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Pipelines')
  await expect(page.getByRole('table')).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/redesign/pipelines-dark-1440.png' })
  await page.goto('/runners')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Runners')
  await page.screenshot({ path: '../artifacts/screenshots/redesign/runners-dark-1440.png' })
  await page.goto('/projects')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Projects')
  await page.screenshot({ path: '../artifacts/screenshots/redesign/projects-dark-1440.png' })
  await page.getByRole('link', { name: 'flow', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('flow')
  await page.getByRole('tab', { name: 'Secrets' }).click()
  await expect(page.getByText('No protected secrets in this project.')).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/phase-08/secrets-dark-1440.png' })
  await page.getByRole('tab', { name: 'Variables' }).click()
  await expect(page.getByText('No variables in this project.')).toBeVisible()
  await page.getByRole('button', { name: 'Light' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/phase-08/variables-light-1440.png' })
  await page.getByRole('button', { name: 'Dark' }).click()
  await page.goto('/configuration')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Configuration')
  await page.screenshot({ path: '../artifacts/screenshots/redesign/configuration-dark-1440.png' })
  await page.goto('/admin/integrations')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Git integrations')
  await page.screenshot({ path: '../artifacts/screenshots/redesign/integrations-dark-1440.png' })
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status')
  await page.screenshot({ path: '../artifacts/screenshots/redesign/overview-dark-1440.png' })
  await page.getByRole('button', { name: 'Light' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/redesign/overview-light-1440.png' })
  await page.goto('/pipelines')
  await expect(page.getByRole('table')).toBeVisible()
  await page.screenshot({ path: '../artifacts/screenshots/redesign/pipelines-light-1440.png' })
  await page.goto('/runners')
  await page.screenshot({ path: '../artifacts/screenshots/redesign/runners-light-1440.png' })
})

async function csrf(page: Page) {
  const cookies = await page.context().cookies()
  return cookies.find((cookie) => cookie.name === 'aflow_csrf')?.value ?? ''
}
