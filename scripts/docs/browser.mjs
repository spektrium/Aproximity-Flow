import assert from 'node:assert/strict'
import { mkdir } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { join } from 'node:path'

const require = createRequire(new URL('../../web/package.json', import.meta.url))
const { chromium } = require('playwright')
const origin = process.env.DOCS_BROWSER_URL ?? 'http://127.0.0.1:3047'
const screenshots = process.argv[2]
const chrome = await chromium.launch({
  executablePath: process.env.DOCS_CHROMIUM_PATH,
  args: ['--no-sandbox'],
})

try {
  const desktop = await chrome.newContext({ viewport: { width: 1440, height: 1000 } })
  await desktop.grantPermissions(['clipboard-read', 'clipboard-write'])
  const page = await desktop.newPage()
  const externalRequests = []
  page.on('request', request => {
    const url = new URL(request.url())
    if (['http:', 'https:'].includes(url.protocol) && url.origin !== new URL(origin).origin) {
      externalRequests.push(url.hostname)
    }
  })

  await page.goto(origin)
  await page.getByRole('heading', { name: 'Документация Aproximity Flow' }).waitFor()
  await page.locator('.md-tabs__link').nth(2).waitFor()
  await page.evaluate(() => document.fonts.ready)
  const channel = page.url().includes('/stable/') ? '/stable' : '/preview'
  await page.getByRole('link', { name: 'Первый запуск', exact: true }).last().waitFor()
  if (screenshots) {
    await mkdir(screenshots, { recursive: true })
    await page.screenshot({ path: join(screenshots, 'portal-desktop.png'), fullPage: true })
  }

  await page.goto(origin + channel + '/')
  const query = page.locator('[data-md-component="search-query"]')
  await query.click()
  await page.getByText('Начните печатать для поиска', { exact: true }).waitFor()
  await query.pressSequentially('Артефакты и кеш', { delay: 45 })
  await page.locator('.md-search-result__link[href*="portal/artifacts"]').first().waitFor()
  if (screenshots) await page.screenshot({ path: join(screenshots, 'portal-search.png') })

  await page.goto(origin + channel + '/portal/recipes/')
  const copy = page.locator('button.md-code__button').first()
  await copy.click()
  assert.match(await page.evaluate(() => navigator.clipboard.readText()), /Hello from Aproximity Flow/)

  const mobile = await chrome.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, deviceScaleFactor: 1, hasTouch: true })
  const narrow = await mobile.newPage()
  await narrow.goto(origin)
  await narrow.getByRole('heading', { name: 'Документация Aproximity Flow' }).waitFor()
  await narrow.locator('label[for="__palette_1"]').click()
  assert.equal(await narrow.locator('body').getAttribute('data-md-color-scheme'), 'slate')
  assert.equal(await narrow.evaluate(() => document.documentElement.scrollWidth), 390)
  if (screenshots) await narrow.screenshot({ path: join(screenshots, 'portal-mobile-dark.png'), fullPage: true })
  await narrow.locator('.md-header label[for="__drawer"]').click()
  await narrow.locator('.md-sidebar--primary .md-nav__list').first().waitFor()
  assert.deepEqual(externalRequests, [])
  console.log('Chromium: navigation, Russian search, copying YAML, mobile width and dark theme passed')
} finally {
  await chrome.close()
}
