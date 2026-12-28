// Generate a separate scenario in the disposable paired test directory.
const fs = require('node:fs')
const path = require('node:path')
const input = fs.readFileSync(path.join(__dirname,'../../../web/e2e/approval.spec.ts'),'utf8')
const start = input.indexOf('    const authorDenied')
const end = input.indexOf('  } finally {',start)
if (start < 0 || end < 0) throw Error('approval fixture changed')
const source = input.slice(0,start).replace('prevent_self: true','prevent_self: true, ttl_seconds: 20')
  .replace('author, reviewer and observer decide a pending approval from the run inspector','reviewer cannot approve an expired run') + `
    const review = reviewerSession.page
    await review.goto('/pipelines/' + run.id + '?job=' + pending.job_id)
    await expect.poll(async () => (await approvals(review,project.id))[0]?.status, {timeout: 45000}).toBe('expired')
    await expect(review.locator('.approval-panel')).toContainText(/expired/i)
    await expect(review.getByRole('button', {name:'Review and approve'})).toHaveCount(0)
    await screenshot(review,'approval-expired.png')
` + input.slice(end,input.indexOf("test('reviewer rejection",end))
fs.writeFileSync('expiry.spec.ts',source)
