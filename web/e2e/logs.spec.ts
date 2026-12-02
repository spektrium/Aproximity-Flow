import { expect, test } from '@playwright/test'
import { createProject, signIn } from './support'

test('keeps logs scoped to the selected job and searches real output', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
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
  let activeLease: { attempt_id: string; fencing_epoch: number } | undefined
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
      activeLease = lease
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
  expect(activeLease).toBeDefined()
  const stream = page.waitForResponse(response => response.url().includes(`/attempts/${activeLease!.attempt_id}/logs/stream`))
  await page.locator('.graph-select').filter({ hasText: 'beta' }).click()
  expect((await stream).status()).toBe(200)
  const live = await page.request.post('/runner/v1/logs', {
    headers: bearer,
    data: { ...activeLease, sequence: 4, data: Buffer.from('live output\n').toString('base64') },
  })
  expect(live.ok()).toBeTruthy()
  await expect(log).toContainText('live output')
  await expect(page.locator('.inspector-heading')).toContainText('Running')
  expect((await page.request.post('/runner/v1/finish', { headers: bearer, data: { ...activeLease, result: 'succeeded' } })).ok()).toBeTruthy()
  await expect(log).toContainText('Job: beta')
  await expect(log).not.toContainText('Job: alpha')
  await page.getByRole('textbox', { name: 'Search logs' }).fill('line two')
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await expect(log.locator('[data-match="true"]')).toContainText('line two')
  await page.getByRole('button', { name: 'Match case' }).click()
  await page.getByRole('textbox', { name: 'Search logs' }).fill('LINE TWO')
  await expect(page.getByRole('button', { name: 'Next', exact: true })).toBeDisabled()
  await page.getByRole('button', { name: 'Wrap lines' }).click()
  await expect(log).toHaveAttribute('data-wrap', 'true')
  await page.getByRole('button', { name: 'Fullscreen logs' }).click()
  await expect(page.getByRole('button', { name: 'Exit fullscreen' })).toBeVisible()
  await page.getByRole('button', { name: 'Exit fullscreen' }).click()
  await page.getByRole('tab', { name: 'Steps' }).click()
  await expect(page.getByText('Check beta')).toBeVisible()
  await page.getByRole('tablist', { name: 'Job inspector' }).getByRole('tab', { name: 'Logs' }).click()
  const downloading = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download' }).click()
  expect((await downloading).suggestedFilename()).toContain('.log')
})
