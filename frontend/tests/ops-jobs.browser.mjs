// Integration UI checks against a local production build + PostgreSQL Compose.
// Auth uses an ephemeral post-2FA session fixture, never a production login bypass.
// List/detail edge cases are intercepted in this browser only; no demo jobs are stored.
import assert from 'node:assert/strict'
import {randomBytes,createHash} from 'node:crypto'
import {execFileSync} from 'node:child_process'
import {fileURLToPath} from 'node:url'
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright-core')
const base=process.env.OPS_TEST_BASE||'http://localhost:3100'
const root=fileURLToPath(new URL('../../',import.meta.url))
const testDatabase=process.env.TEST_DATABASE_NAME
assert(testDatabase&&/^[a-zA-Z0-9_]+_test$/.test(testDatabase),'TEST_DATABASE_NAME must explicitly identify a dedicated _test database; API must use the same database')
const sql=q=>execFileSync('docker',['compose','exec','-T','db','psql','-At','-v','ON_ERROR_STOP=1','-U','growforecast','-d',testDatabase],{cwd:root,input:q,encoding:'utf8'}).trim()
const nonce=randomBytes(12).toString('hex'),token=randomBytes(32).toString('hex'),hash=createHash('sha256').update(token).digest('hex')
const admin=sql(`INSERT INTO ops_admins(email,provider,totp_enabled) VALUES('jobs-ui-${nonce}@example.test','google',true) RETURNING id;`).split('\n')[0]
let browser
try{
 sql(`INSERT INTO ops_sessions(admin_id,token_hash,csrf_token,expires_at,last_2fa_at) VALUES(${admin},decode('${hash}','hex'),'jobs-ui-csrf',now()+interval '15 minutes',now());`)
 browser=await chromium.launch({executablePath:process.env.CHROME_PATH||'/usr/bin/google-chrome',headless:true,args:['--no-sandbox']})
 const context=await browser.newContext({viewport:{width:1440,height:1000}})
 await context.addCookies([{name:'gf_ops_session',value:token,url:base,httpOnly:true,sameSite:'Lax'}])
 const page=await context.newPage(),jsErrors=[]
 page.on('pageerror',e=>jsErrors.push(e.message))
 await page.goto(base+'/ops/jobs');await page.getByRole('heading',{name:'Background jobs',exact:true}).waitFor()
 await page.getByRole('heading',{name:'Worker health',exact:true}).waitFor()
 assert(await page.getByText('Jobs processed over time',{exact:true}).isVisible())
 let response=await page.request.get(base+'/api/ops/jobs');assert.equal(response.status(),200);const list=await response.json()
 let mode='paged',actions=0,detailState='discarded',querySeen='',statsPeriod=''
 const now=new Date().toISOString()
 await page.route('**/api/ops/jobs**',async route=>{
  const req=route.request(),url=new URL(req.url())
  if(url.pathname.endsWith('/stats')){statsPeriod=url.searchParams.get('period');return route.continue()}
  if(url.pathname.endsWith('/workers'))return route.continue()
  if(req.method()==='POST'){actions++;detailState=url.pathname.endsWith('/retry')?'available':'cancelled';await new Promise(r=>setTimeout(r,100));return route.fulfill({json:{ok:true}})}
  if(/\/jobs\/\d+$/.test(url.pathname))return route.fulfill({json:{id:999999,type:'send_support_email',queue:'email',status:detailState,attempts:2,max_attempts:5,created_at:now,scheduled_at:now,started_at:now,finalized_at:detailState==='discarded'?now:null,duration_ms:120,last_error:'SMTP temporarily unavailable',errors:[{at:now,attempt:1,error:'SMTP temporarily unavailable'},{at:now,attempt:2,error:'SMTP still unavailable'}],arguments:{ticket_id:123,password:'[redacted]'}}})
  querySeen=url.search
  if(mode==='error')return route.fulfill({status:503,json:{error:{message:'Unavailable'}}})
  if(mode==='slow')await new Promise(r=>setTimeout(r,1200))
  const items=mode==='empty'?[]:[{id:999999,type:'send_support_email',queue:'email',status:url.searchParams.get('status')||'scheduled',attempts:2,max_attempts:5,created_at:now,scheduled_at:now,last_attempt_at:now,completed_at:null,duration_ms:120,last_error:'SMTP temporarily unavailable'}]
  return route.fulfill({json:{...list,items,total:mode==='empty'?0:51,page:Number(url.searchParams.get('page')||1),page_size:25}})
 })
 await page.getByRole('button',{name:'Refresh',exact:true}).click();await page.getByRole('link',{name:'#999999',exact:true}).waitFor()
 await page.getByRole('button',{name:'Next',exact:true}).click();await page.waitForURL(/page=2/);await page.waitForFunction(()=>document.body.innerText.includes('Page 2 of 3'))
 await page.getByLabel('Job type',{exact:true}).fill('send_support_email');await page.waitForURL(/type=send_support_email/);await page.waitForFunction(()=>document.body.innerText.includes('Page 1 of 3'))
 await page.waitForResponse(r=>new URL(r.url()).pathname==='/api/ops/jobs'&&new URL(r.url()).searchParams.get('type')==='send_support_email');assert(querySeen.includes('type=send_support_email'))
 mode='empty';await page.getByRole('button',{name:'Failed',exact:true}).click();await page.getByRole('heading',{name:'No failed jobs',exact:true}).waitFor()
 mode='error';await page.getByRole('button',{name:'Refresh',exact:true}).click();await page.getByText('Monitoring unavailable',{exact:true}).waitFor()
 mode='slow';await page.getByRole('button',{name:'Refresh',exact:true}).click();assert(await page.getByRole('button',{name:'Refresh',exact:true}).isDisabled());await page.getByRole('link',{name:'#999999',exact:true}).waitFor()
 mode='paged';await page.getByRole('link',{name:'#999999',exact:true}).click();await page.getByRole('heading',{name:'Execution and retry history',exact:true}).waitFor()
 assert(await page.getByText('Attempt 1 ·',{exact:false}).isVisible())
 await page.getByRole('button',{name:'Retry job',exact:true}).click();await page.getByRole('dialog').waitFor();assert.equal(actions,0)
 await page.getByRole('button',{name:'Keep job unchanged',exact:true}).click();assert.equal(actions,0)
 await page.getByRole('button',{name:'Retry job',exact:true}).click();await page.getByRole('button',{name:'Confirm retry',exact:true}).click();await page.getByText('Job queued for retry.',{exact:true}).waitFor();assert.equal(actions,1)
 await page.getByRole('button',{name:'Cancel job',exact:true}).click();await page.getByRole('dialog').waitFor();assert.equal(actions,1);await page.getByRole('button',{name:'Confirm cancellation',exact:true}).click();await page.getByText('Job cancelled.',{exact:true}).waitFor();assert.equal(actions,2)
 await page.setViewportSize({width:390,height:844});await page.getByRole('heading',{name:'Job #999999',exact:true}).waitFor();await page.screenshot({path:'/tmp/gf-jobs-detail-mobile.png',fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+2),'Mobile detail page overflows')
 await page.goto(base+'/ops/jobs');await page.getByRole('heading',{name:'Background jobs',exact:true}).waitFor();await page.getByLabel('Statistics period').click();await page.getByRole('option',{name:'Last 7 days'}).click();await page.waitForFunction(()=>location.search.includes('period=7d'));await page.waitForTimeout(500);assert.equal(statsPeriod,'7d')
 await page.screenshot({path:'/tmp/gf-jobs-mobile.png',fullPage:true})
 // Polling should pause when a hidden tab is simulated and resume on visibility.
 let polls=0;page.on('request',r=>{if(new URL(r.url()).pathname==='/api/ops/jobs')polls++})
 await page.evaluate(()=>{Object.defineProperty(document,'hidden',{configurable:true,get:()=>true});document.dispatchEvent(new Event('visibilitychange'))})
 await page.waitForTimeout(21000);assert.equal(polls,0)
 await page.evaluate(()=>{Object.defineProperty(document,'hidden',{configurable:true,get:()=>false});document.dispatchEvent(new Event('visibilitychange'))})
 await page.waitForTimeout(700);assert.equal(polls,1)
 assert.deepEqual(jsErrors,[])
 console.log('PASS: overview, charts, loading/error/empty, filters, pagination, retry/cancel confirmation, mobile, and hidden-tab polling')
}finally{if(browser)await browser.close();sql(`DELETE FROM ops_admins WHERE id=${admin};`)}
