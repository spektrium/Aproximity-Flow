import { expect, test } from '@playwright/test'
import { createProject, csrfHeader, preference, screenshot, signIn } from './support'

const source = `version: 1
name: Release to production
stages: [build, test, package, deploy]
defaults:
  image: alpine:3.22
jobs:
  build:
    stage: build
    steps: [{run: echo build}]
  integration-tests:
    stage: test
    needs: [build]
    steps: [{run: echo integration}]
  docker-build:
    stage: package
    needs: [integration-tests]
    steps: [{run: echo package}]
  deploy-staging:
    stage: deploy
    needs: [docker-build]
    when: manual
    steps: [{run: echo staging}]
`

test('matches the production layout across themes, locales and widths', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
    localStorage.setItem('aflow.sidebar', 'open')
  })
  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error' && !message.location().url.endsWith('/api/v1/auth/me')) errors.push(message.text())
  })
  await signIn(page)
  const { project, headers } = await createProject(page, 'release')
  const saved = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })
  expect(saved.status()).toBe(201)
  const created = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
  expect(created.status()).toBe(201)
  const run = await created.json()

  await page.reload()
  await expect(page.getByRole('heading', { name: 'Recent runs' })).toBeVisible()
  const recent = page.locator('.dashboard-runs').getByRole('link').filter({ hasText: project.name })
  await expect(recent).toContainText('Queued')
  await expect(recent).toHaveAttribute('href', `/pipelines/${run.id}?project=${project.id}`)
  await page.getByRole('link', { name: 'New project' }).click()
  await expect(page).toHaveURL(/\/projects\/new/)
  await expect(page.getByRole('heading', { name: 'New project' })).toBeVisible()
  await page.keyboard.press('Control+k')
  const search = page.getByRole('searchbox', { name: 'Search projects, runs, commits, definitions and pages' })
  await expect(search).toBeFocused()
  await search.fill(project.name)
  await expect(page.getByRole('dialog').getByRole('link', { name: project.name, exact: true })).toBeVisible()
  await search.press('Enter')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(project.name)

  await page.goto(`/pipelines/${run.id}`)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Release to production')
  await expect(page.locator('.graph-edges > path')).toHaveCount(3)
  await page.getByRole('button', { name: 'Stages', exact: true }).click()
  await expect(page.locator('.graph-edges')).toHaveCount(0)
  await page.getByRole('button', { name: 'DAG', exact: true }).click()
  await expect(page.locator('.graph-edges > path')).toHaveCount(3)
  await page.getByRole('tab', { name: 'Jobs' }).click()
  await page.getByRole('searchbox', { name: 'Search jobs' }).fill('integration')
  await expect(page.locator('.pipeline-job-row')).toHaveCount(1)
  await page.getByRole('searchbox', { name: 'Search jobs' }).clear()
  const splitter = page.getByRole('separator', { name: 'Resize job panels' })
  const width = (await page.locator('#pipeline-jobs').boundingBox())!.width
  await splitter.focus()
  await page.keyboard.press('ArrowRight')
  await expect.poll(async () => (await page.locator('#pipeline-jobs').boundingBox())!.width).toBeGreaterThan(width)
  await page.getByRole('tab', { name: 'Overview' }).click()
  await page.getByRole('button', { name: 'Collapse sidebar' }).click()
  await expect(page.locator('.product-shell')).toHaveAttribute('data-sidebar', 'collapsed')
  await page.getByRole('button', { name: 'Expand sidebar' }).click()
  const job = page.locator('.graph-select').filter({ hasText: 'deploy-staging' })
  await job.focus()
  await page.keyboard.press('Enter')
  await expect(job).toHaveAttribute('aria-pressed', 'true')
  await expect(page).toHaveURL(/[?&]job=/)
  await expect(page.locator('.graph-edges > path[data-selected="true"]')).toHaveCount(1)
  await page.reload()
  await expect(job).toHaveAttribute('aria-pressed', 'true')
  const overview = page.getByRole('tab', { name: 'Overview' })
  await overview.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('tab', { name: 'Jobs' })).toHaveAttribute('data-state', 'active')
  await expect(page.getByRole('tabpanel', { name: 'Jobs' })).toContainText('deploy-staging')
  await overview.click()
  for (const [theme, language] of [['Light', 'EN'], ['Dark', 'RU']]) {
    await preference(page, theme!)
    await preference(page, language!)
    for (const width of [1920, 1440, 1366, 390]) {
      await page.setViewportSize({ width, height: 900 })
      const overflow = await page.locator('#content').evaluate(element => element.scrollWidth - element.clientWidth)
      expect(overflow).toBeLessThanOrEqual(1)
      await expect(page.locator('.run-workspace')).toBeVisible()
    }
  }
  await expect(page.locator('html')).toHaveAttribute('lang', 'ru')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.getByRole('button', { name: 'Пространство' }).click()
  await expect(page.getByRole('navigation', { name: 'Пространство' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('navigation', { name: 'Пространство' })).not.toBeVisible()
  expect(errors).toEqual([])
})

test('manages variables and protected secrets through the drawer', async ({ page, context }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await signIn(page)
  const { project } = await createProject(page, 'variable-settings')
  const endpoint = `/api/v1/projects/${project.id}/variables`
  const settings = `/projects/${project.id}/settings`
  await page.goto(settings + '?tab=variables')
  await expect(page).toHaveURL(`/projects/${project.id}/pipelines/variables`)
  const navigation = page.locator('.sidebar-hierarchy')
  await expect(navigation.getByRole('button', { name: 'Configuration' })).toHaveAttribute('aria-expanded', 'true')
  await expect(navigation.getByRole('link', { name: 'Variables' })).toHaveAttribute('aria-current', 'page')
  const add = page.getByRole('button', { name: 'Add variable' })
  await expect(page.getByText('No variables in this project.')).toBeVisible()
  await add.click()
  const drawer = page.getByRole('dialog')
  await drawer.getByLabel('Name', { exact: true }).fill('DEPLOY_CONFIG')
  const editor = drawer.getByLabel('Value', { exact: true })
  await editor.fill('unfinished')
  await page.keyboard.press('Escape')
  await expect(drawer.getByRole('button', { name: 'Keep editing' })).toBeFocused()
  await drawer.getByRole('button', { name: 'Keep editing' }).click()
  await expect(editor).toBeFocused()
  await drawer.getByLabel('Description').fill('Example deployment configuration')
  // DOM textareas expose LF, while the application's stored value preserves pasted CRLF.
  const multiline = '  team: platform\r\nregion: example\n'
  await editor.clear()
  await editor.evaluate((input, text) => {
    const data = new DataTransfer()
    data.setData('text/plain', text)
    input.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  }, multiline)
  await expect(drawer.getByText(/Lines: 3/)).toBeVisible()
  await drawer.getByRole('button', { name: 'Save' }).click()
  await expect(drawer).toBeHidden()
  await expect(add).toBeFocused()
  const list = await page.request.get(endpoint)
  expect((await list.json()).items[0].value).toBe(multiline)
  await page.getByRole('button', { name: 'View value of DEPLOY_CONFIG' }).click()
  await expect(drawer.locator('pre').evaluate(element => element.textContent)).resolves.toBe(multiline)
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()

  const long = await page.request.post(endpoint, {
    headers: await csrfHeader(page),
    data: { name: 'LONG_CONFIG', value: 'sample-'.repeat(500), description: 'Long value fixture', protected: false },
  })
  expect(long.status()).toBe(201)
  await page.reload()
  const rows = page.getByRole('rowgroup').last().getByRole('row')
  await expect(rows).toHaveCount(2)
  const first = (await rows.nth(0).boundingBox())!
  const second = (await rows.nth(1).boundingBox())!
  expect(first.height).toBe(second.height)
  const search = page.getByRole('searchbox', { name: 'Search name or description' })
  await search.fill('deployment')
  await expect(rows).toHaveCount(1)
  await search.fill('no matching variable')
  await expect(page.getByText('No matching entries.')).toBeVisible()
  await search.clear()
  await search.blur()
  await screenshot(page, 'variables-after-light-en-1440.png')
  const baseline = process.env.AFLOW_E2E_POLISH_BASELINE
  if (baseline) {
    const baselineContext = await context.browser()!.newContext({
      storageState: await context.storageState(),
      viewport: page.viewportSize() ?? undefined,
    })
    const before = await baselineContext.newPage()
    await before.addInitScript(() => {
      localStorage.setItem('aflow.locale', 'en')
      localStorage.setItem('aflow.theme', 'light')
    })
    await before.goto(baseline + settings)
    await before.getByRole('tab', { name: 'Variables' }).click()
    await expect(before.getByRole('rowgroup').last().getByRole('row')).toHaveCount(2)
    await before.screenshot({ path: test.info().outputPath('variables-before-light-en-1440.png'), animations: 'disabled' })
    await baselineContext.close()
  }

  await navigation.getByRole('link', { name: 'Secrets' }).click()
  await expect(page).toHaveURL(`/projects/${project.id}/pipelines/secrets`)
  await page.getByRole('button', { name: 'Add secret' }).click()
  await drawer.getByLabel('Name', { exact: true }).fill('DEPLOY_TOKEN')
  await drawer.getByLabel('Value', { exact: true }).fill('example-initial-token')
  await drawer.getByRole('button', { name: 'Save' }).click()
  await expect(drawer).toBeHidden()
  await page.getByRole('button', { name: 'Edit DEPLOY_TOKEN' }).click()
  await expect(drawer.getByLabel('Value', { exact: true })).toHaveCount(0)
  await drawer.getByLabel('Description').fill('Test deployment token')
  await drawer.getByRole('button', { name: 'Save' }).click()
  await expect(drawer).toBeHidden()
  await page.getByRole('button', { name: 'Replace value of DEPLOY_TOKEN' }).click()
  await expect(drawer.getByLabel('Value', { exact: true })).toHaveValue('')
  await drawer.getByLabel('Value', { exact: true }).fill('example-replacement-token')
  await drawer.getByRole('button', { name: 'Save' }).click()
  await expect(drawer).toBeHidden()
  const secretList = await page.request.get(endpoint)
  const secret = (await secretList.json()).items.find((item: { name: string }) => item.name === 'DEPLOY_TOKEN')
  expect(secret).toMatchObject({ description: 'Test deployment token', has_value: true, protected: true })
  expect(secret).not.toHaveProperty('value')

  await page.getByRole('button', { name: 'Edit DEPLOY_TOKEN' }).click()
  for (const width of [1920, 1440, 1024, 768, 390]) {
    await page.setViewportSize({ width, height: 900 })
    await expect.poll(async () => {
      const bounds = (await drawer.boundingBox())!
      return [Math.round(bounds.width), Math.round(bounds.x + bounds.width)]
    }).toEqual([width === 390 ? width : 560, width])
    expect(await page.locator('#content').evaluate(element => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1)
  }
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await preference(page, 'Dark')
  await preference(page, 'RU')
  await page.getByRole('button', { name: 'Редактировать DEPLOY_TOKEN' }).click()
  await expect(drawer.getByRole('heading', { name: 'Редактировать секрет' })).toBeVisible()
  await screenshot(page, 'secret-drawer-after-dark-ru-390.png')
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await page.setViewportSize({ width: 1440, height: 900 })
  await screenshot(page, 'secrets-after-dark-ru-1440.png')
  const actions = page.getByRole('button', { name: 'Действия для DEPLOY_TOKEN' })
  await actions.focus()
  await page.keyboard.press('Enter')
  await page.getByRole('menuitem', { name: 'Удалить' }).click()
  await expect(drawer).toContainText('DEPLOY_TOKEN')
  await drawer.getByRole('button', { name: 'Удалить' }).click()
  await expect(page.getByText('В этом проекте нет секретов.')).toBeVisible()
})

test('keeps production pages within the viewport in English and Russian', async ({ page }) => {
  test.setTimeout(300_000)
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', localStorage.getItem('aflow.locale') ?? 'en')
    localStorage.setItem('aflow.theme', localStorage.getItem('aflow.theme') ?? 'light')
  })
  await signIn(page)
  const { organization, project } = await createProject(page, 'layout')
  const projectPath = `/projects/${project.id}`
  const paths = [
    '/', '/projects', '/organizations', `/organizations/${organization.id}`, '/profile',
    '/admin/users', '/admin/integrations', '/admin/integrations/new', '/projects/import',
    '/admin/distribution', '/system', '/runners', '/runners/new', '/configuration', '/modules',
    '/artifacts', '/pipelines', '/environments', '/project-storage', '/infrastructure/states',
    `/environments?project=${project.id}`, `/project-storage?project=${project.id}`,
    `/infrastructure/states?project=${project.id}`, `/pipelines?project=${project.id}#configurations`,
    `/pipelines?project=${project.id}`, `${projectPath}/settings`,
    `${projectPath}/pipelines/variables`, `${projectPath}/pipelines/secrets`,
  ]
  for (const [locale, theme] of [['en', 'light'], ['en', 'dark'], ['ru', 'light'], ['ru', 'dark']] as const) {
    await page.evaluate(([language, color]) => {
      localStorage.setItem('aflow.locale', language)
      localStorage.setItem('aflow.theme', color)
    }, [locale, theme])
    for (const path of paths) {
      await page.goto(path)
      await expect(page.locator('html')).toHaveAttribute('lang', locale)
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
      await expect(page.locator('#content h1'), `${path} -> ${page.url()}`).toBeVisible()
      await expect(page.locator('#content .skeleton'), `${path} stayed in a loading state`).toHaveCount(0)
      for (const [width,height] of [[1920,1080],[1440,900],[1280,720],[1024,768],[768,900],[390,844]]) {
        await page.setViewportSize({ width, height })
        await expect.poll(async () => page.evaluate(() => {
          const content = document.querySelector('#content')!
          return Math.max(document.documentElement.scrollWidth - innerWidth, content.scrollWidth - content.clientWidth)
        }), { message: `${path} at ${width}px, ${locale}/${theme}` }).toBeLessThanOrEqual(1)
      }
    }
  }
})

test('file secret policy is editable and values stay hidden', async ({ page }) => {
  await signIn(page)
  const { project, headers } = await createProject(page, 'file-secret-policy')
  const endpoint = `/api/v1/projects/${project.id}/variables`
  const createdEnvironment = await page.request.post(`/api/v1/projects/${project.id}/environments`, {
    headers, data: { name: 'laboratory', kind: 'testing' },
  })
  expect(createdEnvironment.status()).toBe(201)
  const { environment } = await createdEnvironment.json()
  await page.goto(`/projects/${project.id}/pipelines/secrets`)
  await page.getByRole('button', { name: 'Add secret' }).click()
  const drawer = page.getByRole('dialog')
  await drawer.getByLabel('Name', { exact: true }).fill('TF_VAR_lab_key')
  await drawer.getByRole('combobox', { name: 'Type', exact: true }).click()
  await page.getByRole('option', { name: 'File secret', exact: true }).click()
  await drawer.locator('#variable-editor-environments').click()
  await page.getByRole('option', { name: 'laboratory' }).click()
  await page.keyboard.press('Escape')
  await drawer.locator('#variable-editor-sources').click()
  await page.getByRole('option', { name: 'Manual launch' }).click()
  await page.getByRole('option', { name: 'Schedule' }).click()
  await page.keyboard.press('Escape')
  await expect(drawer.getByLabel('Only protected refs')).toBeChecked()
  await expect(drawer.getByLabel('Only protected runners')).toBeChecked()
  await drawer.getByLabel('Only protected refs').uncheck()
  await drawer.getByLabel('Only protected runners').uncheck()
  await expect(drawer.getByText('Use only with trusted code and runner operators.', { exact: false })).toBeVisible()
  await drawer.getByRole('combobox', { name: 'Input method' }).click()
  await page.getByRole('option', { name: 'Upload a local file' }).click()
  const upload = drawer.locator('#variable-editor-file')
  await upload.setInputFiles({ name: 'too-large.txt', mimeType: 'text/plain', buffer: Buffer.alloc(65537, 'x') })
  await expect(drawer.getByRole('alert')).toContainText('65')
  await upload.setInputFiles({ name: 'invalid.txt', mimeType: 'text/plain', buffer: Buffer.alloc(8, 0xff) })
  await expect(drawer.getByRole('alert')).toHaveText('Choose a UTF-8 text file without NUL bytes.')
  const fixture = 'fixture credential\r\nsecond fixture line\n'
  const choosing = page.waitForEvent('filechooser')
  await drawer.getByRole('button', { name: 'Choose file', exact: true }).click()
  await (await choosing).setFiles({ name: 'fixture.txt', mimeType: 'text/plain', buffer: Buffer.from(fixture) })
  await expect(drawer.getByRole('button', { name: 'Save' })).toBeEnabled()
  await expect(drawer.getByText('fixture.txt')).toBeVisible()
  await page.screenshot({ path: test.info().outputPath('file-secret-upload-light-en.png'), animations: 'disabled' })
  const saving = page.waitForRequest(request => request.method() === 'POST' && request.url().endsWith(endpoint))
  await drawer.getByRole('button', { name: 'Save' }).click()
  expect((await saving).postDataJSON().value).toBe(fixture)
  await expect(drawer).toBeHidden()
  const row = page.getByRole('row').filter({ hasText: 'TF_VAR_lab_key' })
  await expect(row.getByText('File secret')).toBeVisible()
  await expect(row.getByText('Verified runs', { exact: true }).filter({ visible: true })).toBeVisible()
  await expect(row).not.toContainText('fixture credential')
  await row.getByRole('button', { name: 'Edit TF_VAR_lab_key' }).click()
  await expect(drawer.getByRole('list', { name: 'Environment' })).toContainText('laboratory')
  await page.screenshot({ path: test.info().outputPath('file-secret-policy-light-en.png'), animations: 'disabled' })
  await drawer.getByLabel('Only protected refs').check()
  await drawer.getByRole('button', { name: 'Save' }).click()
  await expect(drawer).toBeHidden()
  const response = await page.request.get(endpoint, { headers })
  const item = (await response.json()).items[0]
  expect(item).toMatchObject({
    kind: 'secret', delivery: 'file', has_value: true,
    policy: { protected_refs_only: true, protected_runners_only: false, environments: [environment.id], sources: ['manual', 'schedule'] },
  })
  expect(item).not.toHaveProperty('value')

  await preference(page, 'Dark')
  await preference(page, 'RU')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Добавить секрет' }).click()
  await drawer.locator('#variable-editor-delivery').click()
  await page.getByRole('option', { name: 'Файловый секрет' }).click()
  await drawer.locator('#variable-editor-file-source').click()
  await page.getByRole('option', { name: 'Загрузить локальный файл' }).click()
  const localFile = drawer.getByRole('button', { name: 'Выбрать файл', exact: true })
  await localFile.scrollIntoViewIfNeeded()
  await expect(localFile).toBeVisible()
  expect(await drawer.evaluate(element => element.scrollWidth)).toBeLessThanOrEqual(390)
  await screenshot(page, 'file-secret-upload-dark-ru.png')
})

test('DAG keeps parallel, implicit and explicit dependencies from the published run', async ({ page }) => {
  await signIn(page)
  const { project, headers } = await createProject(page, 'parallel-dag')
  const source = `version: 1
stages: [build, test]
defaults:
  image: alpine:3.22
jobs:
  compile-a:
    stage: build
    steps: [{run: echo A}]
  compile-b:
    stage: build
    steps: [{run: echo B}]
  smoke:
    stage: test
    steps: [{run: echo smoke}]
  follow-a:
    stage: test
    needs: [compile-a]
    when: manual
    steps: [{run: echo manual}]
  independent:
    stage: test
    needs: []
    steps: [{run: echo independent}]
`
  expect((await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })).status()).toBe(201)
  const response = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
  expect(response.status()).toBe(201)
  const run = await response.json()
  await page.goto(`/pipelines/${run.id}`)
  await expect(page.locator('.graph-edges > path')).toHaveCount(3)
  for (const [job, count] of [['compile-a', 2], ['compile-b', 1], ['smoke', 2], ['follow-a', 1], ['independent', 0]] as const) {
    await page.locator('.graph-select').filter({ hasText: job }).click()
    await expect(page.locator('.graph-edges > path[data-selected="true"]')).toHaveCount(count)
  }
})

test('hierarchy gate and access review follow the server configuration', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('aflow.locale', 'en'))
  await signIn(page)
  const { organization, project } = await createProject(page, 'hierarchy')
  const path = '/organizations/' + organization.id + '/access'
  const directory = await page.request.get('/api/v1' + path)
  await page.goto(path)
  if (process.env.AFLOW_E2E_HIERARCHY !== 'on') {
    expect(directory.status()).toBe(404)
    await expect(page.locator('h1')).toHaveText('Access denied')
    await expect(page.locator('.access-form')).toHaveCount(0)
    return
  }
  expect(directory.status()).toBe(200)
  const form = page.locator('form.access-form')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const save = async () => {
    await button('Review changes').click()
    await button('Confirm change').click()
    await expect(form).toBeHidden()
    await expect(page.getByText('Changes saved', { exact: true })).toBeVisible()
  }
  await button('Create').click()
  await form.getByLabel('Name', { exact: true }).fill('Engineering')
  await form.getByLabel('URL slug').fill('engineering')
  await save()
  await button('Custom roles').click()
  await button('Create').click()
  await form.getByLabel('Name', { exact: true }).fill('Retry only')
  await form.getByRole('searchbox').fill('retry')
  await form.getByRole('checkbox').check()
  await save()
  await expect(page.locator('.entry')).toContainText('pipeline.retry')
  await button('Access activity').click()
  await expect(page.locator('.entry')).toHaveCount(2)
  await expect(page.locator('.entry').first()).toContainText('Retry only')
  await button('Effective access').click()
  await form.getByRole('combobox').first().click()
  await page.getByRole('option').first().click()
  await form.getByRole('combobox').last().click()
  await page.getByRole('option', { name: project.name }).click()
  await form.getByRole('button', { name: 'Effective access' }).click()
  await expect(page.locator('h1')).toHaveText('Effective access')
  await expect(page.locator('.permission').filter({ hasText: 'project.members.manage' })).toContainText('Allowed')
})
