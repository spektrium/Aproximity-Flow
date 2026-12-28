import { expect, test } from '@playwright/test'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, open, rm } from 'node:fs/promises'
import { createServer, request, type ServerResponse } from 'node:http'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { createProject, screenshot, signIn } from './support'

const runner = process.env.AFLOW_E2E_RUNNER
const ansibleImage = process.env.AFLOW_E2E_ANSIBLE_IMAGE
const shell = `    steps:
      - run: |
          echo FLOW_LIVE_FIRST
          printf 'FLOW_PARTIAL'
          sleep 5
          echo _LINE
          echo FLOW_LIVE_MISSED
          sleep 14
          echo FLOW_LIVE_LAST
`
const matrix = `    matrix: {stand: [east, west]}
    steps:
      - run: |
          echo "ONLY_$STAND"
          echo FLOW_LIVE_FIRST
          sleep 9
          echo FLOW_LIVE_MISSED
          sleep 14
          echo FLOW_LIVE_LAST
`
const ansible = `    steps:
      - run: |
          cat > site.yml <<'PLAYBOOK'
          - hosts: localhost
            connection: local
            gather_facts: false
            tasks:
              - debug: {msg: FLOW_LIVE_FIRST}
              - pause: {seconds: 9}
              - debug: {msg: FLOW_LIVE_MISSED}
              - pause: {seconds: 14}
              - debug: {msg: FLOW_LIVE_LAST}
          PLAYBOOK
      - uses: ansible.playbook@1
        with:
          playbook: site.yml
`

// Allow the real upstream SSE response to reach Chromium, then drop its TCP
// connection on demand without interrupting the runner or the REST API.
async function interruptibleProxy(baseURL: string) {
  const streams = new Set<ServerResponse>()
  let disconnected = false
  const proxy = createServer((incoming, outgoing) => {
    const target = new URL(incoming.url!, baseURL)
    const sse = target.pathname.endsWith('/logs/stream')
    if (sse && disconnected) {
      outgoing.writeHead(503).end()
      return
    }
    const upstream = request(target, { method: incoming.method, headers: { ...incoming.headers, host: target.host } }, response => {
      outgoing.writeHead(response.statusCode!, response.headers)
      outgoing.flushHeaders()
      response.pipe(outgoing)
    })
    if (sse) streams.add(outgoing)
    outgoing.on('close', () => {
      upstream.destroy()
      streams.delete(outgoing)
    })
    upstream.on('error', () => outgoing.destroy())
    incoming.pipe(upstream)
  }).listen(0, '127.0.0.1')
  await once(proxy, 'listening')
  const address = proxy.address()
  if (!address || typeof address === 'string') throw new Error('test proxy did not bind')
  return {
    url: `http://127.0.0.1:${address.port}`,
    disconnect() {
      disconnected = true
      for (const stream of streams) stream.destroy()
    },
    reconnect() { disconnected = false },
    close() {
      proxy.close()
      proxy.closeAllConnections()
    },
  }
}

for (const fixture of [
  { name: 'shell', image: 'alpine:3.22', steps: shell },
  { name: 'matrix', image: 'alpine:3.22', steps: matrix },
  { name: 'ansible', image: ansibleImage, steps: ansible },
]) {
  test(`streams real ${fixture.name} output and catches up after an SSE disconnect`, async ({ page, baseURL }, info) => {
    test.skip(!runner || !fixture.image, 'Set AFLOW_E2E_RUNNER and, for Ansible, AFLOW_E2E_ANSIBLE_IMAGE.')
    test.setTimeout(90_000)
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.addInitScript(() => {
      localStorage.setItem('aflow.locale', 'en')
      localStorage.setItem('aflow.theme', 'dark')
    })
    await signIn(page)
    const { organization, project, headers } = await createProject(page, `live-${fixture.name}`)
    const tag = `live-${project.id}`
    const state = await mkdtemp(join(tmpdir(), 'aflow-live-'))
    const runnerLog = await open(info.outputPath('live-runner.log'), 'w', 0o600)
    const binary = resolve(runner!)
    const proxy = await interruptibleProxy(baseURL!)
    const workers: { child: ReturnType<typeof spawn>, exited: Promise<unknown> }[] = []
    const parallel = fixture.name === 'matrix'
    try {
      for (let index = 0; index < (parallel ? 2 : 1); index++) {
        const config = join(state, 'runner-' + index + '.json')
        const registration = await page.request.post(`/api/v1/organizations/${organization.id}/runners`, {
          headers, data: { name: `Live ${fixture.name} ${index}`, tags: [tag], concurrency: 1 },
        })
        expect(registration.status()).toBe(201)
        const enrollment = await registration.json()
        execFileSync(binary, ['enroll', '--server', baseURL!, '--allow-insecure-http', '--token-stdin', '--config', config], {
          input: enrollment.enrollment_token + '\n',
        })
        const child = spawn(binary, ['run', '--config', config], { stdio: ['ignore', runnerLog.fd, runnerLog.fd] })
        workers.push({ child, exited: once(child, 'exit') })
      }
      const prefix = `/api/v1/projects/${project.id}`
      const source = `version: 3
name: Live ${fixture.name} output
jobs:
  execute:
    image: ${fixture.image}
    timeout: 60
    runner:
      tags: [${tag}]
${fixture.steps}`
      const saved = await page.request.post(`${prefix}/pipeline`, { headers, data: { source } })
      expect(saved.status(), await saved.text()).toBe(201)
      const created = await page.request.post(`${prefix}/pipelines`, { headers, data: {} })
      expect(created.status()).toBe(201)
      const run = await created.json()
      const job = run.jobs[0]
      if (parallel) {
        expect(run.jobs.map((item: { name: string }) => item.name)).toEqual(['execute-east', 'execute-west'])
      }
      await page.goto(`${proxy.url}/pipelines/${run.id}?job=${job.id}`)
      const screen = page.locator('.log-screen')
      const browserLine = (line: string) => screen.locator('.log-line').filter({ hasText: line })
      const jobPath = `/api/v1/jobs/${job.id}`
      const jobState = async () => (await page.request.get(jobPath)).json()
      await expect(browserLine('FLOW_LIVE_FIRST')).toHaveCount(1, { timeout: 40_000 })
      await expect(page.locator('.inspector-heading')).toContainText('Running')
      await expect(page.locator('.attempt-control .app-select')).toHaveText('#1 · Running')
      expect((await jobState()).status).toBe('running')
      await expect(browserLine('FLOW_LIVE_LAST')).toHaveCount(0)
      if (fixture.name === 'shell') {
        await expect(browserLine('FLOW_PARTIAL')).toHaveCount(1)
      }
      await expect(page.locator('.log-connection')).toHaveAttribute('data-state', 'live')
      await page.getByRole('button', { name: 'Server receipt times' }).click()
      await expect(screen.locator('time[datetime]').first()).toBeVisible()
      await screenshot(page, `${fixture.name}-running-job-logs.png`)

      proxy.disconnect()
      await expect(page.locator('.log-connection')).toHaveAttribute('data-state', 'reconnect')
      const attempt = (await jobState()).attempts[0].id
      const logPath = `/api/v1/attempts/${attempt}/logs`
      const history = async () => {
        const response = await page.request.get(logPath)
        expect(response.status()).toBe(200)
        return (await response.json()).chunks.map((chunk: { text: string }) => chunk.text).join('') as string
      }
      await expect.poll(history, { timeout: 30_000 }).toContain('FLOW_LIVE_MISSED')
      await expect(browserLine('FLOW_LIVE_MISSED')).toHaveCount(0)
      expect((await jobState()).status).toBe('running')

      if (parallel) {
        const sibling = '/api/v1/jobs/' + run.jobs[1].id
        await expect.poll(async () => (await (await page.request.get(sibling)).json()).status).toBe('running')
        expect((await jobState()).status).toBe('running')
        await expect(browserLine('ONLY_east')).toHaveCount(1)
        await expect(browserLine('ONLY_west')).toHaveCount(0)
      }
      const reconnect = page.waitForRequest(request => request.url().includes(`${logPath}/stream`))
      proxy.reconnect()
      await reconnect
      await expect(browserLine('FLOW_LIVE_MISSED')).toHaveCount(1)
      expect((await jobState()).status).toBe('running')
      if (fixture.name === 'shell') {
        await expect(browserLine('FLOW_PARTIAL_LINE')).toHaveCount(1)
      }
      await expect(browserLine('FLOW_LIVE_LAST')).toHaveCount(1, { timeout: 25_000 })
      await expect(page.locator('.inspector-heading')).toContainText('Succeeded')
      await expect(page.locator('.attempt-control .app-select')).toHaveText('#1 · Succeeded')
      const complete = await history()
      for (const token of ['FLOW_LIVE_FIRST', 'FLOW_LIVE_MISSED', 'FLOW_LIVE_LAST']) {
        expect(complete.split(token)).toHaveLength(2)
      }
      if (parallel) {
        await expect(browserLine('ONLY_west')).toHaveCount(0)
        await page.goto(`${proxy.url}/pipelines/${run.id}?job=${run.jobs[1].id}`)
        await expect(browserLine('ONLY_west')).toHaveCount(1)
        await expect(browserLine('ONLY_east')).toHaveCount(0)
        await expect(browserLine('FLOW_LIVE_LAST')).toHaveCount(1, { timeout: 25_000 })
        await expect(page.locator('.inspector-heading')).toContainText('Succeeded')
      }
      await screenshot(page, `${fixture.name}-completed-job-logs.png`)
    } finally {
      proxy.close()
      for (const { child } of workers) child.kill()
      await Promise.all(workers.map(worker => worker.exited))
      await runnerLog.close()
      await rm(state, { recursive: true, force: true })
    }
  })
}

test('matrix deployment history, held lock and pending approval use the selected environment', async ({page,baseURL},info) => {
  test.skip(!runner, 'Set AFLOW_E2E_RUNNER')
  test.setTimeout(120_000)
  await page.setViewportSize({width:1440,height:900})
  await page.addInitScript(() => localStorage.setItem('aflow.locale','en'))
  await signIn(page)
  const {organization,project,headers} = await createProject(page,'delivery')
  const prefix = '/api/v1/projects/' + project.id
  const ids: Record<string,string> = {}
  for (const name of ['stage','review']) {
    const created = await page.request.post(prefix+'/environments',{headers,data:{
      name, kind:'staging',network_profile:'standard',approval_policy:{required_count:name==='stage'?0:1},
    }})
    expect(created.status()).toBe(201)
    ids[name] = (await created.json()).environment.id
  }
  const tag = 'delivery-'+project.id
  const source = `version: 3
name: Release
jobs:
  deploy:
    image: alpine:3.22
    runner:
      tags: [${tag}]
    matrix: {stand: [review, stage]}
    environment: "\${{ matrix.stand }}"
    concurrency: "deploy-\${{ matrix.stand }}"
    steps: [{run: sleep 12}]
`
  const saved = await page.request.post(prefix+'/pipeline',{headers,data:{source}})
  expect(saved.status(),await saved.text()).toBe(201)
  const created = await page.request.post(prefix+'/pipelines',{headers,data:{}})
  expect(created.status(),await created.text()).toBe(201)
  const run = await created.json()
  const registration = await page.request.post('/api/v1/organizations/'+organization.id+'/runners',{headers,data:{name:'Delivery',tags:[tag],concurrency:1}})
  expect(registration.status()).toBe(201)
  const state = await mkdtemp(join(tmpdir(),'aflow-deploy-'))
  const config = join(state,'runner.json')
  const log = await open(info.outputPath('runner.log'),'w',0o600)
  const binary = resolve(runner!)
  execFileSync(binary,['enroll','--server',baseURL!,'--allow-insecure-http','--token-stdin','--config',config],{input:(await registration.json()).enrollment_token+'\n'})
  const worker = spawn(binary,['run','--config',config],{stdio:['ignore',log.fd,log.fd]})
  const exited = once(worker,'exit')
  try {
    const rows = async (path:string) => (await (await page.request.get(path)).json()).items
    const url = '/environments?project='+project.id+'&environment='
    await expect.poll(async () => (await rows(prefix+'/locks')).length,{timeout:40000}).toBeGreaterThan(0)
    await page.goto(url+'stage')
    await expect(page.getByRole('heading',{name:'Resource locks'})).toBeVisible()
    await screenshot(page,'deployment-lock.png')
    await expect.poll(async () => (await rows('/api/v1/environments/'+ids.stage+'/deployments'))[0]?.result,{timeout:50000}).toBe('succeeded')
    await expect.poll(async () => (await rows(prefix+'/approvals'))[0]?.status,{timeout:20000}).toBe('pending')
    await page.reload()
    await expect(page.locator('.deployment-history')).toContainText('Last successful')
    await screenshot(page,'environment-details.png')
    await page.getByRole('button',{name:'review',exact:true}).click()
    await expect(page.getByRole('heading',{name:/Approvals/})).toBeVisible()
    await expect(page.getByLabel('Comment')).toBeVisible()
    await screenshot(page,'environment-approval.png')
    await page.getByRole('button',{name:'stage',exact:true}).click()
    await expect(page.getByLabel('Comment')).toHaveCount(0)
    await page.locator('.deployment-history a').first().click()
    await expect(page).toHaveURL(new RegExp('/pipelines/'+run.id+'\\?job='))
  } finally {
    worker.kill()
    await exited
    await log.close()
    await rm(state,{recursive:true,force:true})
  }
})
