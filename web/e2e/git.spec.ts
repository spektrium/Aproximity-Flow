import { expect, test } from '@playwright/test'
import { chooseAppOption, preference, screenshot, signIn } from './support'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('shows an empty git connection list', async ({ page }) => {
  await signIn(page)
  await page.goto('/admin/integrations')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Git integrations')
  const empty = page.getByText('No Git connections in this organization.')
  const picker = page.locator('#git-org')
  await expect(page.locator('.admin-page')).toHaveAttribute('aria-busy', 'false')
  await expect(picker.or(empty)).toBeVisible()
  if (await picker.isVisible()) await chooseAppOption(page, picker, 'label:Platform')
  await expect(empty).toBeVisible()
  await screenshot(page, 'git-light-1440.png')
  await preference(page, 'Dark')
  await screenshot(page, 'git-dark-1440.png')
  await preference(page, 'RU')
  await page.setViewportSize({ width: 1366, height: 768 })
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Git-подключения')
  await screenshot(page, 'git-dark-ru-1366.png')
  await page.getByRole('main').getByRole('link', { name: 'Добавить подключение' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Новое Git-подключение')
  await expect(page.getByRole('textbox', { name: 'Токен', exact: true })).toHaveAttribute('type', 'password')
})

test('separates webhook setup from failed imports and retries only selected failures', async ({ page }) => {
  const connections = ['source-a', 'source-b'].map(id => ({
    id, name: id, provider: 'github', organization_id: 'lab', status: 'active', base_url: 'https://api.github.com',
  }))
  const batches: string[][] = []
  const confirmations: string[] = []
  page.on('dialog', async dialog => {
    confirmations.push(dialog.message())
    await dialog.accept()
  })
  await page.route('**/api/v1/organizations', route => route.fulfill({ json: { items: [{ id: 'lab', role: 'owner', name: 'Lab' }] } }))
  await page.route('**/organizations/lab/integrations', route => route.fulfill({ json: { items: connections } }))
  await page.route('**/integrations/*/repos?*', route => {
    const owner = route.request().url().includes('/source-a/') ? 'alpha' : 'beta'
    const items = ['one', 'two', 'three'].map((name, index) => ({
      owner, name, full_name: owner + '/' + name, external_id: String(index + 1), imported: owner === 'alpha' && batches.length > index,
    }))
    return route.fulfill({ json: { items, total: items.length, page: 1, per_page: 50 } })
  })
  await page.route('**/integrations/source-a/import', route => {
    const ids = route.request().postDataJSON().items.map((item: { external_id: string }) => item.external_id)
    batches.push(ids)
    const items = ids.map((external_id: string) => external_id === '1' || batches.length > 1
      ? { external_id, status: 'imported', hook_status: 'setup_required' }
      : { external_id, status: 'error', code: 'conflict' })
    return route.fulfill({ json: { items } })
  })
  await page.goto('/projects/import?organization=lab&integration=source-a')
  for (const name of ['one', 'two', 'three']) await page.getByRole('checkbox', { name: 'alpha/' + name, exact: true }).check()
  const submit = page.getByRole('button', { name: 'Import', exact: true })
  await submit.click()
  const result = page.locator('section.card[aria-live="polite"]')
  await expect(result.getByText(/Set up the webhook/)).toBeVisible()
  await expect(result.getByText(/Name or binding in use/)).toHaveCount(2)
  expect(confirmations[0]).toContain('source-a')
  await result.getByRole('checkbox', { name: /alpha\/two/ }).check()
  await result.getByRole('button', { name: 'Retry selected' }).click()
  await expect(result.getByText(/Name or binding in use/)).toHaveCount(1)
  expect(batches).toEqual([['1', '2', '3'], ['2']])
  await result.getByRole('checkbox', { name: /alpha\/three/ }).check()
  await chooseAppOption(page, page.locator('#import-integration'), 'label:source-b · github')
  await expect(page.getByRole('checkbox', { name: 'beta/three' })).not.toBeChecked()
  await expect(result).toHaveCount(0)
  await expect(submit).toBeDisabled()
})
