// Append to a disposable copy of the Playwright screenshot helper in the same test session.
module.exports = async function pair(page, name, info) {
  if (!/^(approval-|failed-attempt|archived-attempt)/.test(name)) return
  const url = new URL(page.url())
  if (url.origin !== 'http://127.0.0.1:3000') throw Error('expected isolated local server')
  url.port = '3001'
  const old = await page.context().newPage()
  try {
    await old.setViewportSize(page.viewportSize())
    await old.goto(url.href)
    await old.locator(name.startsWith('approval-') ? '.approval-panel' : '.log-screen .log-line').first().waitFor()
    if (name === 'archived-attempt.png') {
      await old.getByRole('combobox', {name:'Attempt'}).click()
      await old.getByRole('option', {name:/Failed/}).click()
      await old.locator('.log-search').fill('line two')
      await old.getByRole('button', {name:'Next',exact:true}).click()
    }
    await old.waitForTimeout(500)
    await old.screenshot({path:info.outputPath('before-'+name)})
    require('node:fs').writeFileSync(info.outputPath(name+'.id'),url.pathname.split('/').pop())
  } finally { await old.close() }
}
