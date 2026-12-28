import { expect, test } from '@playwright/test'
import { createProject, preference, screenshot, signIn } from './support'

test('manages state credentials and displays real state history', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await signIn(page)
  const { project } = await createProject(page, 'state-browser')
  await page.goto(`/projects/${project.id}`)
  await page.getByRole('navigation', { name: 'Workspace' }).getByRole('link', { name: 'Infrastructure states' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Infrastructure states')
  await page.getByLabel('State name').fill('browser-lab')
  await page.getByRole('button', { name: 'Create state' }).click()
  await expect(page.getByText('No state has been published.')).toBeVisible()
  await page.getByRole('combobox', { name: 'CLI access', exact: true }).click()
  await page.getByRole('option', { name: 'Read and write' }).click()
  await page.getByRole('button', { name: 'Issue CLI credential' }).click()
  const password = page.getByLabel('Password', { exact: true })
  await expect(password).toHaveValue(/^.{43}$/)
  const auth = { Authorization: 'Basic ' + Buffer.from('flow-state:' + await password.inputValue()).toString('base64') }
  const url = await page.getByLabel('Backend address').inputValue()
  const lock = crypto.randomUUID()
  const lockURL = url + '/lock'
  expect((await page.request.post(lockURL, { headers: auth, data: { ID: lock } })).status()).toBe(200)
  for (const serial of [1, 2]) {
    expect((await page.request.post(url + '?ID=' + lock, {
      headers: auth,
      data: { version: 4, lineage: 'browser', serial },
    })).status()).toBe(200)
  }
  expect((await page.request.delete(lockURL, { headers: auth, data: { ID: lock } })).status()).toBe(200)
  await page.getByRole('button', { name: 'Revoke credential' }).click()
  await expect(password).toHaveCount(0)
  expect((await page.request.get(url, { headers: auth })).status()).toBe(401)
  await page.getByRole('button', { name: 'Refresh' }).click()
  await page.getByRole('button', { name: 'Restore', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Restore' }).click()
  await expect(page.getByRole('row').filter({ has: page.getByRole('cell', { name: '3', exact: true }) })).toHaveCount(2)
  await page.getByRole('button', { name: 'Archive', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Archive', exact: true }).click()
  await expect(page.getByRole('cell', { name: 'Archived', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Issue CLI credential' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Unarchive', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Unarchive', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Issue CLI credential' })).toBeVisible()
  await screenshot(page, 'infrastructure-states-light.png')
  await preference(page, 'Dark')
  await preference(page, 'RU')
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Состояния инфраструктуры')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  await screenshot(page, 'infrastructure-states-dark-ru-390.png')
})
