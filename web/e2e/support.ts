import { expect, test, type Page } from '@playwright/test'

export async function preference(page: Page, name: string) {
  const settings = page.locator('.account-toggle')
  const panel = page.locator('.account-panel')
  if (await settings.isVisible()) {
    await settings.click()
    await panel.getByRole('button', { name, exact: true }).click()
    await page.keyboard.press('Escape')
    await expect(panel).toBeHidden()
    return
  }
  await page.getByRole('button', { name, exact: true }).click()
}

export async function screenshot(page: Page, name: string) {
  await page.screenshot({ path: test.info().outputPath(name) })
}

export async function signIn(page: Page) {
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Overview')
}

export async function chooseAppOption(page: Page, control: ReturnType<Page['locator']>, option: string) {
  const tag = await control.evaluate(element => element.tagName)
  if (tag === 'SELECT') {
    await control.selectOption(option.startsWith('label:') ? { label: option.slice(6) } : option)
    return
  }
  await control.click()
  const label = option.startsWith('label:') ? option.slice(6) : option
  await page.getByRole('option', { name: label, exact: true }).click()
}

export async function chooseScopedOrganization(page: Page, picker: string, ready: ReturnType<Page['locator']>, organization = 'Platform') {
  const select = page.getByLabel(picker, { exact: true })
  await expect(select.or(ready)).toBeVisible()
  if (await select.isVisible()) await chooseAppOption(page, select, `label:${organization}`)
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
