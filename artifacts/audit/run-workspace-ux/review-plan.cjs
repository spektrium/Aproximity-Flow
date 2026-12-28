// Only invoked by the disposable Go overlay, with its own loopback test server.
const {chromium}=require('../../../web/node_modules/playwright')
const assert=require('node:assert/strict')
const [baseURL,run,job,hash]=process.argv.slice(2)
async function review(){
  assert.equal(new URL(baseURL).hostname,'127.0.0.1')
  const browser=await chromium.launch({executablePath:process.env.AFLOW_E2E_CHROMIUM_PATH})
  const page=await browser.newPage({baseURL,viewport:{width:1280,height:720}})
  const api=page.request
  await api.get('/api/v1/auth/csrf')
  const csrf=(await page.context().cookies()).find(c=>c.name==='aflow_csrf').value
  const login=await api.post('/api/v1/auth/login',{headers:{'X-CSRF-Token':csrf},data:{username:'ada',password:process.env.UX_FIXTURE_PASSWORD}})
  assert.ok(login.ok(),String(login.status()))
  await page.goto('/pipelines/'+run+'?job='+job)
  const panel=page.locator('.approval-panel')
  await panel.getByText('This plan deletes or replaces infrastructure.').waitFor()
  const shot=name=>page.screenshot({path:__dirname+'/screenshots/final/approval-destructive'+name+'.png'})
  await shot('')
  await panel.getByRole('button',{name:'Review and approve'}).click()
  const modal=page.getByRole('dialog')
  await modal.getByText(hash).waitFor()
  assert.match(await modal.innerText(),/1 to delete/)
  await shot('-review')
  const response=page.waitForResponse(r=>r.request().method()==='POST' && r.url().includes('/approvals/'))
  await modal.getByRole('button',{name:'Approve',exact:true}).click()
  assert.equal((await response).status(),204)
  await browser.close()
}
review().catch(error=>{console.error(error);process.exit(1)})
