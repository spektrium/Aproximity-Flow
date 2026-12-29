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

test('reviews a source switch and requires fresh trust approval before returning', async ({ page }) => {
  const integrations = ['forgejo', 'github'].map(provider => ({
    id: provider, provider, name: provider === 'forgejo' ? 'Local' : 'Cloud',
    organization_id: 'lab', status: 'active', base_url: 'https://git.example.org', capabilities: [],
  }))
  const changes: string[] = []
  await page.route('**/api/v1/organizations', route => route.fulfill({ json: { items: [{ id: 'lab', role: 'owner', name: 'Lab' }] } }))
  await page.route('**/organizations/lab/integrations', route => route.fulfill({ json: { items: integrations } }))
  for (const integration of integrations) {
    await page.route('**/api/v1/integrations/' + integration.id, route => route.fulfill({ json: integration }))
    await page.route('**/api/v1/integrations/' + integration.id + '/bindings', route => {
      const active = (integration.provider === 'github') === (changes.length === 1)
      return route.fulfill({ json: { items: [{
        id: integration.id + '-repo', name: 'flow', full_name: 'lab/flow', binding: 'integration',
        project_id: active ? 'project' : undefined, reserved: !active, hook_status: 'active',
        return_integration_id: changes.length ? (integration.provider === 'github' ? 'forgejo' : 'github') : undefined,
        return_external_id: changes.length ? '1' : undefined,
      }] } })
    })
  }
  await page.route('**/integrations/github/repos?*', route => route.fulfill({ json: { items: [{ external_id: '1', full_name: 'lab/flow' }] } }))
  const sha = '1'.repeat(40)
  await page.route('**/projects/project/source-switch/preview', route => {
    const urls = ['https://git.example.org/lab/flow.git', 'https://github.com/lab/flow.git']
    return route.fulfill({ json: {
      from: urls[changes.length], to: urls[1 - changes.length], protected_refs: ['refs/heads/main'],
      tips: { 'refs/heads/main': sha }, confirmation: 'preview-' + changes.length,
    } })
  })
  await page.route('**/projects/project/source-switch', route => {
    const body = route.request().postDataJSON()
    expect(body.approve_trust).toBe(true)
    expect(body.confirmation).toBe('preview-' + changes.length)
    changes.push(body.integration_id)
    return route.fulfill({ json: { switched: true, cleanup_required: changes.length === 2 } })
  })
  await page.goto('/integrations/forgejo')
  const modal = page.getByRole('dialog')
  for (const name of ['Switch to GitHub', 'Return to mirror']) {
    await page.getByRole('button', { name }).click()
    if (!changes.length) {
      await modal.getByPlaceholder('owner/repo').fill('lab/flow')
      await modal.getByRole('button', { name: 'Find repository' }).click()
      await chooseAppOption(page, modal.locator('#switch-repo'), 'label:lab/flow · 1')
    }
    await modal.getByRole('button', { name: 'Compare refs' }).click()
    await expect(modal.getByText(sha)).toBeVisible()
    const submit = modal.getByRole('button', { name })
    await expect(submit).toBeDisabled()
    await modal.getByRole('checkbox').check()
    await screenshot(page, changes.length ? 'return-to-mirror.png' : 'switch-to-github.png')
    await submit.click()
    await expect(modal).toHaveCount(0)
    if (changes.length === 1) await page.getByRole('link', { name: 'Open active connection' }).click()
  }
  await expect(page.getByText(/previous Flow webhook/)).toBeVisible()
  expect(changes).toEqual(['github', 'forgejo'])
})
