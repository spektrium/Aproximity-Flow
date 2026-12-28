// Use Chromium's built-in default zoom in a disposable local profile.
const fs=require('node:fs'), assert=require('node:assert/strict')
const {chromium}=require('../../../web/node_modules/playwright')
async function capture(cookies){
  const context=await chromium.launchPersistentContext('',{executablePath:process.env.AFLOW_E2E_CHROMIUM_PATH,headless:true,viewport:null,baseURL:process.env.UX_URL || 'http://127.0.0.1:8084',args:['--window-size=1440,900']})
  const page=context.pages()[0]
  if(cookies) await context.addCookies(cookies)
  else {
    await page.request.get('/api/v1/auth/csrf')
    const csrf=(await context.cookies()).find(c=>c.name==='aflow_csrf').value
    assert.ok((await page.request.post('/api/v1/auth/login',{headers:{'X-CSRF-Token':csrf},data:{username:'ada',password:process.env.UX_PASSWORD}})).ok())
  }
  await page.goto('/pipelines/'+require('./runs.json')[5])
  const log=page.locator('.log-screen')
  await log.waitFor()
  const measure=()=>page.evaluate(()=>({dpr:devicePixelRatio,width:innerWidth,height:innerHeight,overflow:document.documentElement.scrollWidth-innerWidth}))
  const before=await measure()
  const settings=await context.newPage()
  await settings.goto('chrome://settings/appearance')
  await settings.evaluate(()=>chrome.settingsPrivate.setDefaultZoom(2))
  const zoom=await settings.evaluate(()=>new Promise(resolve=>chrome.settingsPrivate.getDefaultZoom(resolve)))
  await settings.close()
  await page.waitForTimeout(750)
  const after=await measure()
  console.log({before,zoom,after})
  assert.equal(zoom,2)
  assert.equal(after.dpr,before.dpr*2)
  assert.equal(after.overflow,0)
  const dir=__dirname+'/screenshots/final/'
  fs.writeFileSync(dir+'zoom.json',JSON.stringify({before,zoom,after},null,2))
  // Capture the whole physical window. Playwright clips this zoomed viewport to CSS units.
  const cdp=await context.newCDPSession(page)
  const shot=async name=>{
    await page.waitForTimeout(350)
    const {data}=await cdp.send('Page.captureScreenshot',{format:'png',fromSurface:false})
    const bytes=Buffer.from(data,'base64')
    assert.equal(bytes.readUInt32BE(16),before.width)
    fs.writeFileSync(dir+name+'.png',bytes)
  }
  await shot('browser-200')
  await page.locator('.pipeline-graph').evaluate(el=>el.scrollIntoView({block:'end'}))
  await shot('browser-200-graph')
  await log.evaluate(el=>el.scrollIntoView({block:'end'}))
  await shot('browser-200-console')
  await context.close()
}
module.exports=capture
if(require.main===module) capture().catch(e=>{console.error(e);process.exit(1)})
