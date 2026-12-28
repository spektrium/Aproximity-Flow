const fs = require('node:fs')
const { chromium } = require('../../../web/node_modules/playwright')
const phase = 'final'
const dir = __dirname + '/screenshots/' + phase
fs.mkdirSync(dir, { recursive:true })
async function capture() {
  const browser = await chromium.launch({executablePath:process.env.AFLOW_E2E_CHROMIUM_PATH})
  const page = await browser.newPage({baseURL:process.env.UX_URL || 'http://127.0.0.1:8084'})
  page.setDefaultTimeout(45000)
  const api = page.request
  async function post(url,data={},headers) {
    headers ??= {'X-CSRF-Token':(await page.context().cookies()).find(c=>c.name==='aflow_csrf').value}
    const r = await api.post(url,{data,headers})
    if(!r.ok()) throw Error(url+' '+r.status()+' '+(await r.text()).slice(0,600))
    return r.json().catch(()=>null)
  }
  await api.get('/api/v1/auth/csrf')
  const login={username:'ada',password:process.env.UX_PASSWORD}
  if((await api.get('/api/v1/auth/bootstrap')).ok() && process.env.UX_SETUP)
    await post('/api/v1/auth/bootstrap',{...login,email:'ada@example.com',display_name:'Ada Lovelace',token:process.env.AFLOW_BOOTSTRAP_TOKEN})
  await post('/api/v1/auth/login',login)
  const cookies=await page.context().cookies()
  const assert = require('node:assert/strict')
  const org=await post('/api/v1/organizations',{name:'Matrix UX '+Date.now()})
  const project=await post('/api/v1/organizations/'+org.id+'/projects',{name:'rollout'})
  const base='/api/v1/projects/'+project.id
  const source=`version: 3
defaults:
  image: alpine:3.22
jobs:
  deploy-region:
    name: "Deploy to remote environment in the selected region"
    group: stands
    manual: {blocking: true}
    matrix:
      stand: [east, west, north, south, delta, alpha, echo, foxtrot, november, lima, tango, zulu]
    steps: [{run: echo deploy}]
  prep:
    steps: [{run: echo prep}]
  build:
    needs: [prep]
    steps: [{run: echo build}]
  summarize:
    needs: [deploy-region, build]
    steps: [{run: echo summary}]
`
  await post(base+'/pipeline',{source})
  const run=await post(base+'/pipelines')
  await page.setViewportSize({width:1440,height:900})
  await page.goto('/pipelines/'+run.id)
  await page.locator('.graph-disclose').click()
  const list=page.locator('.graph-group-members')
  const button=name=>page.getByRole('button',{name,exact:true})
  await button('Fullscreen graph').click()
  const report={run:run.id}
  async function check(name){
    await page.waitForTimeout(400)
    const data=await list.evaluate(list=>{
      const box=list.getBoundingClientRect()
      const members=[...list.children].map(el=>el.getBoundingClientRect())
      const ports=[...document.querySelectorAll('.graph-port')].map(el=>el.getBoundingClientRect())
      const paths=[...document.querySelectorAll('.graph-edges > path')]
      const points=paths.map(path=>path.getPointAtLength(0).matrixTransform(path.getScreenCTM()))
      const errors=members.map(r=>{
        const y=r.bottom<=box.top?ports[0].y+ports[0].height/2:r.top>=box.bottom?ports[1].y+ports[1].height/2:(Math.max(r.top,box.top)+Math.min(r.bottom,box.bottom))/2
        return Math.min(...points.map(p=>Math.abs(p.y-y)+Math.abs(p.x-box.right)))
      })
      let crossings=0
      const cards=[...document.querySelectorAll('.graph-job')].map(el=>el.getBoundingClientRect())
      for(const path of paths) for(let d=1;d<path.getTotalLength();d+=2){
        const p=path.getPointAtLength(d).matrixTransform(path.getScreenCTM())
        if(cards.some(c=>p.x>c.left+2&&p.x<c.right-2&&p.y>c.top+2&&p.y<c.bottom-2)){crossings++;break}
      }
      return {scroll:list.scrollTop,members:members.length,edges:points.length,errors,crossings}
    })
    report[name]=data
    fs.writeFileSync(dir+'/matrix.json',JSON.stringify(report,null,2))
    await page.screenshot({path:dir+'/'+name+'.png'})
    assert.equal(data.members,12)
    assert.equal(data.edges,14)
    assert.equal(data.crossings,0)
    assert.ok(Math.max(...data.errors)<=2)
  }
  await page.locator('.graph-member .graph-select').first().click()
  await check('matrix-top')
  await list.evaluate(el=>el.scrollTop=101)
  await check('matrix-partial')
  await list.evaluate(el=>el.scrollTop=el.scrollHeight)
  await check('matrix-bottom')
  await button('Center selected job').click()
  await check('matrix-centered')
  assert.equal(report['matrix-centered'].scroll,0)
  await button('Exit fullscreen').click()
  await button('Run manual jobs in stands').click()
  await page.getByRole('dialog').getByRole('button',{name:'Run manual jobs'}).click()
  await page.locator('.graph-member[data-status=manual]').first().waitFor({state:'hidden'})
  await page.screenshot({path:dir+'/matrix-played.png'})
  await browser.close()
  await require("./zoom.cjs")(cookies)
  await require("./stress.cjs")(cookies)
}
capture().catch(e=>{console.error(e);process.exit(1)})
