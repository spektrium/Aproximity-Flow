// Local synthetic API exercise. No auth state is saved.
const { chromium } = require('../../../web/node_modules/playwright')
const assert = require('node:assert/strict')
const fs = require('node:fs')
async function stress(cookies) {
  const browser = await chromium.launch({executablePath: process.env.AFLOW_E2E_CHROMIUM_PATH})
  const page = await browser.newPage({baseURL:process.env.UX_URL || 'http://127.0.0.1:8084',viewport:{width:1440,height:900}})
  const api = page.request
  await api.get('/api/v1/auth/csrf')
  async function post(path,data,headers) {
    headers ??= {'X-CSRF-Token':(await page.context().cookies()).find(c=>c.name==='aflow_csrf').value}
    const response = await api.post(path,{headers,data})
    assert.ok(response.ok(),path+' '+response.status())
    return response.json().catch(()=>null)
  }
  if(cookies) await page.context().addCookies(cookies)
  else await post('/api/v1/auth/login',{username:'ada',password:process.env.UX_PASSWORD})
  const org=await post('/api/v1/organizations',{name:'Large console '+Date.now()})
  const project=await post('/api/v1/organizations/'+org.id+'/projects',{name:'console'})
  const prefix='/api/v1/projects/'+project.id
  const tags=['console-'+project.id]
  const source=`version: 1
stages: [test]
defaults:
  image: alpine:3.22
  tags: [${tags}]
jobs:
  index:
    stage: test
    steps: [{run: echo index}]
`
  await post(prefix+'/pipeline',{source})
  const run=await post(prefix+'/pipelines',{})
  const reg=await post('/api/v1/organizations/'+org.id+'/runners',{name:project.name,tags,concurrency:1})
  const cred=await post('/runner/v1/enroll',{token:reg.enrollment_token,version:'e2e',protocol:1})
  const runner=(path,data)=>post('/runner/v1/'+path,data,{Authorization:'Bearer '+cred.token})
  const {attempt_id,fencing_epoch}=await runner('acquire')
  const lease={attempt_id,fencing_epoch}
  await runner('start',lease)
  let sequence=0
  const append=text=>runner('logs',{...lease,sequence:++sequence,data:Buffer.from(text).toString('base64')})
  for(let chunk=0;chunk<10;chunk++) {
    const text=Array.from({length:1000},(_,i)=>'\x1b[32mOK\x1b[0m worker '+(chunk*1000+i)+'\n').join('')
    await append(text)
  }
  await page.addInitScript(()=>{
    localStorage.setItem('aflow.locale','en')
    localStorage.setItem('aflow.theme','light')
    HTMLElement.prototype.requestFullscreen=()=>Promise.reject(new Error('testing fallback'))
  })
  let streams=0, history=0
  page.on('request',req=>{
    if(req.url().includes('/logs/stream')) streams++
    if(req.url().includes('/logs?after=0')) history++
  })
  const dir=__dirname+'/screenshots/final/'
  const shot=name=>page.screenshot({path:dir+name+'.png'})
  const button=name=>page.getByRole('button',{name,exact:true})
  const screen=page.locator('.log-screen')
  const begin=Date.now()
  await page.goto('/pipelines/'+run.id)
  await screen.getByText('worker 9999',{exact:false}).waitFor()
  const initialMs=Date.now()-begin
  const count=await screen.locator('.log-line').count()
  assert.ok(count>0 && count<100)
  const baseline = await browser.newPage({baseURL:'http://127.0.0.1:8083',viewport:{width:1440,height:900}})
  await baseline.context().addCookies((await page.context().cookies()).map(c=>({...c})))
  await baseline.goto('/pipelines/'+run.id)
  const oldScreen = baseline.locator('.log-screen')
  await oldScreen.getByText('worker 9999',{exact:false}).waitFor()
  await baseline.screenshot({path:dir+'baseline-live-10000.png'})
  await shot('live-10000')
  const sent=Date.now()
  await append('next batch\n')
  await screen.getByText('next batch').waitFor()
  const appendMs=Date.now()-sent
  await oldScreen.getByText('next batch').waitFor()
  await baseline.screenshot({path:dir+'baseline-live-10001.png'})
  await shot('live-10001')
  await screen.evaluate(el=>{el.scrollTop=90000})
  await page.waitForTimeout(500)
  const top=()=>screen.evaluate(el=>el.scrollTop)
  const anchor=await top()
  await append('after pause\n')
  await page.locator('.log-search').fill('worker')
  await page.getByLabel('Log theme',{exact:true}).selectOption('dark')
  await button('Side').click()
  await page.waitForTimeout(500)
  assert.equal(await top(),anchor)
  await button('Bottom').click()
  await button('Fullscreen logs').click()
  await button('Exit fullscreen').waitFor()
  await shot('fallback-logs')
  await page.keyboard.press('Escape')
  await button('Fullscreen graph').click()
  await button('Exit fullscreen').waitFor()
  await shot('fallback-graph')
  await page.keyboard.press('Escape')
  await button('Fullscreen logs').waitFor()
  await button('Collapse inspector').click()
  await button('Expand inspector').click()
  await page.waitForTimeout(500)
  assert.equal(await top(),anchor)
  assert.equal(await page.locator('.log-search').inputValue(),'worker')
  const delta=(await top())-anchor
  assert.equal(await page.locator('.log-screen').getAttribute('data-terminal'),'dark')
  assert.equal(streams,1)
  assert.equal(history,1)
  await runner('finish',{...lease,result:'succeeded'})
  fs.writeFileSync(dir+'stress.json',JSON.stringify({id:run.id,attempt_id,count,anchor,delta,streams,history,initialMs,appendMs},null,2))
  await browser.close()
}
module.exports=stress
if(require.main===module) stress().catch(e=>{console.error(e);process.exit(1)})
