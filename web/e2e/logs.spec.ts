import { expect, test, type Page } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 900 })
})

test('shows a scoped log with a visible gap', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Username').fill('ada')
  await page.getByLabel('Password').fill('correct horse battery')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System status', { timeout: 20_000 })
  const token = await csrf(page)
  const projects = await page.request.get('/api/v1/projects')
  const project = (await projects.json()).items.find((item: { name: string }) => item.name === 'flow')
  const organizations = await page.request.get('/api/v1/organizations')
  const organization = (await organizations.json()).items[0]
  const run = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers: { 'X-CSRF-Token': token }, data: {} })
  expect(run.ok()).toBeTruthy()
  const enrolled = await page.request.post(`/api/v1/organizations/${organization.id}/runners`, {
    headers: { 'X-CSRF-Token': token },
    data: { name: `log-${Date.now()}`, tags: [], concurrency: 1 },
  })
  const enrollment = await enrolled.json()
  const credential = await page.request.post('/runner/v1/enroll', { data: { token: enrollment.enrollment_token, version: 'e2e', protocol: 1 } })
  const runner = await credential.json()
  const acquired = await page.request.post('/runner/v1/acquire', { headers: { Authorization: `Bearer ${runner.token}` } })
  expect(acquired.status()).toBe(200)
  const grant = await acquired.json()
  await page.request.post('/runner/v1/start', { headers: { Authorization: `Bearer ${runner.token}` }, data: { attempt_id: grant.attempt_id, fencing_epoch: grant.fencing_epoch } })
  await page.request.post('/runner/v1/logs', {
    headers: { Authorization: `Bearer ${runner.token}` },
    data: { attempt_id: grant.attempt_id, fencing_epoch: grant.fencing_epoch, sequence: 1, data: Buffer.from('<script>alert(1)</script>\n').toString('base64') },
  })
  await page.request.post('/runner/v1/logs', {
    headers: { Authorization: `Bearer ${runner.token}` },
    data: { attempt_id: grant.attempt_id, fencing_epoch: grant.fencing_epoch, sequence: 3, data: Buffer.from('after-gap\n').toString('base64') },
  })
  await page.goto(`/pipelines/${grant.pipeline_id}`)
  await page.getByRole('article').filter({ hasText: grant.job_name }).click()
  await expect(page.locator('.log-screen')).toContainText('<script>alert(1)</script>')
  await expect(page.locator('.log-gap')).toContainText('missing sequence')
  await expect(page.locator('img')).toHaveCount(0)
  await page.screenshot({ path: '../artifacts/screenshots/phase-06/logs-light-1440.png' })
  await page.getByRole('button', { name: 'Dark' }).click()
  await page.screenshot({ path: '../artifacts/screenshots/phase-06/logs-dark-1440.png' })
  await page.getByRole('button', { name: 'RU' }).click()
  await expect(page.getByLabel('Поиск по журналу')).toBeVisible()
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.screenshot({ path: '../artifacts/screenshots/phase-06/logs-dark-ru-1366.png' })
})

async function csrf(page: Page) {
  const cookies = await page.context().cookies()
  return cookies.find((cookie) => cookie.name === 'aflow_csrf')?.value ?? ''
}
