import { writeFile } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import { authState } from './auth-state'
import { preference, screenshot } from './support'

const password = 'correct horse battery'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('first run, access screens, and both themes', async ({ page }) => {
  await page.goto('/setup')
  await expect(page.getByRole('heading', { name: 'Create the first administrator' })).toBeVisible()
  const createAdmin = page.getByRole('button', { name: 'Create administrator' })
  const finished = page.getByText('Setup is already complete')
  await expect(createAdmin.or(finished)).toBeVisible()
  if (await createAdmin.isVisible()) {
    await expect(page.getByLabel('Confirm password')).toBeVisible()
    await screenshot(page, 'setup-light-1440.png')
    await page.getByLabel('Bootstrap token').fill('local-bootstrap-token')
    await page.getByLabel('Username').fill('ada')
    await page.getByLabel('Email').fill('ada@example.com')
    await page.getByLabel('Display name').fill('Ada Lovelace')
    await page.getByLabel('Password', { exact: true }).fill(password)
    await page.getByLabel('Confirm password').fill('mismatch')
    await createAdmin.click()
    await expect(page.getByRole('alert')).toContainText('do not match')
    await page.getByLabel('Confirm password').fill(password)
    await createAdmin.click()
    await expect(page).toHaveURL(/\/login$/)
    await page.goto('/setup')
    await expect(finished).toBeVisible()
    await expect(createAdmin).toHaveCount(0)
  }
  await page.goto('/login?next=https://example.org')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Overview', { timeout: 20_000 })
  await expect(page.getByText('Ada Lovelace')).toBeVisible()

  await page.getByRole('link', { name: 'Admin Area' }).click()
  await page.getByRole('navigation', { name: 'Workspace' }).getByRole('link', { name: 'Organizations' }).click()
  const platform = page.getByRole('link', { name: 'Platform', exact: true })
  if (!(await platform.isVisible())) {
    await page.getByLabel('Name').fill('Platform')
    await page.getByRole('button', { name: 'Create organization' }).click()
  }
  await platform.click()
  const flow = page.getByRole('link', { name: 'flow', exact: true })
  if (!(await flow.isVisible())) {
    await page.locator('#project-name').fill('flow')
    await page.getByRole('button', { name: 'Create project' }).click()
  }
  await expect(flow).toBeVisible()
  await screenshot(page, 'organization-light-1440.png')

  await page.getByRole('navigation', { name: 'Workspace' }).getByRole('link', { name: 'Users' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Users')
  await expect(page.getByRole('cell', { name: 'ada', exact: true })).toBeVisible()
  const hopper = page.getByRole('cell', { name: 'hopper', exact: true })
  if (!(await hopper.isVisible())) {
    await page.getByRole('button', { name: 'Create user' }).click()
    await page.locator('#new-username').fill('hopper')
    await page.locator('#new-email').fill('hopper@example.com')
    await page.locator('#new-display').fill('Grace Hopper')
    await page.locator('#new-display').press('Enter')
    await expect(page.getByRole('heading', { name: 'Temporary password' })).toBeVisible()
    await page.getByRole('button', { name: 'Close' }).click()
  }
  await expect(hopper).toBeVisible()
  await screenshot(page, 'users-light-1440.png')

  await preference(page, 'Dark')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await screenshot(page, 'users-dark-1440.png')
  await preference(page, 'RU')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Пользователи')
  await page.setViewportSize({ width: 1366, height: 768 })
  await screenshot(page, 'users-dark-ru-1366.png')

  await page.locator('.account-toggle').click()
  await page.getByRole('button', { name: 'Выход' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Вход в Aproximity Flow')
  await page.setViewportSize({ width: 1440, height: 900 })
  await preference(page, 'EN')
  await preference(page, 'Light')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password', { exact: true }).fill('wrong-password-1')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('alert')).toContainText('username or password')
  await screenshot(page, 'login-light-1440.png')

  await page.goto('/system?from=login')
  await expect(page).toHaveURL(/login\?next=/)
  await page.getByLabel('Username').fill('ada')
  await page.locator('#password').fill(password)
  await page.locator('#password').press('Enter')
  await expect(page).toHaveURL(/^https?:\/\/[^/]+\/admin\/system\?from=login$/)
  await page.reload()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status')
  const { cookies } = await page.context().storageState()
  await writeFile(authState, JSON.stringify({ cookies, origins: [] }), { mode: 0o600 })
  await page.goto('/schedules')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Schedules')
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused()
})

test('guest routing, keyboard, pending and sanitized errors', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 })
  await page.goto('/system')
  await expect(page.locator('h1')).toHaveText('Sign in to Aproximity Flow')
  await expect(page.locator('.product-shell, nav, [data-testid="check-database"]')).toHaveCount(0)
  await page.locator('#username').fill('unknown-user')
  await page.keyboard.press('Tab')
  const secret = page.locator('#password')
  await expect(secret).toBeFocused()
  await secret.fill('incorrect')
  await page.getByRole('button', { name: 'Show password' }).click()
  await expect(secret).toHaveAttribute('type', 'text')
  await page.getByRole('button', { name: 'Hide password' }).click()
  await expect(secret).toHaveAttribute('type', 'password')
  await secret.press('Enter')
  const alert = page.getByRole('alert')
  await expect(alert).toContainText('username or password')
  let calls = 0
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route('**/auth/login', async route => {
    calls++
    await gate
    await route.fulfill({ status: 503, body: 'private details' })
  })
  await secret.press('Enter')
  await expect(page.locator('[type=submit]')).toBeDisabled()
  await page.locator('form').dispatchEvent('submit')
  release()
  await expect(alert).toContainText('temporarily unavailable')
  expect(calls).toBe(1)
  await page.route('**/auth/login', route => route.fulfill({ status: 429, body: '' }))
  await secret.press('Enter')
  await expect(alert).toContainText('Too many attempts')
  await page.route('**/auth/login', route => route.abort())
  await secret.press('Enter')
  await expect(alert).toContainText('could not be reached')
  await preference(page, 'RU')
  await expect(alert).toContainText('Сервер недоступен')
  expect(await page.locator('.auth').evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
})

test('403 preserves the session and concurrent 401 responses expire it once', async ({ page }) => {
  await page.goto('/login')
  await page.locator('#username').fill('ada')
  await page.locator('#password').fill(password)
  await page.locator('#password').press('Enter')
  await expect(page.locator('h1')).toHaveText('Overview')
  const second = await page.context().newPage()
  await second.goto('/system')
  await expect(second.locator('h1')).toHaveText('System status')
  await second.close()
  await page.route('**/auth/me', route => route.fulfill({ status: 403, json: {} }), { times: 1 })
  const denied = page.waitForResponse(response => response.status() === 403)
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await denied
  await expect(page.locator('h1')).toHaveText('Overview')
  await page.context().clearCookies({ name: 'aflow_session' })
  await page.evaluate(() => {
    window.dispatchEvent(new Event('focus'))
    window.dispatchEvent(new Event('focus'))
  })
  await expect(page.getByRole('status')).toContainText('session has expired')
  await expect(page.locator('.product-shell')).toHaveCount(0)
})

test('an organization owner without platform access cannot issue runner tokens', async ({ page }) => {
  const api = page.request
  async function csrf() {
    const response = await api.get('/api/v1/auth/csrf')
    return { 'X-CSRF-Token': (await response.json()).token }
  }
  const headers = await csrf()
  expect((await api.post('/api/v1/auth/login', { headers, data: { username: 'ada', password } })).status()).toBe(200)
  const username = 'operator' + Date.now()
  const created = await api.post('/api/v1/users', { headers, data: {
    username, display_name: 'Operator', email: username+'@example.test', platform_role: 'member',
  } })
  expect(created.status()).toBe(201)
  await page.context().clearCookies()
  const memberHeaders = await csrf()
  expect((await api.post('/api/v1/auth/login', { headers: memberHeaders, data: {
    username, password: (await created.json()).temporary_password,
  } })).status()).toBe(200)
  const org = await api.post('/api/v1/organizations', { headers: memberHeaders, data: { name: username } })
  expect(org.status()).toBe(201)
  const enrollment = await api.post('/api/v1/organizations/'+(await org.json()).id+'/runners', {
    headers: memberHeaders, data: { name: 'test', tags: ['linux'], concurrency: 1 },
  })
  expect(enrollment.status()).toBe(403)
  expect(await enrollment.json()).not.toHaveProperty('token')
  expect((await api.get('/api/v1/admin/audit')).status()).toBe(403)
  await page.goto('/runners/new')
  await expect(page.locator('h1')).toHaveText('Access denied')
  await expect(page.locator('.area-link, #enrollment-token')).toHaveCount(0)
  await page.getByRole('main').getByRole('link', { name: 'Return to workspace' }).click()
  await expect(page.locator('h1')).toHaveText('Overview')
})
