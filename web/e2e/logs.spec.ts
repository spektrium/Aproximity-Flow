import { expect, test } from '@playwright/test'
import { createProject, screenshot, signIn } from './support'

test('keeps logs scoped to the selected job and searches real output', async ({ page, context, browser }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await signIn(page)
  const { organization, project, headers } = await createProject(page, 'logs')
  const tags = [project.name]
  const source = `version: 1
stages: [test]
defaults:
  tags: [${tags[0]}]
  image: alpine:3.22
jobs:
  alpha:
    stage: test
    steps: [{run: echo alpha}]
  beta:
    stage: test
    needs: [alpha]
    steps: [{name: Check beta, run: echo beta}]
  manual-release:
    stage: test
    needs: [alpha]
    when: manual
    steps: [{run: echo release}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  const created = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
  expect(created.status()).toBe(201)
  const run = await created.json()
  const registration = await page.request.post(`/api/v1/organizations/${organization.id}/runners`, { headers, data: { name: project.name, tags, concurrency: 1 } })
  expect(registration.status()).toBe(201)
  const enrollment = await registration.json()
  const enrolled = await page.request.post('/runner/v1/enroll', { data: { token: enrollment.enrollment_token, version: 'e2e', protocol: 1 } })
  expect(enrolled.status()).toBe(201)
  const credential = await enrolled.json()
  const bearer = { Authorization: `Bearer ${credential.token}` }
  const archived = 'Archived attempt\r\n\x1b[31m***\x1b[0m\n'
  const historicalLines = Array.from({ length: 160 }, (_, index) => `historical ${index + 1}\n`).join('')
  let failedLease: { attempt_id: string; fencing_epoch: number } | undefined
  for (const index of [0, 1]) {
    const acquired = await page.request.post('/runner/v1/acquire', { headers: bearer })
    expect(acquired.status()).toBe(200)
    const grant = await acquired.json()
    expect(grant.pipeline_id).toBe(run.id)
    const lease = { attempt_id: grant.attempt_id, fencing_epoch: grant.fencing_epoch }
    expect((await page.request.post('/runner/v1/start', { headers: bearer, data: lease })).ok()).toBeTruthy()
    for (const [sequence, text] of [[1, `Job: ${grant.job_name}\nfirst line\n`], [3, 'after-gap\nline one\nline two\n' + 'Long output '.repeat(24) + '\n']]) {
      const uploaded = await page.request.post('/runner/v1/logs', { headers: bearer, data: { ...lease, sequence, data: Buffer.from(String(text)).toString('base64') } })
      expect(uploaded.ok()).toBeTruthy()
    }
    if (grant.job_name === 'beta') {
      failedLease = lease
      const uploaded = await page.request.post('/runner/v1/logs', {
        headers: bearer,
        data: { ...lease, sequence: 4, data: Buffer.from(archived + historicalLines).toString('base64') },
      })
      expect(uploaded.ok()).toBeTruthy()
      expect((await page.request.post('/runner/v1/finish', { headers: bearer, data: { ...lease, result: 'failed' } })).ok()).toBeTruthy()
      continue
    }
    const finish = await page.request.post('/runner/v1/finish', { headers: bearer, data: { ...lease, result: 'succeeded' } })
    expect(finish.ok(), `attempt ${index}`).toBeTruthy()
  }
  await page.goto(`/pipelines/${run.id}`)
  await page.locator('.graph-select').filter({ hasText: 'alpha' }).click()
  const log = page.locator('.log-screen')
  await expect(log).toContainText('Job: alpha')
  await expect(page.locator('.log-gap')).toContainText('missing sequence')
  await expect(log.locator('.log-line').filter({ hasText: 'line two' })).toHaveCount(1)
  expect(failedLease).toBeDefined()
  await page.locator('.graph-select').filter({ hasText: 'beta' }).click()
  const inspector = page.locator('.job-inspector')
  await expect(inspector.locator('.inspector-heading')).toContainText('Failed')
  await screenshot(page, 'failed-attempt.png')
  const overview = page.locator('.pipeline-tabs > .tabs-list')
  const workspace = page.locator('.run-workspace')
  const graph = page.locator('.pipeline-graph')
  const divider = workspace.getByRole('separator')
  await expect(divider).toHaveAttribute('aria-orientation', 'horizontal')
  const bounds = (await workspace.boundingBox())!
  const initial = (await graph.boundingBox())!
  expect(Math.abs(bounds.width - initial.width)).toBeLessThan(4)
  expect((await log.boundingBox())!.width).toBeGreaterThan(bounds.width * .95)
  expect((await inspector.boundingBox())!.y).toBeGreaterThan(initial.y + initial.height)
  await divider.press('ArrowUp')
  await expect.poll(async () => (await graph.boundingBox())!.height).toBeLessThan(initial.height)
  await divider.press('ArrowDown')
  await expect.poll(async () => (await graph.boundingBox())!.height).toBeCloseTo(initial.height, 0)
  for (const [key, arrow, limit] of [['Home', 'ArrowUp', 'min'], ['End', 'ArrowDown', 'max']]) {
    await divider.press(key)
    const value = await divider.getAttribute('aria-value' + limit)
    await expect(divider).toHaveAttribute('aria-valuenow', value!)
    await divider.press(arrow)
    await expect(divider).toHaveAttribute('aria-valuenow', value!)
  }
  const theme = page.getByRole('combobox', { name: 'Log theme' })
  await theme.selectOption('dark')
  await page.getByRole('button', { name: 'Side', exact: true }).click()
  await expect(divider).toHaveAttribute('aria-orientation', 'vertical')
  await page.reload()
  await expect(theme).toHaveValue('dark')
  await expect(divider).toHaveAttribute('aria-orientation', 'vertical')
  await page.getByRole('button', { name: 'Bottom', exact: true }).click()
  await page.getByRole('button', { name: 'Collapse inspector' }).click()
  await expect(inspector).toBeHidden()
  await graph.locator('.graph-select').filter({ hasText: 'beta' }).click()
  await expect(inspector).toBeVisible()
  await page.getByRole('button', { name: 'Reset workspace settings' }).click()
  await expect(theme).toHaveValue('app')
  const baseline = process.env.AFLOW_E2E_POLISH_BASELINE
  if (baseline) {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await page.evaluate(() => localStorage.setItem('aflow.theme', 'dark'))
    const path = `/pipelines/${run.id}?job=${new URL(page.url()).searchParams.get('job')}`
    const baselineContext = await context.browser()!.newContext({
      storageState: await context.storageState(),
      viewport: page.viewportSize() ?? undefined,
    })
    const before = await baselineContext.newPage()
    await before.goto(baseline + path)
    await before.evaluate(() => localStorage.setItem('aflow.theme', 'dark'))
    await before.reload()
    await expect(before.locator('.log-screen')).toContainText('historical 160')
    await before.screenshot({ path: test.info().outputPath('pipeline-before.png'), animations: 'disabled' })
    await baselineContext.close()
    await page.reload()
    await expect(log).toContainText('historical 160')
    await page.screenshot({ path: test.info().outputPath('pipeline-after.png'), animations: 'disabled' })
  }
  const observer = await browser.newContext({ storageState: await context.storageState() })
  const watching = await observer.newPage()
  await watching.goto(page.url())
  const observed = watching.locator('.job-inspector')
  await expect(observed.locator('.inspector-heading')).toContainText('Failed')
  let reads = 0
  watching.on('request', request => {
    if (/\/api\/v1\/pipelines\/[^/?]+$/.test(request.url())) reads++
  })
  const started = Date.now()
  const retried = page.waitForResponse(response => response.request().method() === 'POST' && /\/api\/v1\/jobs\/.*\/retry$/.test(response.url()))
  await inspector.getByRole('button', { name: 'Retry' }).click()
  const retry = page.getByRole('dialog')
  if (await retry.isVisible()) await retry.getByRole('button', { name: 'Retry' }).click()
  expect((await retried).status()).toBe(204)
  const acquired = await page.request.post('/runner/v1/acquire', { headers: bearer })
  expect(acquired.status()).toBe(200)
  const grant = await acquired.json()
  expect(grant.job_name).toBe('beta')
  const activeLease = { attempt_id: grant.attempt_id, fencing_epoch: grant.fencing_epoch }
  expect((await page.request.post('/runner/v1/start', { headers: bearer, data: activeLease })).ok()).toBeTruthy()

  const attempts = inspector.getByRole('combobox', { name: 'Attempt' })
  await attempts.click()
  await expect(page.getByRole('listbox').getByRole('option')).toHaveCount(2)
  await page.keyboard.press('Escape')
  await attempts.click()
  await page.getByRole('option', { name: /Running/ }).click()
  await expect(inspector.locator('.inspector-heading')).toContainText('Running')
  const longLiveLog = Array.from({ length: 150 }, (_, index) => `live record ${index}\n`).join('')
  const live = await page.request.post('/runner/v1/logs', {
    headers: bearer,
    data: { ...activeLease, sequence: 4, data: Buffer.from(longLiveLog + 'live output\n').toString('base64') },
  })
  expect(live.ok()).toBeTruthy()
  await expect(log).toContainText('live output')
  await expect(observed.locator('.attempt-control .app-select')).toHaveText('#2 · Running', { timeout: 22000 })
  await expect(observed).toContainText('live output')
  await expect(observed.getByRole('button', { name: 'Retry' })).toHaveCount(0)
  console.log('Retry observer', { reads, elapsed: Date.now() - started })
  await observer.close()
  await log.evaluate(element => { element.scrollTop = 0 })
  const follow = inspector.getByRole('button', { name: 'Follow' })
  await expect(follow).toHaveAttribute('aria-pressed', 'false')
  expect((await page.request.post('/runner/v1/logs', { headers: bearer, data: {
    ...activeLease, sequence: 5, data: Buffer.from('new record\n').toString('base64'),
  } })).ok()).toBeTruthy()
  await expect.poll(() => log.evaluate(element => element.scrollTop)).toBe(0)
  await follow.click()
  await expect(log).toContainText('new record')
  await expect(page.locator('.inspector-heading')).toContainText('Running')
  expect((await page.request.post('/runner/v1/finish', { headers: bearer, data: { ...activeLease, result: 'succeeded' } })).ok()).toBeTruthy()
  await expect(inspector.locator('.inspector-heading')).toContainText('Succeeded')
  await attempts.click()
  await page.getByRole('option', { name: /Failed/ }).click()
  await expect(inspector.locator('.inspector-heading')).toContainText('Failed')
  await expect(log).toContainText('historical 160')
  await expect(log).not.toContainText('Job: alpha')
  await expect(log).not.toContainText('Archived attempt')
  await page.getByRole('textbox', { name: 'Search logs' }).fill('line two')
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(log.locator('[data-match="true"]')).toContainText('line two')
  await overview.getByRole('tab', { name: 'Logs' }).click()
  await expect(graph).toBeHidden()
  await expect(page.locator('.log-viewer')).toHaveCount(1)
  await expect(page.locator('.log-search')).toHaveValue('line two')
  await expect(inspector.locator('.inspector-heading')).toContainText('Failed')
  await screenshot(page, 'archived-attempt.png')
  await overview.getByRole('tab', { name: 'Overview' }).click()
  await expect(log.locator('[data-match="true"]')).toContainText('line two')
  await inspector.getByRole('button', { name: 'Copy logs' }).click()
  await expect(page.getByText('Logs copied.')).toBeVisible()
  const clipboard = await page.evaluate(() => navigator.clipboard.readText())
  expect(clipboard).toContain('Job: beta')
  expect(clipboard.replace(/\r\n/g, '\n')).toContain('Archived attempt\n***\n')
  expect(clipboard).toContain(historicalLines)
  expect(clipboard).not.toContain('live output')
  expect(clipboard).not.toContain('missing sequence')
  expect(clipboard).not.toContain('\x1b')
  await page.locator('.toast').filter({ hasText: 'Logs copied.' }).getByRole('button', { name: 'Close' }).click()
  await inspector.getByRole('button', { name: 'Line numbers' }).click()
  await expect(log.locator('.log-number')).toHaveCount(0)
  await page.getByRole('button', { name: 'Match case' }).click()
  await page.getByRole('textbox', { name: 'Search logs' }).fill('LINE TWO')
  await expect(page.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: 'Wrap lines' }).click()
  await expect(log).toHaveAttribute('data-wrap', 'true')
  const logPosition = await log.evaluate(element => element.scrollTop)
  await page.getByRole('button', { name: 'Fullscreen logs' }).click()
  await expect(page.getByRole('button', { name: 'Exit fullscreen' })).toBeVisible()
  await expect(page.locator('.log-fullscreen-heading')).toContainText('Attempt #1')
  await expect(page.locator('.log-fullscreen-heading')).toContainText('Failed')
  await inspector.getByRole('button', { name: 'Copy logs' }).click()
  await expect(inspector.locator('.log-viewer .toast').filter({ hasText: 'Logs copied.' })).toBeVisible()
  await inspector.locator('.toast').filter({ hasText: 'Logs copied.' }).getByRole('button', { name: 'Close' }).click()
  await page.getByRole('button', { name: 'Exit fullscreen' }).click()
  await expect.poll(() => log.evaluate(element => element.scrollTop)).toBe(logPosition)
  await page.route(url => url.pathname === `/api/v1/attempts/${failedLease!.attempt_id}/logs` && url.searchParams.get('after') === '0',
    route => route.fulfill({ status: 403, json: { code: 'forbidden' } }), { times: 1 })
  await inspector.getByRole('button', { name: 'Copy logs' }).click()
  await expect(page.getByText('The browser could not copy the log. Try downloading it.')).toBeVisible()
  await page.getByRole('tab', { name: 'Steps' }).click()
  await expect(page.getByText('Check beta')).toBeVisible()
  await page.getByRole('tablist', { name: 'Job inspector' }).getByRole('tab', { name: 'Logs' }).click()
  const logControls = await inspector.locator('.log-tools .icon-button').evaluateAll(controls => controls.map(button => {
    const bounds = button.getBoundingClientRect()
    const glyph = button.querySelector('svg')?.getBoundingClientRect()
    return {
      width: bounds.width,
      height: bounds.height,
      offset: glyph ? Math.abs((glyph.y + glyph.height / 2) - (bounds.y + bounds.height / 2)) : 0,
    }
  }))
  expect(logControls.every(control => control.width === 30 && control.height === 30 && control.offset <= 1)).toBeTruthy()
  const downloading = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download' }).click()
  expect((await downloading).suggestedFilename()).toContain('.log')
  const manual = page.locator('.graph-job').filter({ hasText: 'manual-release' })
  const played = page.waitForResponse(response => response.request().method() === 'POST' && /\/api\/v1\/jobs\/.*\/play$/.test(response.url()))
  await manual.getByRole('button', { name: 'Run manual' }).click()
  expect((await played).status()).toBe(204)
  const released = await page.request.post('/runner/v1/acquire', { headers: bearer })
  expect(released.status()).toBe(200)
  const release = await released.json()
  expect(release.job_name).toBe('manual-release')
  const releaseLease = { attempt_id: release.attempt_id, fencing_epoch: release.fencing_epoch }
  expect((await page.request.post('/runner/v1/start', { headers: bearer, data: releaseLease })).ok()).toBeTruthy()
  expect((await page.request.post('/runner/v1/finish', { headers: bearer, data: { ...releaseLease, result: 'succeeded' } })).ok()).toBeTruthy()
  await expect(page.locator('.run-meta')).toContainText('Succeeded')
  await inspector.getByRole('link', { name: 'Open job' }).click()
  await expect(page).toHaveURL(new RegExp(`attempt=${failedLease!.attempt_id}`))
  await expect(log).toContainText('historical 160')
})
