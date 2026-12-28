import { expect, test, type Browser, type Page } from '@playwright/test'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, open, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { createProject, csrfHeader, screenshot, signIn } from './support'

const runner = process.env.AFLOW_E2E_RUNNER

async function createAccount(page: Page, username: string, displayName: string) {
  const headers = await csrfHeader(page)
  const created = await page.request.post('/api/v1/users', {
    headers,
    data: { username, display_name: displayName, email: username + '@example.test', platform_role: 'member' },
  })
  expect(created.status()).toBe(201)
  return created.json() as Promise<{ user: { username: string }; temporary_password: string }>
}

async function grant(page: Page, organizationID: string, projectID: string, username: string, role: string) {
  const headers = await csrfHeader(page)
  expect((await page.request.post('/api/v1/organizations/' + organizationID + '/members', { headers, data: { username, role: 'member' } })).status()).toBe(204)
  expect((await page.request.post('/api/v1/projects/' + projectID + '/members', { headers, data: { username, role } })).status()).toBe(204)
}

async function signInAs(browser: Browser, baseURL: string, username: string, password: string) {
  const context = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
  await context.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  const page = await context.newPage()
  await page.goto('/login')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Overview')
  return { context, page }
}

async function approvals(page: Page, projectID: string) {
  return (await (await page.request.get('/api/v1/projects/' + projectID + '/approvals')).json()).items as Array<{
    id: string
    job_id: string
    pipeline_id: string
    status: string
    can_approve: boolean
    can_reject: boolean
    deny_reason?: string
  }>
}

test('author, reviewer and observer decide a pending approval from the run inspector', async ({ page, browser, baseURL }, info) => {
  test.skip(!runner, 'Set AFLOW_E2E_RUNNER')
  test.setTimeout(180_000)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { organization, project, headers } = await createProject(page, 'gate')
  const stamp = Date.now()
  const reviewer = await createAccount(page, 'reviewer' + stamp, 'Gate reviewer')
  const observer = await createAccount(page, 'observer' + stamp, 'Gate observer')
  await grant(page, organization.id, project.id, reviewer.user.username, 'admin')
  await grant(page, organization.id, project.id, observer.user.username, 'read')

  const prefix = '/api/v1/projects/' + project.id
  const environment = await page.request.post(prefix + '/environments', {
    headers,
    data: {
      name: 'review',
      kind: 'staging',
      network_profile: 'standard',
      approval_policy: { required_count: 1, prevent_self: true },
    },
  })
  expect(environment.status(), await environment.text()).toBe(201)

  const tag = 'gate-' + project.id
  const source = `version: 3
name: Gate
jobs:
  publish:
    image: alpine:3.22
    runner:
      tags: [${tag}]
    environment: review
    steps: [{run: echo published}]
`
  expect((await page.request.post(prefix + '/pipeline', { headers, data: { source } })).status()).toBe(201)
  const launched = await page.request.post(prefix + '/pipelines', { headers, data: {} })
  expect(launched.status(), await launched.text()).toBe(201)
  const run = await launched.json()

  const registration = await page.request.post('/api/v1/organizations/' + organization.id + '/runners', {
    headers,
    data: { name: 'Gate', tags: [tag], concurrency: 1 },
  })
  expect(registration.status()).toBe(201)
  const state = await mkdtemp(join(tmpdir(), 'aflow-gate-'))
  const config = join(state, 'runner.json')
  const log = await open(info.outputPath('runner.log'), 'w', 0o600)
  const binary = resolve(runner!)
  execFileSync(binary, ['enroll', '--server', baseURL!, '--allow-insecure-http', '--token-stdin', '--config', config], {
    input: (await registration.json()).enrollment_token + '\n',
  })
  const worker = spawn(binary, ['run', '--config', config], { stdio: ['ignore', log.fd, log.fd] })
  const exited = once(worker, 'exit')
  const reviewerSession = await signInAs(browser, baseURL!, reviewer.user.username, reviewer.temporary_password)
  const observerSession = await signInAs(browser, baseURL!, observer.user.username, observer.temporary_password)
  try {
    await expect.poll(async () => (await approvals(page, project.id))[0]?.status, { timeout: 50_000 }).toBe('pending')
    const pending = (await approvals(page, project.id))[0]
    expect(pending.can_approve).toBe(false)
    expect(pending.deny_reason).toBe('self_approval')
    expect(pending.can_reject).toBe(true)

    const authorDenied = await page.request.post('/api/v1/approvals/' + pending.id, {
      headers,
      data: { decision: 'approve', comment: 'author self approval' },
    })
    expect(authorDenied.status()).toBe(403)

    const observerRows = await approvals(observerSession.page, project.id)
    expect(observerRows[0]?.can_approve).toBe(false)
    expect(observerRows[0]?.deny_reason).toBe('missing_permission')
    const observerDenied = await observerSession.page.request.post('/api/v1/approvals/' + pending.id, {
      headers: await csrfHeader(observerSession.page),
      data: { decision: 'approve', comment: 'observer' },
    })
    expect(observerDenied.status()).toBe(403)

    const reviewerRows = await approvals(reviewerSession.page, project.id)
    expect(reviewerRows[0]?.can_approve).toBe(true)
    expect(reviewerRows[0]?.can_reject).toBe(true)

    const runURL = '/pipelines/' + run.id + '?job=' + pending.job_id
    await page.goto(runURL)
    await expect(page.getByRole('tab', { name: 'Approval' })).toBeVisible()
    await expect(page.getByText('You cannot approve a run you started.')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Review and approve' })).toHaveCount(0)

    await screenshot(page, 'approval-author.png')
    await observerSession.page.goto(runURL)
    await expect(observerSession.page.getByText('You do not have permission to approve this environment.')).toBeVisible()
    await expect(observerSession.page.getByRole('button', { name: 'Review and approve' })).toHaveCount(0)
    await expect(observerSession.page.getByRole('button', { name: 'Reject' })).toHaveCount(0)

    await screenshot(observerSession.page, 'approval-observer.png')
    await reviewerSession.page.goto(runURL)
    await expect(reviewerSession.page.getByRole('button', { name: 'Review and approve' })).toBeVisible()
    await screenshot(reviewerSession.page, 'approval-reviewer.png')
    await reviewerSession.page.getByRole('button', { name: 'Side', exact: true }).click()
    await expect(reviewerSession.page.locator('.job-inspector')).toHaveCount(1)
    await reviewerSession.page.getByRole('button', { name: 'Bottom', exact: true }).click()
    await reviewerSession.page.getByRole('button', { name: 'Review and approve' }).click()
    await expect(reviewerSession.page.getByRole('dialog')).toContainText('Approve this plan for this run?')
    await reviewerSession.page.getByRole('dialog').getByRole('button', { name: 'Approve' }).click()
    await expect.poll(async () => (await approvals(reviewerSession.page, project.id))[0]?.status, { timeout: 20_000 }).toBe('approved')

    const duplicate = await reviewerSession.page.request.post('/api/v1/approvals/' + pending.id, {
      headers: await csrfHeader(reviewerSession.page),
      data: { decision: 'approve', comment: 'again' },
    })
    expect(duplicate.status()).toBe(409)

    await reviewerSession.page.reload()
    await expect(reviewerSession.page.getByRole('button', { name: 'Review and approve' })).toHaveCount(0)
    await expect.poll(async () => {
      const current = await (await reviewerSession.page.request.get('/api/v1/pipelines/' + run.id)).json()
      return current.jobs?.[0]?.status
    }, { timeout: 40_000 }).toMatch(/queued|running|succeeded/)
  } finally {
    worker.kill()
    await exited
    await log.close()
    await rm(state, { recursive: true, force: true })
    await reviewerSession.context.close()
    await observerSession.context.close()
  }
})

test('reviewer rejection stays on the run and blocks a second decision', async ({ page, browser, baseURL }, info) => {
  test.skip(!runner, 'Set AFLOW_E2E_RUNNER')
  test.setTimeout(180_000)
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { organization, project, headers } = await createProject(page, 'reject')
  const stamp = Date.now()
  const reviewer = await createAccount(page, 'rejector' + stamp, 'Gate rejector')
  await grant(page, organization.id, project.id, reviewer.user.username, 'admin')
  const prefix = '/api/v1/projects/' + project.id
  expect((await page.request.post(prefix + '/environments', {
    headers,
    data: { name: 'review', kind: 'staging', network_profile: 'standard', approval_policy: { required_count: 1, prevent_self: true } },
  })).status()).toBe(201)
  const tag = 'reject-' + project.id
  expect((await page.request.post(prefix + '/pipeline', {
    headers,
    data: { source: `version: 3
name: Reject
jobs:
  publish:
    image: alpine:3.22
    runner:
      tags: [${tag}]
    environment: review
    steps: [{run: echo published}]
` },
  })).status()).toBe(201)
  const launched = await page.request.post(prefix + '/pipelines', { headers, data: {} })
  expect(launched.status()).toBe(201)
  const run = await launched.json()
  const registration = await page.request.post('/api/v1/organizations/' + organization.id + '/runners', {
    headers, data: { name: 'Reject', tags: [tag], concurrency: 1 },
  })
  expect(registration.status()).toBe(201)
  const state = await mkdtemp(join(tmpdir(), 'aflow-reject-'))
  const config = join(state, 'runner.json')
  const log = await open(info.outputPath('runner.log'), 'w', 0o600)
  const binary = resolve(runner!)
  execFileSync(binary, ['enroll', '--server', baseURL!, '--allow-insecure-http', '--token-stdin', '--config', config], {
    input: (await registration.json()).enrollment_token + '\n',
  })
  const worker = spawn(binary, ['run', '--config', config], { stdio: ['ignore', log.fd, log.fd] })
  const exited = once(worker, 'exit')
  const reviewerSession = await signInAs(browser, baseURL!, reviewer.user.username, reviewer.temporary_password)
  try {
    await expect.poll(async () => (await approvals(page, project.id))[0]?.status, { timeout: 50_000 }).toBe('pending')
    const pending = (await approvals(page, project.id))[0]
    await reviewerSession.page.goto('/pipelines/' + run.id + '?job=' + pending.job_id)
    await reviewerSession.page.getByRole('button', { name: 'Reject' }).click()
    await reviewerSession.page.getByRole('dialog').getByRole('button', { name: 'Reject' }).click()
    await expect.poll(async () => (await approvals(reviewerSession.page, project.id))[0]?.status, { timeout: 20_000 }).toBe('rejected')
    const duplicate = await reviewerSession.page.request.post('/api/v1/approvals/' + pending.id, {
      headers: await csrfHeader(reviewerSession.page),
      data: { decision: 'reject', comment: 'again' },
    })
    expect(duplicate.status()).toBe(409)
    await expect.poll(async () => {
      const current = await (await page.request.get('/api/v1/pipelines/' + run.id)).json()
      return current.jobs?.[0]?.status
    }, { timeout: 20_000 }).toBe('approval_rejected')
    await reviewerSession.page.reload()
    await expect(reviewerSession.page.getByRole('tab', { name: 'Approval' })).toBeVisible()
    await screenshot(reviewerSession.page, 'approval-rejected.png')
  } finally {
    worker.kill()
    await exited
    await log.close()
    await rm(state, { recursive: true, force: true })
    await reviewerSession.context.close()
  }
})
