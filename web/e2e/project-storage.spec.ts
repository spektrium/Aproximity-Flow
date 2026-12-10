import { expect, test } from '@playwright/test'
import { createProject, preference, screenshot, signIn } from './support'

test('uploads project versions and restores an immutable file', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await signIn(page)
  const { project } = await createProject(page, 'storage-browser')
  await page.getByRole('link', { name: 'Project storage', exact: true }).click()
  await page.getByRole('combobox', { name: 'Project', exact: true }).selectOption(project.id)
  await page.getByLabel('Object name').fill('infra/inventory')
  await page.getByRole('button', { name: 'Create object' }).click()
  await expect(page.getByText('No versions have been uploaded.')).toBeVisible()
  for (const body of ['first', 'second']) {
    await page.getByLabel('File', { exact: true }).setInputFiles({
      name: 'inventory.ini', mimeType: 'application/octet-stream', buffer: Buffer.from(body),
    })
    await page.getByRole('button', { name: 'Upload version' }).click()
    await expect(page.getByRole('status')).toContainText('Changes saved')
    await expect(page.getByRole('link', { name: 'Download' })).toHaveCount(body === 'first' ? 1 : 2)
  }
  await page.getByRole('button', { name: 'Restore', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Restore', exact: true }).click()
  await expect(page.getByRole('status')).toContainText('Changes saved')
  const listed = await page.request.get(`/api/v1/projects/${project.id}/storage`)
  expect(listed.ok()).toBeTruthy()
  const { items } = await listed.json()
  const current = await page.request.get(`/api/v1/projects/${project.id}/storage/${items[0].id}/data`)
  expect(await current.text()).toBe('first')
  await page.getByRole('button', { name: 'Delete object', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete object', exact: true }).click()
  await expect(page.getByRole('cell', { name: 'Deleted', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Download' })).toHaveCount(2)
  await page.getByRole('button', { name: 'Restore', exact: true }).last().click()
  await page.getByRole('dialog').getByRole('button', { name: 'Restore', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Upload version' })).toBeVisible()
  await screenshot(page, 'project-storage-light.png')
  await preference(page, 'Dark')
  await preference(page, 'RU')
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Хранилище проекта')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  await screenshot(page, 'project-storage-dark-ru-390.png')
})
