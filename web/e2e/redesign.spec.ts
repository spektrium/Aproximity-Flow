import { expect, test } from '@playwright/test'
import { createProject, preference, signIn } from './support'

const source = `version: 1
name: Release to production
stages: [build, test, package, deploy]
defaults:
  image: alpine:3.22
jobs:
  build:
    stage: build
    steps: [{run: echo build}]
  integration-tests:
    stage: test
    needs: [build]
    steps: [{run: echo integration}]
  docker-build:
    stage: package
    needs: [integration-tests]
    steps: [{run: echo package}]
  deploy-staging:
    stage: deploy
    needs: [docker-build]
    when: manual
    steps: [{run: echo staging}]
`

test('matches the production layout across themes, locales and widths', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
    localStorage.setItem('aflow.sidebar', 'open')
  })
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error' && !message.location().url.endsWith('/api/v1/auth/me')) errors.push(message.text())
  })
  await signIn(page)
  const { organization, project, headers } = await createProject(page, 'release')
  const saved = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })
  expect(saved.status()).toBe(201)
  const created = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
  expect(created.status()).toBe(201)
  const run = await created.json()

  await page.reload()
  await page.locator('.workspace-picker select').selectOption(organization.id)
  await expect(page.getByRole('heading', { name: 'Recent pipelines' })).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: project.name })).toContainText('Queued')
  await page.getByRole('link', { name: 'New project' }).click()
  await expect(page.locator('#project-name')).toBeFocused()
  await page.keyboard.press('Control+k')
  const search = page.getByRole('searchbox', { name: 'Search pages and projects' })
  await expect(search).toBeFocused()
  await search.fill(project.name)
  await expect(page.getByRole('dialog').getByRole('link', { name: project.name })).toBeVisible()
  await search.press('Enter')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(project.name)

  await page.goto(`/pipelines/${run.id}`)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Release to production')
  await expect(page.locator('.graph-edges > path')).toHaveCount(3)
  await page.getByRole('button', { name: 'Stages', exact: true }).click()
  await expect(page.locator('.graph-edges')).toHaveCount(0)
  await page.getByRole('button', { name: 'DAG', exact: true }).click()
  await expect(page.locator('.graph-edges > path')).toHaveCount(3)
  await page.getByRole('searchbox', { name: 'Search jobs' }).fill('integration')
  await expect(page.locator('.pipeline-job-row')).toHaveCount(1)
  await page.getByRole('searchbox', { name: 'Search jobs' }).clear()
  const splitter = page.getByRole('separator', { name: 'Resize job panels' })
  const width = (await page.locator('#pipeline-jobs').boundingBox())!.width
  await splitter.focus()
  await page.keyboard.press('ArrowRight')
  await expect.poll(async () => (await page.locator('#pipeline-jobs').boundingBox())!.width).toBeGreaterThan(width)
  await page.getByRole('button', { name: 'Collapse sidebar' }).click()
  await expect(page.locator('.product-shell')).toHaveAttribute('data-sidebar', 'collapsed')
  await page.getByRole('button', { name: 'Expand sidebar' }).click()
  const job = page.locator('.graph-select').filter({ hasText: 'deploy-staging' })
  await job.focus()
  await page.keyboard.press('Enter')
  await expect(job).toHaveAttribute('aria-pressed', 'true')
  await expect(page).toHaveURL(/[?&]job=/)
  await expect(page.locator('.graph-edges > path[data-selected="true"]')).toHaveCount(1)
  await page.reload()
  await expect(job).toHaveAttribute('aria-pressed', 'true')
  const overview = page.getByRole('tab', { name: 'Overview' })
  await overview.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('tab', { name: 'Jobs' })).toHaveAttribute('data-state', 'active')
  await expect(page.getByRole('tabpanel')).toContainText('deploy-staging')
  await overview.click()
  for (const [theme, language] of [['Light', 'EN'], ['Dark', 'RU']]) {
    await preference(page, theme!)
    await preference(page, language!)
    for (const width of [1920, 1440, 1366, 390]) {
      await page.setViewportSize({ width, height: 900 })
      const overflow = await page.locator('#content').evaluate(element => element.scrollWidth - element.clientWidth)
      expect(overflow).toBeLessThanOrEqual(1)
      await expect(page.locator('.pipeline-inspect')).toBeVisible()
    }
  }
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.getByRole('button', { name: 'Пространство' }).click()
  await expect(page.getByRole('navigation', { name: 'Пространство' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('navigation', { name: 'Пространство' })).not.toBeVisible()
  expect(errors).toEqual([])
})
