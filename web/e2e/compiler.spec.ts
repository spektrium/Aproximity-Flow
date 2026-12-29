import { expect, test } from '@playwright/test'
import { preference, screenshot, signIn } from './support'

const source = `version: 1
stages: [build, test]
defaults:
  image: alpine:3.22
jobs:
  build:
    stage: build
    steps: [{run: echo build}]
  test:
    stage: test
    needs: []
    steps: [{run: echo test}]
`

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('validate and store a pipeline snapshot', async ({ page }) => {
  await signIn(page)

  await page.goto('/configuration')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Configuration')
  // The heading appears before the selected project's editor has loaded.
  const editor = page.locator('#pipeline-source')
  const project = page.getByRole('link', { name: /flow$/ }).first()
  await expect(editor.or(project).first()).toBeVisible()
  if (!await editor.isVisible()) await project.click()
  await editor.fill(source)
  await page.getByRole('button', { name: 'Validate' }).click()
  await expect(page.getByRole('article').filter({ hasText: 'build' })).toBeVisible()
  await expect(page.getByRole('article').filter({ hasText: 'test' })).toBeVisible()
  await screenshot(page, 'configuration-light-1440.png')

  await page.getByRole('button', { name: 'Save' }).click()
  await page.getByRole('button', { name: 'Save' }).last().click()
  await expect(page.getByText('Snapshot stored.')).toBeVisible()

  await preference(page, 'Dark')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await screenshot(page, 'configuration-dark-1440.png')
  await preference(page, 'RU')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Конфигурация')
  await page.setViewportSize({ width: 1366, height: 768 })
  await screenshot(page, 'configuration-dark-ru-1366.png')

  await page.goto('/pipelines')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Runs')
})
