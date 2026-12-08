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
  const { organization, project, headers } = await createProject(page, 'release')
  const saved = await page.request.post(`/api/v1/projects/${project.id}/pipeline`, { headers, data: { source } })
  expect(saved.status()).toBe(201)
  const created = await page.request.post(`/api/v1/projects/${project.id}/pipelines`, { headers, data: {} })
  expect(created.status()).toBe(201)
  const run = await created.json()

  await page.reload()
  await page.locator('.workspace-picker select').selectOption(organization.id)
  await expect(page.getByRole('heading', { name: 'Recent pipelines' })).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: project.name })).toContainText('Queued')
  await page.getByRole('link', { name: 'New project' }).click()
  await expect(page.locator('#project-name')).toBeFocused()
  await page.keyboard.press('Control+k')
  const search = page.getByRole('searchbox', { name: 'Search pages and projects' })
  await expect(search).toBeFocused()
  await search.fill(project.name)
  await expect(page.getByRole('dialog').getByRole('link', { name: project.name })).toBeVisible()
  await search.press('Enter')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(project.name)

  await page.goto(`/pipelines/${run.id}`)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Release to production')
  await expect(page.locator('.graph-edges > path')).toHaveCount(3)
  await page.getByRole('button', { name: 'Stages', exact: true }).click()
  await expect(page.locator('.graph-edges')).toHaveCount(0)
  await page.getByRole('button', { name: 'DAG', exact: true }).click()
  await expect(page.locator('.graph-edges > path')).toHaveCount(3)
  await page.getByRole('searchbox', { name: 'Search jobs' }).fill('integration')
  await expect(page.locator('.pipeline-job-row')).toHaveCount(1)
  await page.getByRole('searchbox', { name: 'Search jobs' }).clear()
  const splitter = page.getByRole('separator', { name: 'Resize job panels' })
  const width = (await page.locator('#pipeline-jobs').boundingBox())!.width
  await splitter.focus()
  await page.keyboard.press('ArrowRight')
  await expect.poll(async () => (await page.locator('#pipeline-jobs').boundingBox())!.width).toBeGreaterThan(width)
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
  await expect(page.getByRole('tabpanel')).toContainText('deploy-staging')
  await overview.click()
  for (const [theme, language] of [['Light', 'EN'], ['Dark', 'RU']]) {
    await preference(page, theme!)
    await preference(page, language!)
    for (const width of [1920, 1440, 1366, 390]) {
      await page.setViewportSize({ width, height: 900 })
      const overflow = await page.locator('#content').evaluate(element => element.scrollWidth - element.clientWidth)
      expect(overflow).toBeLessThanOrEqual(1)
      await expect(page.locator('.pipeline-inspect')).toBeVisible()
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

test('manages variables and protected secrets through the drawer', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale', 'en')
    localStorage.setItem('aflow.theme', 'light')
  })
  await signIn(page)
  const { project } = await createProject(page, 'variable-settings')
  const endpoint = `/api/v1/projects/${project.id}/variables`
  const settings = `/projects/${project.id}/settings`
  await page.goto(settings)
  await page.getByRole('tab', { name: 'Variables' }).click()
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
  await page.getByRole('tab', { name: 'Variables' }).click()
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

  await page.getByRole('tab', { name: 'Secrets' }).click()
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
  await expect(page.getByText('В этом проекте нет защищённых секретов.')).toBeVisible()
})
