// Static web UI + mocked task responses. Does not open the real database or devices.
const {chromium}=require(process.env.PCS_PLAYWRIGHT||'playwright');
const fs=require('node:fs'),http=require('node:http'),path=require('node:path'),assert=require('node:assert/strict');
(async()=>{
 const html=fs.readFileSync(path.join(__dirname,'../app/web/index.html'));
 const server=http.createServer((req,res)=>{res.setHeader('Content-Type','text/html');res.end(html)});await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const browser=await chromium.launch({headless:true,executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'});
 try{
  const page=await browser.newPage({viewport:{width:1366,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message));let submissions=0;
  await page.route('**/api/**',route=>{
   const url=new URL(route.request().url());
   if(url.pathname==='/api/password-jobs/batch-change'){submissions++;return route.fulfill({status:202,json:{job:{ID:41,Status:'queued'}}})}
   if(url.pathname==='/api/password-jobs/41')return route.fulfill({json:{ID:41,Status:'failed',ErrorMessage:'设备密码规则：长度须为 5–8 个字符，须同时包含大写字母、小写字母和数字；请重新输入新密码后再执行。已暂停后续设备。'}});
   return route.fulfill({json:{list:[],total:0,running:false}})
  });
  await page.goto(`http://127.0.0.1:${server.address().port}`);
  await page.evaluate(()=>{selectedDeviceIds.add(1);openBatchModal()});
  await page.locator('#batchPassword').fill('fixture-too-long');await page.locator('#batchOperator').fill('fixture-operator');
  const auth=await page.evaluate(()=>{const now=new Date();return `mock${now.getHours()+now.getMinutes()}@123`});await page.locator('#batchAuthPassword').fill(auth);
  await page.locator('#batchSubmit').click();await page.locator('#batchStatus').filter({hasText:'请重新输入新密码'}).waitFor();
  assert.ok((await page.locator('#batchStatus').innerText()).includes('5–8'));assert.ok(await page.locator('#batchModal').isVisible());assert.equal(await page.locator('#batchPassword').inputValue(),'');assert.ok(await page.locator('#batchSubmit').isEnabled());assert.equal(submissions,1);
  await page.waitForTimeout(200);assert.equal(submissions,1);assert.deepEqual(errors,[]);
  console.log('Anytime web: task policy failure stays visible, explains length/composition, clears input, enables re-entry, no automatic resubmission');
 }finally{await browser.close();await new Promise(resolve=>server.close(resolve))}
})().catch(e=>{console.error(e);process.exitCode=1});
