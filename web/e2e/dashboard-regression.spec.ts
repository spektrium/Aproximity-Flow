import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { request } from 'node:http'
import { createServer } from 'node:https'
import { expect, test, type Page } from '@playwright/test'
import { csrfHeader } from './support'

const sizes = [[390,844], [768,1024], [1280,720], [1366,768], [1440,900], [1920,1080], [2560,1440]]
const project = process.env.AFLOW_UI_PROJECT
const work = process.env.AFLOW_UI_WORK

async function brand(page: Page) {
  const icon = page.locator('link[rel=icon]')
  await expect(icon).toHaveAttribute('href', '/favicon.svg')
  const response = await page.request.get(await icon.evaluate((link: HTMLLinkElement) => link.href))
  expect(response.status()).toBe(200)
  expect(response.headers()['content-type']).toContain('image/svg+xml')
  expect(await response.text()).toContain('<svg')
  const logos = page.locator('.auth-brand img, .brand img')
  await expect(logos.first()).toBeVisible()
  for (const logo of await logos.all()) {
    expect(await logo.evaluate(async (img: HTMLImageElement) => {
      await img.decode()
      return !!img.currentSrc && img.complete && img.naturalWidth > 0 && img.naturalHeight > 0
    })).toBe(true)
  }
}

async function geometry(page: Page, width: number, height: number) {
  await page.setViewportSize({ width, height })
  await page.evaluate(() => document.fonts.ready)
  const layout = await page.evaluate(() => {
    const rect = (s: string) => document.querySelector(s)!.getBoundingClientRect()
    const recent = rect('.dashboard-recent')
    const attention = rect('.dashboard-attention')
    const top = rect('.dashboard-kpis')
    const next = rect('.dashboard-chart')
    const row = document.querySelector('.dashboard-runs li')
    return { width: document.documentElement.scrollWidth, top: recent.top - top.bottom,
      horizontal: attention.left - recent.right, vertical: next.top - recent.bottom,
      aligned: Math.abs(attention.top - recent.top), first: row?.getBoundingClientRect().bottom }
  })
  expect(layout.width).toBeLessThanOrEqual(width)
  for (const gap of [layout.vertical, layout.top, ...(width >= 1280 ? [layout.horizontal] : [])]) {
    expect(gap).toBeGreaterThanOrEqual(12)
    expect(gap).toBeLessThanOrEqual(16)
  }
  if (width >= 1280) {
    expect(layout.aligned).toBeLessThan(1)
    if (layout.first) expect(layout.first).toBeLessThan(height)
  }
}

async function checkDashboard(page: Page) {
  await expect(page.locator('.dashboard[aria-busy=false]')).toBeVisible()
  await brand(page)
  await expect(page.locator('.dashboard [role=alert]')).toHaveCount(0)
  const rows = page.locator('.dashboard-runs li a')
  const ids = await rows.evaluateAll(links => links.map(link => link.getAttribute('href')))
  await expect(page.locator('.bar-stack')).toHaveCount(7)
  for (const [width,height] of sizes) await geometry(page, width, height)
  await page.locator('.period-control .app-select').click()
  await page.getByRole('option', { name: /30/ }).click()
  await expect(page.locator('.bar-stack')).toHaveCount(30)
  expect(await rows.evaluateAll(links => links.map(link => link.getAttribute('href')))).toEqual(ids)
}

if (!project) {
  test('dashboard geometry, static resources and period independence', async ({ page }) => {
    await page.goto('/')
    await checkDashboard(page)
  })
  for (const failure of ['500', 'timeout', 'malformed']) test('attention outage preserves history and activity: ' + failure, async ({ page }) => {
    await page.route('**/api/v1/attention?*', route => failure === 'timeout'
      ? route.abort('timedout')
      : route.fulfill({ status: failure === '500' ? 500 : 200, json: {} }))
    await page.goto('/')
    const alert = page.locator('.dashboard-attention [role=alert]')
    await expect(alert).toBeVisible()
    if (failure === '500') await expect(alert).toContainText('500')
    await expect(page.locator('.bar-stack')).toHaveCount(7)
    await expect(page.locator('.dashboard-recent [role=alert]')).toHaveCount(0)
    await page.unroute('**/api/v1/attention?*')
    await page.locator('.dashboard-attention button').click()
    await expect(page.locator('.dashboard-attention [role=alert]')).toHaveCount(0)
  })
} else {
  // Preserve the same authenticated context and the HTTP cache across the cutover.
  test.describe.configure({ mode: 'serial' })
  let page: Page
  let origin: string
  let proxy: ReturnType<typeof createServer>
  let before: { id: string; project_id: string }[]
  const errors: string[] = []
  test.beforeAll(async ({ browser, baseURL }) => {
    page = await browser.newPage({ ignoreHTTPSErrors: true })
    expect(project).toMatch(/^aflow-ci-smoke-[0-9a-f]{16}$/)
    proxy = createServer({ key: readFileSync(work + '/server.key'), cert: readFileSync(work + '/server.crt') }, (req, res) => {
      const upstream = request(new URL(req.url!, baseURL), {
        method: req.method, headers: { ...req.headers, 'x-forwarded-proto': 'https' },
      }, response => {
        res.writeHead(response.statusCode!, response.headers)
        response.pipe(res)
      })
      upstream.on('error', () => { res.writeHead(502); res.end() })
      req.pipe(upstream)
    })
    await new Promise<void>(resolve => proxy.listen(0, '127.0.0.1', resolve))
    const address = proxy.address()
    if (!address || typeof address === 'string') throw Error('proxy')
    origin = 'https://127.0.0.1:' + address.port
    page.on('pageerror', e => errors.push(e.message))
    page.on('console', m => {
      if (m.type() === 'error' && !m.location().url.endsWith('/api/v1/auth/me')) errors.push(m.text())
    })
    page.on('response', r => {
      if (r.status() >= 400 && /\.(svg|css|js)$/.test(r.url())) errors.push(r.url())
    })
  })
  test.afterAll(async () => {
    proxy?.close()
    await page?.close()
  })
  const history = async () => (await (await page.request.get(origin + '/api/v1/pipelines')).json()).items
  test('published baseline on TLS with old runs', async () => {
    const account = JSON.parse(readFileSync(work + '/bootstrap', 'utf8'))
    await page.goto(origin + '/login')
    await brand(page)
    await page.locator('#username').fill(account.username)
    await page.locator('#password').fill(account.password)
    await page.locator('form button[type=submit]').click()
    const metrics = page.locator('.dashboard-metric strong')
    await expect(metrics).toHaveText(['15', '0', '—'])
    await expect(page.locator('.bar-stack')).toHaveCount(0)
    before = await history()
    expect(before).toHaveLength(16)
    expect(errors).toEqual([])
  })
  test('swap the image, preserve history, session and cached assets', async () => {
    const metrics = page.locator('.dashboard-metric strong')
    execFileSync('docker', ['compose', '-p', project, 'up', '--wait', '--no-build', '--pull', 'never', 'server'], {
      env: { ...process.env, COMPOSE_FILE: process.env.AFLOW_UI_FILES, AFLOW_SERVER_REFERENCE: process.env.AFLOW_UI_CANDIDATE },
      stdio: 'inherit',
    })
    await page.reload()
    await expect(metrics).toHaveText(['3', '0', '—'])
    expect(await history()).toEqual(before)
    const links = page.locator('.dashboard-runs li a')
    await expect(links).toHaveCount(8)
    for (let i = 0; i < 8; i++) await expect(links.nth(i)).toHaveAttribute('href', new RegExp(before[i].id))
    await expect(page.locator('.dashboard-projects li')).toHaveCount(4)
    await expect(page.locator('.dashboard-attention li')).toHaveCount(3)
    expect(errors).toEqual([])
  })
  test('range switch and responsive layout on the candidate', async () => {
    await checkDashboard(page)
    const metrics = page.locator('.dashboard-metric strong')
    for (const locale of ['ru','en']) for (const theme of ['light','dark']) {
      await page.evaluate(({ locale, theme }) => {
        localStorage.setItem('aflow.locale', locale)
        localStorage.setItem('aflow.theme', theme)
        localStorage.setItem('aflow.sidebar', theme === 'light' ? 'collapsed' : 'open')
      }, { locale, theme })
      await page.reload()
      await expect(metrics).toHaveText(['3', '0', '—'])
      for (const [width,height] of sizes.filter(([w]) => [1366,1440,2560].includes(w))) await geometry(page, width, height)
    }
    expect(errors).toEqual([])
  })
  test('attention opens the selected job and recent opens the exact run', async () => {
    const links = page.locator('.dashboard-runs li a')
    const href = await page.locator('.dashboard-attention li a').first().getAttribute('href')
    expect(href).toContain('job=')
    await page.locator('.dashboard-attention header a').click()
    await expect(page.locator('.attention-list li')).toHaveCount(3)
    await page.locator('.attention-list li a').first().click()
    await expect(page).toHaveURL(origin + href)
    await page.reload()
    await brand(page)
    await page.goto(origin)
    await links.first().click()
    await expect(page).toHaveURL(new RegExp(before[0].id))
    expect(errors).toEqual([])
  })
  test('new queued run is active and does not resolve an earlier failure', async () => {
    const headers = await csrfHeader(page)
    const created = await page.request.post(origin + '/api/v1/projects/' + before[6].project_id + '/pipelines', { headers, data: {} })
    expect(created.status()).toBe(201)
    const run = await created.json()
    await page.goto(origin)
    await expect(page.locator('.dashboard-metric strong')).toHaveText(['3', '1', '—'])
    await expect(page.locator('.dashboard-runs li a').first()).toHaveAttribute('href', new RegExp(run.id))
    await expect(page.locator('.bar-stack')).toHaveCount(7)
    expect(errors).toEqual([])
  })
  test('a new account cannot read any of the seeded projects or runs', async () => {
    const username = 'visitor'
    const created = await page.request.post(origin + '/api/v1/users', {
      headers: await csrfHeader(page),
      data: { username, display_name: 'Visitor', email: 'visitor@example.test', platform_role: 'member' },
    })
    expect(created.status()).toBe(201)
    await page.context().clearCookies()
    await page.goto(origin + '/login')
    await page.locator('#username').fill(username)
    await page.locator('#password').fill((await created.json()).temporary_password)
    await page.locator('form button[type=submit]').click()
    await expect(page.locator('.dashboard-metric strong')).toHaveText(['0', '0', '—'])
    await expect(page.locator('.dashboard-runs li, .dashboard-projects li, .dashboard-attention li')).toHaveCount(0)
    expect(await history()).toEqual([])
    for (const path of ['attention', 'projects']) {
      const response = await page.request.get(origin + '/api/v1/' + path)
      expect(response.status()).toBe(200)
      expect((await response.json()).items).toEqual([])
    }
    expect(errors).toEqual([])
  })
}
