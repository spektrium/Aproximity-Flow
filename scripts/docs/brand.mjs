import {createRequire} from 'node:module'
import {readFile} from 'node:fs/promises'
const {chromium}=createRequire(new URL('../../web/package.json',import.meta.url))('playwright')
const browser=await chromium.launch()
const page=await browser.newPage({viewport:{width:1280,height:640}})
const mark=await readFile('web/public/favicon.svg','utf8')
await page.setContent(`<style>
body{background:radial-gradient(ellipse at 85% 70%,#322058,transparent 58%),#12101f;color:white;font:600 80px "DejaVu Sans";letter-spacing:-4px;margin:0}
main{padding:90px} main svg{width:98px;display:block;margin-bottom:58px}
p{font-size:38px;letter-spacing:-1px;color:#c4abff;margin:20px 0}
aside{position:absolute;right:30px;top:145px}
</style><main>${mark}Aproximity Flow<p>Build. Automate. Deliver.</p></main>
<aside><svg width="405" height="350" fill="none" stroke="#9960ff" stroke-width="4">
<path d="M25 175H75Q100 175 100 150V80Q100 55 125 55H265Q290 55 290 80V150Q290 175 315 175H375 M75 175Q100 175 100 200V270Q100 295 125 295H265Q290 295 290 270V200Q290 175 315 175"/>
${[[25,175],[195,55],[195,295],[375,175]].map(([x,y])=>`<g transform="translate(${x} ${y})"><circle r="23" fill="#7942df"/><path stroke="white" d="M-10 0l7 7 14 -14"/></g>`).join('')}</svg></aside>`)
await page.screenshot({path:'docs/assets/branding/social-preview.png'})
await browser.close()
