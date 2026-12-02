import { expect, test } from '@playwright/test'
import { screenshot, signIn } from './support'

test.use({ viewport: { width: 1440, height: 900 } })

test('registers a runner, verifies the heartbeat and revokes it', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  await page.goto('/runners')
  await page.getByRole('main').getByRole('link', { name: 'New runner' }).click()
  const wizard = page.getByRole('dialog', { name: 'New runner' })
  await expect(wizard).toBeVisible()
  await screenshot(page, 'runner-configuration.png')
  const name = `runner-e2e-${Date.now()}`
  await wizard.getByLabel('Name').fill(name)
  await wizard.getByLabel('Tags').fill('linux')
  await wizard.getByRole('button', { name: 'Generate token' }).click()
  const token = wizard.locator('#enrollment-token')
  await expect(token).toBeVisible()
  const secret = await token.textContent()
  await expect(wizard.locator('pre')).toContainText('aproximity-runner enroll')
  await wizard.getByRole('button', { name: 'Verify', exact: true }).click()
  await expect(wizard.getByText('Waiting for the first runner heartbeat.')).toBeVisible()
  await expect(token).toHaveCount(0)
  const response = await page.request.post('/runner/v1/enroll', { data: { token: secret, version: 'e2e', protocol: 1 } })
  expect(response.status()).toBe(201)
  const credential = await response.json()
  await wizard.getByRole('button', { name: 'Check connection' }).click()
  await expect(wizard.getByText('Waiting for the first runner heartbeat.')).toBeVisible()
  const heartbeat = await page.request.post('/runner/v1/heartbeat', {
    headers: { Authorization: `Bearer ${credential.token}` },
    data: { version: 'e2e', protocol: 1 },
  })
  expect(heartbeat.ok()).toBeTruthy()
  await wizard.getByRole('button', { name: 'Check connection' }).click()
  await expect(wizard.getByText('Runner connected')).toBeVisible()
  await wizard.getByRole('button', { name: 'Close', exact: true }).last().click()
  await expect(wizard).toHaveCount(0)
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row.getByText('Online')).toBeVisible()
  await row.getByRole('button', { name: 'Revoke' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Revoke' }).click()
  await expect(row.getByText('Revoked')).toBeVisible()
})
