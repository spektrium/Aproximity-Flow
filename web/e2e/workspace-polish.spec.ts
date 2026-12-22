import { mkdir } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import { csrfHeader } from './support'

const password = 'correct horse battery'
const shotRoot = new URL('../../artifacts/screenshots/workspace-product-polish/', import.meta.url)
const widths = [
  { width: 2560, height: 1440, name: '2560' },
  { width: 1920, height: 1080, name: '1920' },
  { width: 1440, height: 900, name: '1440' },
  { width: 1366, height: 768, name: '1366' },
  { width: 1024, height: 768, name: '1024' },
  { width: 768, height: 1024, name: '768' },
  { width: 390, height: 844, name: '390' },
]

test('workspace contexts, all pipelines, and denied administration', async ({ page }) => {
  test.setTimeout(240_000)
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error' && !message.location().url.endsWith('/api/v1/auth/me')) errors.push(message.text())
  })
  await mkdir(shotRoot, { recursive: true })
  await page.addInitScript(() => {
    if (!localStorage.getItem('aflow.locale')) localStorage.setItem('aflow.locale', 'en')
    if (!localStorage.getItem('aflow.theme')) localStorage.setItem('aflow.theme', 'dark')
    if (!localStorage.getItem('aflow.sidebar')) localStorage.setItem('aflow.sidebar', 'open')
  })

  await page.goto('/setup')
  const createAdmin = page.getByRole('button', { name: 'Create administrator' })
  const finished = page.getByText('Setup is already complete')
  await expect(createAdmin.or(finished)).toBeVisible()
  if (await createAdmin.isVisible()) {
    await page.getByLabel('Bootstrap token').fill('local-bootstrap-token')
    await page.getByLabel('Username').fill('ada')
    await page.getByLabel('Email').fill('ada@example.com')
    await page.getByLabel('Display name').fill('Ada Lovelace')
    await page.getByLabel('Password', { exact: true }).fill(password)
    await page.getByLabel('Confirm password').fill(password)
    await createAdmin.click()
    await expect(page).toHaveURL(/\/login$/)
  }
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Dashboard')

  const stamp = Date.now().toString(36)
  const headers = await csrfHeader(page)
  const north = await page.request.post('/api/v1/organizations', { headers, data: { name: `North ${stamp}` } })
  const south = await page.request.post('/api/v1/organizations', { headers, data: { name: `South ${stamp}` } })
  expect(north.status()).toBe(201)
  expect(south.status()).toBe(201)
  const northOrg = await north.json()
  const southOrg = await south.json()
  const names = ['alpha', 'beta', 'gamma', 'delta', 'epsilon']
  const projects = []
  for (const [index, name] of names.entries()) {
    const org = index < 3 ? northOrg.id : southOrg.id
    const created = await page.request.post(`/api/v1/organizations/${org}/projects`, { headers, data: { name: `${name}-${stamp}` } })
    expect(created.status()).toBe(201)
    projects.push(await created.json())
  }
  const source = 'version: 1\nstages: [build]\njobs:\n  alpha:\n    stage: build\n    image: alpine:3.22\n    steps: [{run: echo build}]\n'
  const saved = await page.request.post(`/api/v1/projects/${projects[0].id}/pipeline`, { headers, data: { source } })
  expect(saved.status()).toBe(201)
  const run = await page.request.post(`/api/v1/projects/${projects[0].id}/pipelines`, { headers, data: {} })
  expect(run.status()).toBe(201)
  const guest = await page.request.post('/api/v1/users', {
    headers,
    data: { username: `guest${stamp}`, email: `guest${stamp}@example.test`, display_name: 'Guest', platform_role: 'member' },
  })
  expect(guest.status()).toBe(201)
  const guestBody = await guest.json()
  const joined = await page.request.post(`/api/v1/organizations/${northOrg.id}/members`, {
    headers,
    data: { username: guestBody.user.username, role: 'member' },
  })
  expect(joined.status()).toBe(204)

  await page.reload()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Dashboard')
  await page.locator('.workspace-picker select').selectOption(northOrg.id)
  await page.goto('/pipelines')
  await expect(page).toHaveURL(/\/pipelines$/)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Pipelines')
  await expect(page.getByText('Run history across accessible projects.')).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: projects[0].name })).toBeVisible()
  await expect(page.getByLabel('Switch project')).toHaveCount(0)
  await page.getByRole('navigation', { name: 'Workspace' }).getByRole('link', { name: 'Running' }).click()
  await expect(page).toHaveURL(/\/pipelines\?status=running$/)
  await expect(page.getByLabel('Switch project')).toHaveCount(0)

  await page.goto(`/projects/${projects[0].id}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(projects[0].name)
  await expect(page.getByText('Recent runs and the resources you can open in this project.')).toBeVisible()
  await expect(page.getByLabel('Switch project')).toBeVisible()
  await expect(page.getByRole('link', { name: northOrg.name })).toBeVisible()
  await expect(page.getByRole('link', { name: southOrg.name })).toHaveCount(0)

  const pages = [
    ['dashboard', '/'],
    ['pipelines', '/pipelines'],
    ['overview', `/projects/${projects[0].id}`],
    ['organization', `/organizations/${northOrg.id}`],
    ['admin', '/admin'],
    ['users', '/admin/users'],
    ['audit', '/admin/audit'],
    ['integrations', '/integrations'],
  ] as const
  for (const size of widths) {
    await page.setViewportSize({ width: size.width, height: size.height })
    for (const [name, path] of pages) {
      if (size.name !== '1440' && !['overview', 'pipelines', 'admin', 'dashboard'].includes(name)) continue
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await expect(page.locator('.skeleton')).toHaveCount(0)
      if (name === 'organization') await expect(page.getByRole('heading', { level: 1 })).toHaveText(northOrg.name)
      if (name === 'pipelines') await expect(page.getByRole('row').filter({ hasText: projects[0].name })).toBeVisible()
      if (name === 'dashboard') await expect(page.getByRole('heading', { name: 'Recent pipelines' })).toBeVisible()
      await page.screenshot({ path: decodeURIComponent(new URL(`en-dark-${name}-${size.name}.png`, shotRoot).pathname), fullPage: true })
    }
  }

  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/admin')
  await page.getByRole('navigation', { name: 'Workspace' }).getByRole('link', { name: 'Return to workspace' }).click()
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Dashboard')

  await page.goto(`/projects/${projects[0].id}`)
  await page.getByRole('button', { name: 'Account' }).click()
  await page.getByRole('group', { name: 'Language' }).getByRole('button', { name: 'RU', exact: true }).click()
  await page.keyboard.press('Escape')
  await expect(page.locator('.account-panel')).toBeHidden()
  await expect(page.getByText('Последние запуски и ресурсы, которые можно открыть в этом проекте.')).toBeVisible()
  await page.screenshot({ path: decodeURIComponent(new URL('ru-dark-overview-1440.png', shotRoot).pathname), fullPage: true })
  await page.goto('/pipelines')
  await expect(page.getByText('История запусков доступных проектов.')).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: projects[0].name })).toBeVisible()
  await expect(page.getByLabel('Сменить проект')).toHaveCount(0)
  await page.screenshot({ path: decodeURIComponent(new URL('ru-dark-pipelines-1440.png', shotRoot).pathname), fullPage: true })
  await page.getByRole('button', { name: 'Учётная запись' }).click()
  await page.getByRole('group', { name: 'Язык' }).getByRole('button', { name: 'EN', exact: true }).click()
  await page.keyboard.press('Escape')
  await expect(page.locator('.account-panel')).toBeHidden()

  const origin = new URL(page.url()).origin
  const guestContext = await page.context().browser()!.newContext({ baseURL: origin })
  await guestContext.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'dark')
  })
  const guestPage = await guestContext.newPage()
  const guestErrors: string[] = []
  guestPage.on('pageerror', error => guestErrors.push(error.message))
  await guestPage.goto('/login')
  await guestPage.getByLabel('Username').fill(guestBody.user.username)
  await guestPage.getByLabel('Password', { exact: true }).fill(guestBody.temporary_password)
  await guestPage.getByRole('button', { name: 'Sign in' }).click()
  await expect(guestPage.getByRole('heading', { level: 1 })).toHaveText('Dashboard')
  await guestPage.goto('/pipelines')
  await expect(guestPage.getByText(projects[0].name)).toHaveCount(0)
  await expect(guestPage.getByText(projects[4].name)).toHaveCount(0)
  await guestPage.goto('/admin')
  await expect(guestPage.getByRole('heading', { level: 1 })).toHaveText('Access denied')
  await guestPage.screenshot({ path: decodeURIComponent(new URL('en-dark-denied-1440.png', shotRoot).pathname), fullPage: true })
  await guestContext.close()

  expect(errors, errors.join('\n')).toEqual([])
  expect(guestErrors, guestErrors.join('\n')).toEqual([])
})
