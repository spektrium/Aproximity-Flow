const fs = require('node:fs')
const { chromium } = require('../../../web/node_modules/playwright')
const phase = process.argv[2]
const dir = __dirname + '/screenshots/' + phase
fs.mkdirSync(dir, { recursive:true })
async function capture() {
  const browser = await chromium.launch({executablePath:process.env.AFLOW_E2E_CHROMIUM_PATH})
  const page = await browser.newPage({baseURL:'http://127.0.0.1:'+({pre96:8082,before:8083,after:8084})[phase]})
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
  const idsFile=__dirname+'/runs.json'
  if(!fs.existsSync(idsFile)){
    const org=await post('/api/v1/organizations',{name:'Workspace UX '+Date.now()})
    const ids={}
    for(const count of [5,1,8,20,50,100,160]){
      const project=await post('/api/v1/organizations/'+org.id+'/projects',{name:'lab-'+count})
      const base='/api/v1/projects/'+project.id
      const tags=['lab-'+project.id]
      const names=Array.from({length:count},(_,i)=>['preflight','plan','apply','inventory','verify'][i]||'task-'+(i+1))
      const source='version: 1\nstages: [test]\ndefaults:\n  tags: ['+tags+']\n  image: alpine:3.22\njobs:\n'+names.map((name,i)=>'  '+name+':\n    stage: test\n    needs: ['+(names[i-1]||'')+']\n    steps: [{run: echo '+name+'}]\n').join('')
      await post(base+'/pipeline',{source})
      ids[count]=(await post(base+'/pipelines')).id
      if(count>5) continue
      const reg=await post('/api/v1/organizations/'+org.id+'/runners',{name:project.name,tags,concurrency:1})
      const cred=await post('/runner/v1/enroll',{token:reg.enrollment_token,version:'e2e',protocol:1})
      const runner=(path,data)=>post('/runner/v1/'+path,data,{Authorization:'Bearer '+cred.token})
      for(const name of names){
        const {attempt_id,fencing_epoch,job_name}=await runner('acquire')
        if(job_name!==name) throw Error('unexpected grant')
        const lease={attempt_id,fencing_epoch}
        await runner('start',lease)
        const output=Array.from({length:80},(_,i)=>name+'  host-'+(i+1)+'  '+(i===76?'Checking dependencies '.repeat(16):'\x1b[32mOK\x1b[0m  configuration verified')).join('\n')+'\n'
        await runner('logs',{...lease,sequence:1,data:Buffer.from(output).toString('base64')})
        await runner('finish',{...lease,result:'succeeded'})
      }
    }
    fs.writeFileSync(idsFile,JSON.stringify(ids,null,2))
  }
  const ids=JSON.parse(fs.readFileSync(idsFile))
  if(!ids.matrix){
    const org=await post('/api/v1/organizations',{name:'Graph lab '+Date.now()})
    for(const [name,source] of Object.entries({
      matrix:`version: 3
jobs:
  deploy-infrastructure:
    image: alpine:3.22
    group: stands
    manual: {blocking: false}
    matrix: {stand: [east, west, north, south]}
    steps: [{run: 'echo "$STAND"'}]
`,
      parallel:`version: 1
stages: [test]
defaults:
  image: alpine:3.22
  tags: [parallel-fixture]
jobs:
  lint: {stage: test, steps: [{run: echo lint}]}
  left: {stage: test, needs: [lint], steps: [{run: echo left}]}
  right: {stage: test, needs: [lint], steps: [{run: echo right}]}
  publish: {stage: test, needs: [left,right], steps: [{run: echo publish}]}
`
    })){
      const project=await post('/api/v1/organizations/'+org.id+'/projects',{name})
      const base='/api/v1/projects/'+project.id
      await post(base+'/pipeline',{source})
      ids[name]=(await post(base+'/pipelines')).id
    }
    fs.writeFileSync(idsFile,JSON.stringify(ids,null,2))
  }
  await page.goto('/')
  const metrics={}
  console.log(browser.version())
  async function shot(name){
    await page.waitForTimeout(350)
    metrics[name]=await page.evaluate(()=>{
      const out={overflow:document.documentElement.scrollWidth-innerWidth,zoom:document.querySelector('.graph-zoom')?.textContent}
      for(const s of ['.run-workspace','.pipeline-graph','.graph-job','.graph-select strong','.graph-select small','.graph-select svg','.job-inspector','.log-screen']){
        const el=document.querySelector(s)
        if(el?.getBoundingClientRect().width){const {x,y,width,height}=el.getBoundingClientRect();out[s]=[x,y,width,height,getComputedStyle(el).fontSize]}
      }
      out.rows=new Set([...document.querySelectorAll('.graph-job')].map(el=>el.getBoundingClientRect().y)).size
      const view=document.querySelector('.graph-viewport')
      if(view) out.pan=[view.scrollWidth-view.clientWidth,view.scrollHeight-view.clientHeight]
      const log=document.querySelector('.log-screen')
      if(log) out.log=[log.scrollTop,log.scrollHeight-log.clientHeight,log.querySelectorAll('.log-line').length]
      return out
    })
    await page.screenshot({path:dir+'/'+name+'.png'})
    fs.writeFileSync(dir+'/geometry.json',JSON.stringify(metrics,null,2))
  }
  let lang
  for(const [w,h,ru] of [[1440,900],[1280,800],[1366,768],[1920,1080],[2560,1440],[1440,900,true],[2560,1440,true],[768,1024],[390,844],[720,450]]){
    if(phase==='pre96' && ![1440,1366,2560].includes(w)) continue
    await page.setViewportSize({width:w,height:h})
    await page.evaluate(ru=>{localStorage.clear();localStorage.setItem('aflow.locale',ru?'ru':'en');localStorage.setItem('aflow.theme',ru?'dark':'light')},!!ru)
    if(lang!==!!ru) await page.goto('/pipelines/'+ids[5])
    lang=!!ru
    await page.locator(".log-screen .log-line").first().waitFor()
    if(phase!=='pre96') await page.locator('.run-workspace').waitFor()
    if(phase==='after') await page.locator('[data-layout=bottom]').waitFor()
    await page.locator('.run-workspace, .pipeline-graph').first().evaluate(el=>{for(let p=el.parentElement;p;p=p.parentElement)p.scrollTop=0})
    await shot('chain-'+w+(ru?'-ru':''))
    if(w<=768){
      await page.locator('.log-screen').evaluate(el=>el.scrollIntoView({block:'end'}))
      await shot('console-'+w)
    }
  }
  if(phase==='pre96') return browser.close()
  await page.setViewportSize({width:1440,height:900})
  for(const name of ['parallel','matrix']){
    await page.goto('/pipelines/'+ids[name])
    await page.locator('.graph-job').first().waitFor()
    await shot(name)
    if(name==='matrix'){
      await page.locator('.graph-disclose').click()
      await shot('matrix-expanded')
    }
  }
  for(const n of [1,8,20,50,100,160,5]){
    await page.goto('/pipelines/'+ids[n])
    await page.locator('.graph-job').first().waitFor()
    if(n!==5) await shot('jobs-'+n)
    if(n>5){await page.getByLabel('Fit graph',{exact:true}).click(); await shot('fit-'+n)}
  }
  // Additional modes on the same five-job run
  const button = name=>page.getByRole('button',{name,exact:true}).click()
  await page.locator('.log-screen .log-line').first().waitFor()
  await button('Wrap lines')
  await shot('wrapped')
  await button('Wrap lines')
  for(const what of ['graph','logs']){
    await button('Fullscreen '+what)
    await shot('fullscreen-'+what)
    await button('Exit fullscreen')
  }
  await page.goto('/pipelines/'+ids[5])
  await page.locator('.log-screen .log-line').first().waitFor()
  await button('Collapse inspector')
  await shot('collapsed')
  await button('Expand inspector')
  const drag=async(dx,dy)=>{
    const b=await page.locator('.run-inspector-resize').boundingBox()
    await page.mouse.move(b.x+b.width/2,b.y+b.height/2)
    await page.mouse.down()
    await page.mouse.move(b.x+b.width/2+dx,b.y+b.height/2+dy,{steps:5})
    await page.mouse.up()
  }
  if(phase==='after'){
    await drag(0,64)
    await shot('resize-bottom')
    await button('Side')
    await shot('side')
  }
  await drag(-130,0)
  await shot('resize-side')
  for(const tab of ['logs','jobs','artifacts']){
    await page.goto('/pipelines/'+ids[5]+'?tab='+tab)
    await page.locator('.pipeline-tabs').waitFor()
    if(tab!=='artifacts') await page.locator('.log-screen .log-line').first().waitFor()
    await shot(tab)
  }
  await browser.close()
}
capture().catch(e=>{console.error(e);process.exit(1)})
