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

test('filtered matrix play confirms only visible manual jobs', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await signIn(page)
  const { project, headers } = await createProject(page, 'matrix')
  const source = `version: 3
jobs:
  deploy:
    image: alpine:3.22
    group: stands
    manual: {blocking: false}
    matrix: {stand: [test-01, test-02, test-03, lab]}
    steps: [{run: 'echo "$STAND"'}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  const launch = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
  expect(launch.status()).toBe(201)
  const run = await launch.json()
  await page.goto(`/pipelines/${run.id}`)
  const graph = page.locator('.pipeline-graph')
  await graph.getByRole('button', { name: 'Expand stands' }).press('Space')
  await expect(graph.locator('.graph-member')).toHaveCount(4)
  await screenshot(page, 'matrix-light.png')
  await preference(page, 'Dark')
  await preference(page, 'RU')
  for (const [width, height] of [[1920,1080],[1440,900],[1280,720],[1024,768],[768,900],[390,844]]) {
    await page.setViewportSize({ width, height })
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await expect.poll(() => graph.locator('.graph-group-members').evaluate(el => el.scrollHeight <= el.clientHeight)).toBe(true)
  }
  await screenshot(page, 'matrix-dark-mobile.png')
  await page.setViewportSize({ width: 1440, height: 900 })
  await graph.locator('input').fill('test-')
  await expect(graph.locator('.graph-member')).toHaveCount(3)
  await graph.locator('.graph-group-head .graph-play').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('3')
  await expect(dialog.locator('li strong')).toHaveText(['deploy-test-01', 'deploy-test-02', 'deploy-test-03'])
  await screenshot(page, 'matrix-confirm.png')
  await dialog.getByRole('button', { name: 'Запуск ручных задач' }).click()
  await expect(dialog).toBeHidden()
  await graph.locator('input').fill('')
  await expect(graph.locator('.graph-member[data-status="queued"]')).toHaveCount(3)
  await expect(graph.locator('.graph-member[data-status="manual"]')).toContainText('lab')
  await expect(page.locator('.play-report li')).toHaveCount(3)
  await page.locator('.play-report summary').click()
  await screenshot(page, 'matrix-result.png')
})

for (const size of [1, 10, 50, 128, 160]) {
  test(`graph with ${size} jobs can find its last member`, async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
    await signIn(page)
    const { project, headers } = await createProject(page, `size-${size}`)
    const stands = Array.from({ length: size }, (_, i) => `lab-${String(i).padStart(3, '0')}`)
    const job = (name: string, values: string[]) => `
  ${name}:
    image: alpine:3.22
    group: targets
    manual: {blocking: false}
    matrix: {stand: [${values.join(', ')}]}
    steps: [{run: 'echo "$STAND"'}]`
    const source = 'version: 3\njobs:' + job('publish', stands.slice(0, 128))
      + (size > 128 ? job('additional', stands.slice(128)) : '')
    expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
    const launch = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
    expect(launch.status()).toBe(201)
    const run = await launch.json()
    const started = Date.now()
    await page.goto(`/pipelines/${run.id}`)
    const graph = page.locator('.pipeline-graph')
    await expect(graph.locator('.graph-job')).toHaveCount(1)
    const ready = Date.now()
    if (size > 1) {
      await graph.locator('.graph-disclose').click()
      await expect(graph.locator('.graph-member')).toHaveCount(size)
      await graph.locator('.graph-member .graph-select').last().click()
    }
    const expanded = Date.now()
    await graph.locator('input').fill(stands[size - 1])
    await expect(graph.locator('.graph-job')).toContainText(stands[size - 1])
    await expect(graph.locator('.graph-member')).toHaveCount(0)
    const filtered = Date.now()
    const heap = await page.evaluate(() => (performance as Performance & { memory?: { usedJSHeapSize: number } }).memory?.usedJSHeapSize)
    console.log(JSON.stringify({ size, navigationMs: ready - started, expandSelectMs: expanded - ready, searchMs: filtered - expanded, heap }))
  })
}
