import { expect, test, type Page } from '@playwright/test'

export async function preference(page: Page, name: string) {
  const button = page.getByRole('button', { name, exact: true })
  if (!await button.isVisible()) {
    await page.locator('.account-toggle').click()
    await button.click()
    await page.keyboard.press('Escape')
    return
  }
  await button.click()
}

export async function screenshot(page: Page, name: string) {
  await page.screenshot({ path: test.info().outputPath(name) })
}

export async function signIn(page: Page) {
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Dashboard')
}

export async function csrfHeader(page: Page) {
  const cookie = (await page.context().cookies()).find(item => item.name === 'aflow_csrf')
  expect(cookie?.value).toBeTruthy()
  return { 'X-CSRF-Token': cookie!.value }
}

export async function createProject(page: Page, name: string) {
  const headers = await csrfHeader(page)
  const response = await page.request.post('/api/v1/organizations', { headers, data: { name: `Z ${name} ${Date.now()}` } })
  expect(response.status()).toBe(201)
  const organization = await response.json()
  const created = await page.request.post(`/api/v1/organizations/${organization.id}/projects`, { headers, data: { name: `${name}-${Date.now()}` } })
  expect(created.status()).toBe(201)
  return { organization, project: await created.json(), headers }
}
