import { expect, test } from '@playwright/test'
import { createProject, csrfHeader, preference, screenshot, signIn } from './support'

test.use({ viewport: { width: 1440, height: 900 } })

test('run a saved snapshot and cancel it', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { project, headers } = await createProject(page, 'engine')
  const saved = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, {
    headers,
    data: { source: 'version: 1\nstages: [test]\njobs:\n  test:\n    stage: test\n    image: alpine:3.22\n    steps: [{run: echo test}]\n' },
  })
  expect(saved.status()).toBe(201)
  await page.goto(`/pipelines?project=${project.id}`)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Resolve' }).click()
  await dialog.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Run #1')
  await expect(page.locator('.run-meta').getByText('Queued')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Re-run pipeline' })).toHaveCount(0)
  const original = new URL(page.url()).pathname
  expect((await page.request.post(`/api/v1${original}/rerun`, { data: {} })).status()).toBe(403)
  expect((await page.request.post(`/api/v1${original}/rerun`, { headers: await csrfHeader(page), data: {} })).status()).toBe(409)
  await preference(page, 'Dark')
  await preference(page, 'RU')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Запуск')
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.getByRole('button', { name: 'Отменить' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Отменить' }).click()
  await expect(page.locator('.run-meta').getByText('Отменён')).toBeVisible()
  const updated = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, {
    headers: await csrfHeader(page),
    data: { source: 'version: 1\nname: Changed configuration\nstages: [test]\njobs:\n  fresh:\n    stage: test\n    image: alpine:3.22\n    steps: [{run: echo fresh}]\n' },
  })
  expect(updated.status()).toBe(201)
  await expect(page.locator('.run-actions').getByRole('button', { name: 'Отменить' })).toBeDisabled()
  await page.getByRole('button', { name: 'Перезапустить пайплайн' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Перезапустить пайплайн' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('#2')
  await expect(page.locator('.run-meta')).toContainText('Повторный запуск')
  await expect(page.locator('.graph-select')).toHaveText(/test/)
  expect(new URL(page.url()).pathname).not.toBe(original)
})

test('shows resolved values from the execution snapshot', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { project, headers } = await createProject(page, 'run-inputs')
  const source = `version: 3
inputs:
  build:
    type: string
    default: preview
  publish:
    type: boolean
    default: false
jobs:
  verify:
    image: alpine:3.22
    steps: [{run: echo verified}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  const launch = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, {
    headers,
    data: { inputs: { build: 'candidate', publish: true } },
  })
  expect(launch.status()).toBe(201)
  const run = await launch.json()
  await page.goto(`/pipelines/${run.id}`)
  await page.getByText('Run inputs', { exact: true }).click()
  const inputs = page.locator('.run-inputs')
  await expect(inputs.getByText('"candidate"', { exact: true })).toBeVisible()
  await expect(inputs.getByText('true', { exact: true })).toBeVisible()
  await expect(inputs.getByText('"preview"', { exact: true })).toHaveCount(0)
  await screenshot(page, 'run-inputs-light.png')
  await preference(page, 'Dark')
  await page.setViewportSize({ width: 390, height: 844 })
  await screenshot(page, 'run-inputs-dark-mobile.png')
})

test('searches and changes multi-choice inputs by keyboard in the launch dialog', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { project, headers } = await createProject(page, 'release-options')
  const source = `version: 3
inputs:
  checks:
    type: multi_choice
    options: [unit, integration, accessibility]
    default: [unit]
jobs:
  verify:
    image: alpine:3.22
    steps: [{run: echo verified}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/v1/organizations', async route => {
    await gate
    await route.continue()
  }, { times: 1 })
  const open = page.getByRole('button', { name: 'Run', exact: true })
  try {
    await page.goto(`/pipelines?project=${project.id}`)
    await expect(page.locator(".pipeline-list-page")).toHaveAttribute("aria-busy", "false")
    await expect(open).toBeDisabled()
  } finally {
    release()
  }
  await open.click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Resolve' }).click()
  const field = dialog.getByRole('combobox', { name: 'checks' })
  await field.fill('integ')
  const option = page.getByRole('option', { name: 'integration' })
  await expect(option).toBeVisible()
  await expect(page.getByRole('option', { name: 'accessibility' })).toHaveCount(0)
  await screenshot(page, 'multiselect.png')
  await field.press('ArrowDown')
  await field.press('Enter')
  await expect(dialog.locator('.multi-select-values')).toContainText('integration')
  await field.press('Escape')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Run #1')
  await expect(page.locator('.toast')).toContainText('Pipeline was created')
  await screenshot(page, 'toast.png')
  await page.getByText('Run inputs', { exact: true }).click()
  await expect(page.locator('.run-inputs')).toContainText('integration')
  await expect(page.locator('.run-inputs')).toContainText('unit')
})

test('filtered matrix play confirms only visible manual jobs', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await signIn(page)
  const { project, headers } = await createProject(page, 'matrix')
  const source = `version: 3
jobs:
  deploy:
    image: alpine:3.22
    group: stands
    manual: {blocking: false}
    matrix: {stand: [test-01, test-02, test-03, lab]}
    steps: [{run: 'echo "$STAND"'}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  const launch = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
  expect(launch.status()).toBe(201)
  const run = await launch.json()
  await page.goto(`/pipelines/${run.id}`)
  const graph = page.locator('.pipeline-graph')
  await graph.getByRole('button', { name: 'Expand stands' }).press('Space')
  await expect(graph.locator('.graph-member')).toHaveCount(4)
  await screenshot(page, 'matrix-light.png')
  await preference(page, 'Dark')
  await preference(page, 'RU')
  for (const [width, height] of [[1920,1080],[1440,900],[1280,720],[1024,768],[768,900],[390,844]]) {
    await page.setViewportSize({ width, height })
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await expect.poll(() => graph.locator('.graph-group-members').evaluate(el => el.scrollHeight <= el.clientHeight)).toBe(true)
  }
  await screenshot(page, 'matrix-dark-mobile.png')
  await page.setViewportSize({ width: 1440, height: 900 })
  await graph.locator('input').fill('test-')
  await expect(graph.locator('.graph-member')).toHaveCount(4)
  await expect(graph.locator('.graph-member[data-dimmed="true"]')).toHaveCount(1)
  await expect(graph.locator('.graph-member[data-dimmed="true"]')).toContainText('lab')
  await graph.locator('.graph-group-head .graph-play').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('3')
  await expect(dialog.locator('li strong')).toHaveText(['deploy-test-01', 'deploy-test-02', 'deploy-test-03'])
  await screenshot(page, 'matrix-confirm.png')
  await dialog.getByRole('button', { name: 'Запуск ручных задач' }).click()
  await expect(dialog).toBeHidden()
  await graph.locator('input').fill('')
  await expect(graph.locator('.graph-member[data-status="queued"]')).toHaveCount(3)
  await expect(graph.locator('.graph-member[data-status="manual"]')).toContainText('lab')
  await expect(page.locator('.play-report li')).toHaveCount(3)
  await page.locator('.play-report summary').click()
  await screenshot(page, 'matrix-result.png')
})

for (const size of [1, 10, 50, 128, 160]) {
  test(`graph with ${size} jobs can find its last member`, async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
    await signIn(page)
    const { project, headers } = await createProject(page, `size-${size}`)
    const stands = Array.from({ length: size }, (_, i) => `lab-${String(i).padStart(3, '0')}`)
    const job = (name: string, values: string[]) => `
  ${name}:
    image: alpine:3.22
    group: targets
    manual: {blocking: false}
    matrix: {stand: [${values.join(', ')}]}
    steps: [{run: 'echo "$STAND"'}]`
    const source = 'version: 3\njobs:' + job('publish', stands.slice(0, 128))
      + (size > 128 ? job('additional', stands.slice(128)) : '')
    expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
    const launch = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
    expect(launch.status()).toBe(201)
    const run = await launch.json()
    const started = Date.now()
    await page.goto(`/pipelines/${run.id}`)
    const graph = page.locator('.pipeline-graph')
    await expect(graph.locator('.graph-job')).toHaveCount(1)
    const ready = Date.now()
    if (size > 1) {
      await graph.locator('.graph-disclose').click()
      await expect(graph.locator('.graph-member')).toHaveCount(size)
      await graph.locator('.graph-member .graph-select').last().click()
    }
    const expanded = Date.now()
    await graph.locator('input').fill(stands[size - 1])
    await expect(graph.locator('.graph-job')).toContainText(stands[size - 1])
    if (size > 1) {
      await expect(graph.locator('.graph-member')).toHaveCount(size)
      await expect(graph.locator('.graph-member[data-dimmed="true"]')).toHaveCount(size - 1)
      await expect(graph.locator('.graph-member').filter({ hasText: stands[size - 1] })).not.toHaveAttribute('data-dimmed', 'true')
    }
    const filtered = Date.now()
    const heap = await page.evaluate(() => (performance as Performance & { memory?: { usedJSHeapSize: number } }).memory?.usedJSHeapSize)
    console.log(JSON.stringify({ size, navigationMs: ready - started, expandSelectMs: expanded - ready, searchMs: filtered - expanded, heap }))
  })
}

test('workspace history and project resources retain explicit context', async ({ page }) => {
  test.setTimeout(120_000)
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await signIn(page)
  const headers = await csrfHeader(page)
  const response = await page.request.post('/api/v1/organizations', {headers, data: {name: 'Atlas ' + Date.now()}})
  const org = await response.json()
  await page.reload()
  await page.goto('/pipelines')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Runs')
  const add = async (name: string) => {
    const result = await page.request.post(`/api/v1/organizations/${org.id}/projects`, { headers: await csrfHeader(page), data: { name } })
    expect(result.status()).toBe(201)
    return result.json()
  }
  const launch = async (id: string) => {
    const source = 'version: 1\nname: Verify\nstages: [test]\njobs:\n  test:\n    stage: test\n    image: alpine:3.22\n    steps: [{run: echo test}]\n'
    expect((await page.request.post(`/api/v1/projects/${id}/pipeline`, {headers:await csrfHeader(page),data:{source}})).status()).toBe(201)
    expect((await page.request.post(`/api/v1/projects/${id}/pipelines`, {headers:await csrfHeader(page),data:{}})).status()).toBe(201)
  }
  const stamp = Date.now()
  const first = await add('Atlas API ' + stamp)
  await launch(first.id)
  await page.reload()
  const selector = page.locator('#run-project')
  await expect(selector).toContainText('All projects')
  const second = await add('Atlas web ' + stamp)
  await launch(second.id)
  for (let i=2;i<10;i++) await add('Service ' + i)
  await page.reload()
  await selector.click()
  await expect(page.getByRole('option', { name: first.name })).toHaveCount(1)
  await expect(page.getByRole('option', { name: second.name })).toHaveCount(1)
  await page.keyboard.press('Escape')
  const username = 'reader' + Date.now()
  const adminHeaders = await csrfHeader(page)
  const account = await page.request.post('/api/v1/users',{headers:adminHeaders,data:{
    username,display_name:'Atlas reader',email: username+'@example.com',platform_role:'member',
  }})
  expect(account.status()).toBe(201)
  for (const [path,role] of [['organizations/'+org.id,'member'],['projects/'+first.id,'read']]) {
    expect((await page.request.post('/api/v1/'+path+'/members',{headers:adminHeaders,data:{username,role}})).status()).toBe(204)
  }
  const reader = await page.context().browser()!.newPage({baseURL:page.url().split('/pipelines')[0]})
  try {
    await reader.request.get('/api/v1/auth/csrf')
    const {temporary_password:password} = await account.json()
    expect((await reader.request.post('/api/v1/auth/login',{headers:await csrfHeader(reader),data:{username,password}})).status()).toBe(200)
    expect((await reader.request.post('/api/v1/auth/password',{headers:await csrfHeader(reader),data:{current_password:password,new_password:crypto.randomUUID()}})).status()).toBe(200)
    await reader.goto('/pipelines')
    await expect(reader.locator('.pipeline-history tbody tr')).toHaveCount(1)
    await expect(reader.locator('.pipeline-history')).toContainText(first.name)
    await expect(reader.locator('body')).not.toContainText(second.name)
    const forbidden = await reader.request.get('/api/v1/organizations/'+org.id+'/pipelines?project='+second.id)
    expect((await forbidden.json()).items).toEqual([])
    await reader.goto('/environments?project='+second.id)
    await expect(reader.getByRole('alert')).toBeVisible()
    await expect(reader.locator('.resource-empty')).toHaveCount(0)
  } finally {
    await reader.close()
  }
  await expect(page.locator('.pipeline-history')).toContainText(first.name)
  await expect(page.locator('.pipeline-history')).toContainText(second.name)
  await expect(page.locator('.sidebar-hierarchy [aria-current=page]')).toHaveCount(1)
  await screenshot(page,'global-runs.png')
  await page.locator('.log-filter input').fill(first.name)
  await expect(page.locator('.pipeline-history')).toContainText(first.name)
  await expect(page.locator('.pipeline-history')).not.toContainText(second.name)
  await page.reload()
  await expect(page.locator('.pipeline-history')).toContainText(first.name)
  await page.locator('.pipeline-history a').first().click()
  await expect(page.locator('.graph-select').first()).toBeVisible()
  await page.locator(`main a[href*="q=${first.name.replaceAll(' ', '+')}"]`).first().click()
  await expect(page.locator('.log-filter input')).toHaveValue(first.name)
  await page.locator('.log-filter input').clear()
  await expect(page.locator('.pipeline-history')).toContainText(first.name)
  await expect(page.locator('.pipeline-history')).toContainText(second.name)
  await selector.click()
  await page.getByRole('option', { name: first.name }).click()
  const switcher = page.locator('.project-switcher-trigger')
  await expect(switcher).toContainText(first.name)
  await expect(switcher).toHaveAttribute('title', new RegExp(first.name))
  const fits = await switcher.evaluate(button => {
    const sidebar = button.closest('.sidebar')?.getBoundingClientRect()
    return !!sidebar && button.getBoundingClientRect().right <= sidebar.right
  })
  expect(fits).toBe(true)
  await expect(page.locator('.pipeline-history tbody tr')).toHaveCount(1)
  await expect(page.locator('.sidebar-hierarchy a[href="/pipelines"]')).toHaveCount(0)
  await screenshot(page,'project-runs.png')
  await page.locator('.project-switcher-trigger').click()
  await page.getByRole('option', { name: new RegExp(second.name) }).click()
  await expect(page.locator('.pipeline-history')).toContainText(second.name)
  await expect(page.locator('.pipeline-history')).not.toContainText(first.name)
  await page.locator('.sidebar-hierarchy a[href*="environments"]').click()
  await expect(page.locator('.resource-empty')).toBeVisible()
  await screenshot(page,'environments-empty.png')
  await page.getByRole('button',{name:'Create environment'}).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name',{exact:true}).fill('production')
  await dialog.getByRole('combobox', { name: 'Type' }).click()
  await page.getByRole('option', { name: 'production', exact: true }).click()
  await expect(dialog.getByRole('checkbox', { name: 'Protected' })).not.toBeChecked()
  await dialog.getByRole('checkbox', { name: 'Protected' }).check()
  await screenshot(page,'environment-drawer.png')
  await dialog.getByRole('button',{name:'Create environment'}).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('cell',{name:'Yes'})).toBeVisible()
  await page.getByRole('button',{name:'Edit',exact:true}).click()
  await dialog.getByLabel('Description').fill('Deployment target')
  await dialog.getByRole('button',{name:'Save'}).click()
  await expect(dialog).toBeHidden()
  await page.request.post('/api/v1/projects/'+second.id+'/environments',{headers:await csrfHeader(page),data:{name:'staging',kind:'staging',network_profile:'standard'}})
  await page.reload()
  await expect(page.getByRole('button',{name:'staging'})).toBeVisible()
  await screenshot(page,'environments-list.png')
  await page.getByRole('button',{name:'staging'}).click()
  await expect(page.getByText('No deployments yet')).toBeVisible()
  await preference(page,'Dark')
  await preference(page,'RU')
  await screenshot(page,'environment-dark.png')
  for (const [width,height] of [[1920,1080],[1440,900],[1280,720],[1024,768],[768,900],[390,844]]) {
    await page.setViewportSize({width,height})
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
    if (width===390) await screenshot(page,'mobile.png')
  }
})
