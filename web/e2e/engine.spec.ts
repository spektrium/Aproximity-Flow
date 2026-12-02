import { expect, test } from '@playwright/test'
import { createProject, preference, signIn } from './support'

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
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Run #1')
  await expect(page.locator('.run-meta').getByText('Queued')).toBeVisible()
  await preference(page, 'Dark')
  await preference(page, 'RU')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Запуск')
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.getByRole('button', { name: 'Отменить' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Отменить' }).click()
  await expect(page.locator('.run-meta').getByText('Отменён')).toBeVisible()
})
