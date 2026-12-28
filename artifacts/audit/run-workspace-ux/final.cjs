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
  const idsFile=__dirname+'/runs.json'
  const ids=JSON.parse(fs.readFileSync(idsFile))
  await page.goto('/')
  const metrics={}
  console.log(browser.version())
  async function shot(name){
    await page.waitForTimeout(350)
    metrics[name]=await page.evaluate(()=>{
      const out={overflow:document.documentElement.scrollWidth-innerWidth,zoom:document.querySelector('.graph-zoom')?.textContent}
      for(const s of ['.run-workspace','.pipeline-graph','.graph-stage','.graph-stage h2','.graph-header','.graph-board','.graph-job','.status-icon svg','.log-tools','.log-search','.graph-member','.graph-select strong','.graph-select small','.graph-select svg','.job-inspector','.log-screen']){
        const el=document.querySelector(s)
        if(el?.getBoundingClientRect().width){const {x,y,width,height}=el.getBoundingClientRect();out[s]=[x,y,width,height,getComputedStyle(el).fontSize]}
      }
      out.rows=new Set([...document.querySelectorAll('.graph-job')].map(el=>el.getBoundingClientRect().y)).size
      const view=document.querySelector('.graph-viewport')
      if(view) out.pan=[view.scrollWidth-view.clientWidth,view.scrollHeight-view.clientHeight]
      const log=document.querySelector('.log-screen')
      if(log) out.log=[log.scrollTop,log.scrollHeight-log.clientHeight,log.querySelectorAll('.log-line').length]
      const rect = el=>el.getBoundingClientRect()
      out.attempt=document.querySelector('.attempt-control button')?.textContent.trim()
      out.labels=[...document.querySelectorAll('.graph-stage h2')].map(el=>el.innerText)
      out.fullLines=log?[...log.querySelectorAll('.log-line')].filter(el=>rect(el).height && rect(el).top>=rect(log).top-0.1 && rect(el).bottom<=rect(log).bottom+0.1).length:0
      out.toolbarOverflow=[...document.querySelectorAll('.graph-header,.log-tools')].map(el=>el.scrollWidth-el.clientWidth)
      out.lineHeight=getComputedStyle(document.querySelector('.graph-select strong')||document.body).lineHeight
      out.split=['min','now','max'].map(k=>document.querySelector('.run-inspector-resize')?.getAttribute('aria-value'+k))
      out.fullscreen=!!document.fullscreenElement
      out.terminal=log && getComputedStyle(log).backgroundColor
      const cards=[...document.querySelectorAll('.graph-job')].map(rect)
      const paths=[...document.querySelectorAll('.graph-edges > path')]
      out.edges=paths.length
      out.crossings=0
      out.endpointErrors=[]
      if(cards[0]?.width) for(const path of paths){
        const matrix=path.getScreenCTM(), length=path.getTotalLength()
        const point=t=>path.getPointAtLength(t).matrixTransform(matrix)
        const start=point(0), end=point(length)
        const error=Math.max(Math.min(...cards.map(c=>Math.abs(c.right-start.x))),Math.min(...cards.map(c=>Math.abs(c.left-end.x))))
        if(error>2)out.endpointErrors.push(error)
        for(let i=1;i<length;i+=3){
          const {x,y}=point(i)
          if(cards.some(c=>x>c.left+2 && x<c.right-2 && y>c.top+2 && y<c.bottom-2)){out.crossings++;break}
        }
      }
      return out
    })
    await page.screenshot({path:dir+'/'+name+'.png'})
    fs.writeFileSync(dir+'/geometry.json',JSON.stringify(metrics,null,2))
  }
  let lang
  for(const [w,h,ru] of [[1440,900],[1280,800],[1366,768],[1920,1080],[2560,1440],[1440,900,true],[2560,1440,true],[1280,720],[768,1024],[390,844],[720,450]]){

    await page.setViewportSize({width:w,height:h})
    await page.evaluate(ru=>{localStorage.clear();localStorage.setItem('aflow.locale',ru?'ru':'en');localStorage.setItem('aflow.theme',ru?'dark':'light')},!!ru)
    if(lang!==!!ru) await page.goto('/pipelines/'+ids[5])
    lang=!!ru
    await page.locator(".log-screen .log-line").first().waitFor()
    await page.locator('.run-workspace').waitFor()
    await page.locator('[data-layout=bottom]').waitFor()
    await page.locator('.run-workspace, .pipeline-graph').first().evaluate(el=>{for(let p=el.parentElement;p;p=p.parentElement)p.scrollTop=0})
    await shot('chain-'+w+(h===720?'-low':'')+(ru?'-ru':''))
    if(w<=768){
      await page.locator('.log-screen').evaluate(el=>el.scrollIntoView({block:'end'}))
      await shot('console-'+w)
    }
  }

  await page.setViewportSize({width:1440,height:900})
  for(const name of ['parallel','matrix']){
    await page.goto('/pipelines/'+ids[name])
    await page.locator('.graph-job').first().waitFor()
    await shot(name)
    if(name==='parallel'){
      await page.getByRole('button',{name:'Stages',exact:true}).click()
      await shot('stages')
      await page.getByRole('button',{name:'DAG',exact:true}).click()
    }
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
  await page.locator('.log-screen').evaluate(el=>el.scrollLeft=500)
  await shot('x-scroll')
  await page.locator('.log-screen').evaluate(el=>el.scrollLeft=0)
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
  const split=page.getByRole('separator')
  await split.press('Home')
  await shot('bottom-min')
  await split.press('End')
  await shot('bottom-max')
  await button('Reset workspace settings')
  {
    await drag(0,64)
    await shot('resize-bottom')
    await button('Side')
    await shot('side')
  }
  await drag(-130,0)
  await shot('resize-side')
  await page.setViewportSize({width:768,height:1024})
  await shot('side-fallback')
  await page.setViewportSize({width:1440,height:900})
  await page.locator('[data-layout=side]').waitFor()
  await button('Bottom')
  for(const tab of ['logs','jobs','artifacts']){
    await page.goto('/pipelines/'+ids[5]+'?tab='+tab)
    await page.locator('.pipeline-tabs').waitFor()
    if(tab!=='artifacts') await page.locator('.log-screen .log-line').first().waitFor()
    await shot(tab)
  }
  for(const theme of ['light','dark']){
    await page.evaluate(theme=>localStorage.setItem('aflow.theme',theme),theme)
    await page.goto('/pipelines/'+ids[5])
    await page.locator('.log-line').first().waitFor()
    for(const terminal of ['app','light','dark']){
      await page.getByLabel('Log theme',{exact:true}).selectOption(terminal)
      await shot('app-'+theme+'-'+terminal)
      if(theme!==terminal && terminal!=='app'){
        await button('Fullscreen logs')
        await shot('fullscreen-'+theme+'-'+terminal)
        await button('Exit fullscreen')
      }
    }
    await button('Reset workspace settings')
  }
  await page.evaluate(()=>{localStorage.setItem('aflow.theme','light');localStorage.setItem('aflow.locale','ru')})
  await page.reload()
  await page.locator('.log-line').first().waitFor()
  await shot('chain-1440-ru-light')
  await browser.close()
}
capture().catch(e=>{console.error(e);process.exit(1)})
