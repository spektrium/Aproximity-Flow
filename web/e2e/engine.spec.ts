import { expect, test } from '@playwright/test'
import { createProject, csrfHeader, preference, screenshot, signIn } from './support'

test.use({ viewport: { width: 1440, height: 900 } })

test('run a saved snapshot and cancel it', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { project, headers } = await createProject(page, 'engine')
  const saved = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, {
    headers,
    data: { source: 'version: 1\nstages: [test]\njobs:\n  test:\n    stage: test\n    image: alpine:3.22\n    steps: [{run: echo test}]\n' },
  })
  expect(saved.status()).toBe(201)
  await page.goto(`/pipelines?project=${project.id}`)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Resolve' }).click()
  await dialog.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Run #1')
  await expect(page.locator('.run-meta').getByText('Queued')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Re-run pipeline' })).toHaveCount(0)
  const original = new URL(page.url()).pathname
  expect((await page.request.post(`/api/v1${original}/rerun`, { data: {} })).status()).toBe(403)
  expect((await page.request.post(`/api/v1${original}/rerun`, { headers: await csrfHeader(page), data: {} })).status()).toBe(409)
  await preference(page, 'Dark')
  await preference(page, 'RU')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Запуск')
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.getByRole('button', { name: 'Отменить' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Отменить' }).click()
  await expect(page.locator('.run-meta').getByText('Отменён')).toBeVisible()
  const updated = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, {
    headers: await csrfHeader(page),
    data: { source: 'version: 1\nname: Changed configuration\nstages: [test]\njobs:\n  fresh:\n    stage: test\n    image: alpine:3.22\n    steps: [{run: echo fresh}]\n' },
  })
  expect(updated.status()).toBe(201)
  await expect(page.locator('.run-actions').getByRole('button', { name: 'Отменить' })).toBeDisabled()
  await page.getByRole('button', { name: 'Перезапустить пайплайн' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Перезапустить пайплайн' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('#2')
  await expect(page.locator('.run-meta')).toContainText('Повторный запуск')
  await expect(page.locator('.graph-select')).toHaveText(/test/)
  expect(new URL(page.url()).pathname).not.toBe(original)
})

test('shows resolved values from the execution snapshot', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { project, headers } = await createProject(page, 'run-inputs')
  const source = `version: 3
inputs:
  build:
    type: string
    default: preview
  publish:
    type: boolean
    default: false
jobs:
  verify:
    image: alpine:3.22
    steps: [{run: echo verified}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  const launch = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, {
    headers,
    data: { inputs: { build: 'candidate', publish: true } },
  })
  expect(launch.status()).toBe(201)
  const run = await launch.json()
  await page.goto(`/pipelines/${run.id}`)
  await page.getByText('Run inputs', { exact: true }).click()
  const inputs = page.locator('.run-inputs')
  await expect(inputs.getByText('"candidate"', { exact: true })).toBeVisible()
  await expect(inputs.getByText('true', { exact: true })).toBeVisible()
  await expect(inputs.getByText('"preview"', { exact: true })).toHaveCount(0)
  await screenshot(page, 'run-inputs-light.png')
  await preference(page, 'Dark')
  await page.setViewportSize({ width: 390, height: 844 })
  await screenshot(page, 'run-inputs-dark-mobile.png')
})

test('searches and changes multi-choice inputs by keyboard in the launch dialog', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { project, headers } = await createProject(page, 'release-options')
  const source = `version: 3
inputs:
  checks:
    type: multi_choice
    options: [unit, integration, accessibility]
    default: [unit]
jobs:
  verify:
    image: alpine:3.22
    steps: [{run: echo verified}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  await page.goto(`/pipelines?project=${project.id}`)
  const open = page.getByRole('button', { name: 'Run', exact: true })
  await open.click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Resolve' }).click()
  const field = dialog.getByRole('combobox', { name: 'checks' })
  await field.fill('integ')
  const option = page.getByRole('option', { name: 'integration' })
  await expect(option).toBeVisible()
  await expect(page.getByRole('option', { name: 'accessibility' })).toHaveCount(0)
  await screenshot(page, 'multiselect.png')
  await field.press('ArrowDown')
  await field.press('Enter')
  await expect(dialog.locator('.multi-select-values')).toContainText('integration')
  await field.press('Escape')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Run #1')
  await expect(page.locator('.toast')).toContainText('Pipeline was created')
  await screenshot(page, 'toast.png')
  await page.getByText('Run inputs', { exact: true }).click()
  await expect(page.locator('.run-inputs')).toContainText('integration')
  await expect(page.locator('.run-inputs')).toContainText('unit')
})
