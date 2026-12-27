// Run from the repository root against an empty, disposable development DB only.
import { createRequire } from 'node:module'
import { randomBytes } from 'node:crypto'
import { execFileSync, spawn } from 'node:child_process'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { once } from 'node:events'
const { chromium, expect } = createRequire(new URL('../../web/package.json', import.meta.url))('@playwright/test')
const baseURL = 'http://127.0.0.1:3200'
const out = process.argv[2]
if (!out || !process.env.AFLOW_BOOTSTRAP_TOKEN) throw Error('Specify output directory and disposable bootstrap token')
const browser = await chromium.launch()
const page = await browser.newPage({ baseURL, viewport: { width: 1920, height: 1080 }, reducedMotion: 'reduce' })
page.setDefaultTimeout(45000)
const state = await mkdtemp(tmpdir() + '/tour-')
let worker
async function shot(name, url) {
  if (url) await page.goto(url)
  await page.locator('h1').first().waitFor()
  await page.waitForLoadState('networkidle')
  await page.evaluate(() => document.fonts.ready)
  console.log(name, await page.locator('h1').first().innerText())
  await page.screenshot({path: out + '/' + name + '.png', animations:'disabled'})
}
async function post(path, data) {
  const token = (await page.context().cookies()).find(c => c.name === 'aflow_csrf')?.value
  const result = await page.request.post('/api/v1/' + path, {headers:{'X-CSRF-Token':token}, data})
  if (!result.ok()) throw Error(path+' '+result.status())
  return result.json()
}
try {
  await page.addInitScript(() => {
    localStorage.setItem('aflow.locale','en')
    localStorage.setItem('aflow.theme','light')
  })
  await page.goto('/setup')
  await page.request.get('/api/v1/auth/csrf')
  const password = randomBytes(24).toString('hex')
  await post('auth/bootstrap',{token:process.env.AFLOW_BOOTSTRAP_TOKEN, username:'demo', email:'demo@example.org', display_name:'Demo Operator', password})
  await page.context().clearCookies()
  await shot('login','/login')
  await page.getByLabel('Username').fill('demo')
  await page.getByLabel('Password',{exact:true}).fill(password)
  await page.getByRole('button',{name:'Sign in'}).click()
  await page.getByRole('heading',{level:1,name:'Overview'}).waitFor()
  const listed = await page.request.get('/api/v1/organizations')
  if (!listed.ok()) throw Error('organizations '+listed.status())
  const org = (await listed.json()).items[0]
  if (!org) throw Error('bootstrap did not create the default organization')
  const prefix = 'organizations/'+org.id
  const project = await post(prefix+'/projects',{name:'Catalog'})
  for (const name of ['Web portal','Delivery','Infrastructure']) await post(prefix+'/projects',{name})
  const api = 'projects/'+project.id
  for (const name of ['stage','review']) await post(api+'/environments',{name,kind:'staging',network_profile:'standard',approval_policy:{required_count:name==='stage'?0:1}})
  for (const kind of ['variable','secret']) {
    await post(api+'/variables',{name:kind==='secret'?'REGISTRY_TOKEN':'REGION',
      value:kind==='secret'?randomBytes(24).toString('hex'):'west',description:'Catalog delivery',
      protected:kind==='secret'})
  }
  const enrollment = await post(prefix+'/runners',{name:'Build Linux', tags:['linux'], concurrency:1})
  const config = state+'/runner.json'
  const binary = 'bin/aproximity-runner'
  execFileSync(binary,['enroll','--server',baseURL,'--allow-insecure-http','--token-stdin','--config',config,'--data-dir',state],{input:enrollment.enrollment_token+'\n'})
  worker=spawn(binary,['run','--config',config,'--data-dir',state],{stdio:'ignore'})
  const source = `version: 3
name: Catalog delivery
jobs:
  package:
    image: alpine:3.22
    steps:
      - run: |
          echo "Building catalog"
          echo "Checking site assets"
          sleep 20
          echo "Bundle complete"
  verify:
    image: alpine:3.22
    needs: [package]
    matrix: {region: [east, west]}
    steps: [{run: echo verified}]
  publish:
    image: alpine:3.22
    needs: [verify]
    environment: review
    steps: [{run: echo publishing}]
  preview:
    image: alpine:3.22
    manual: {blocking: true}
    needs: [package]
    steps: [{run: echo preview}]
`
  await post(api+'/pipeline',{source})
  const run = await post(api+'/pipelines',{})
  const path = '/pipelines/'+run.id
  await page.goto(path)
  await page.locator('.graph-select').filter({hasText:'package'}).first().click()
  await page.locator('.log-line').filter({hasText:'Building catalog'}).first().waitFor({timeout:180000})
  await shot('pipeline')
  const query = '?project='+project.id
  for (const [name,url] of Object.entries({dashboard:'/',projects:'/projects',project:'/projects/'+project.id+'/settings',runners:'/admin/runners',variables:'/projects/'+project.id+'/pipelines/variables',secrets:'/projects/'+project.id+'/pipelines/secrets',users:'/admin/users',})) await shot(name,url)
  await page.goto('/project-storage'+query)
  await page.getByRole('button',{name:'Create object'}).click()
  await page.getByLabel('Object name').fill('catalog/inventory')
  await page.getByRole('dialog').getByRole('button',{name:'Create object'}).click()
  await page.getByText('No versions have been uploaded.').waitFor()
  await shot('storage')
  await page.goto('/infrastructure/states'+query)
  await page.getByLabel('State name').fill('catalog')
  await page.getByRole('button',{name:'Create state'}).click()
  await page.getByText('No state has been published.').waitFor()
  await shot('states')
  await expect.poll(async () => (await (await page.request.get('/api/v1/'+api+'/approvals')).json()).items.length,{timeout:300000}).toBeGreaterThan(0)
  await page.goto(path)
  await page.locator('.graph-select').filter({hasText:'preview'}).first().click()
  await shot('manual')
  await page.locator('.graph-select').filter({hasText:'publish'}).first().click()
  await expect(page.getByRole('button',{name:'Review and approve'})).toBeVisible({timeout:30000})
  await shot('approval')
} finally {
  if (worker && worker.exitCode === null) {
    const done = once(worker,'exit')
    worker.kill()
    await done
  }
  await browser.close()
  await rm(state,{recursive:true,force:true})
}
