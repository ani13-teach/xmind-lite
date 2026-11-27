/* Real loopback service and isolated Chromium; never opens a user document. */
const assert=require('node:assert/strict');
const fs=require('node:fs/promises'),path=require('node:path'),os=require('node:os');
const {spawn,execFileSync}=require('node:child_process');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const exe=process.env.XMIND_EXE||path.resolve(__dirname,'../dist/xmind-lite.exe');
const die=ms=>new Promise((_,reject)=>setTimeout(()=>reject(Error('启动本机隔离服务超时')),ms).unref());
(async()=>{
 const temp=await fs.mkdtemp(path.join(os.tmpdir(),'xmind-workbench-v3-'));
 const server=spawn(exe,['gui','--no-browser','--profile-dir',path.join(temp,'profile')],{windowsHide:true,stdio:['ignore','pipe','pipe']});
 let browser;
 try{
  const url=await Promise.race([die(10000),new Promise((resolve,reject)=>{let log='';server.stderr.on('data',b=>{log+=b;const m=log.match(/http:\/\/127\.0\.0\.1:\d+\//);if(m)resolve(m[0]);});server.on('error',reject);server.on('exit',code=>reject(Error(log+' '+code)));})]);
  browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_PATH||'C:/Program Files/Google/Chrome/Application/chrome.exe'});
  const page=await browser.newPage({viewport:{width:1360,height:900},acceptDownloads:true});const errors=[],external=[],ops=[],resourceHeaders=[];
  page.on('pageerror',e=>errors.push(e.message));page.on('request',r=>{if(/^https?:/.test(r.url())&&!r.url().startsWith(url))external.push(r.url());if(r.url().startsWith(url+'api/resource?'))resourceHeaders.push([r.headers()['x-xmind-token'],r.url()]);if(r.url()===url+'api/apply')ops.push(r.postDataJSON());});
  await page.goto(url);const click=selector=>page.locator(selector).click();
  const data=()=>page.evaluate(async()=>{const token=document.querySelector('meta[name=xmind-token]').content,r=await fetch('/api/document',{headers:{'X-XMind-Token':token}}),e=await r.json();if(!e.ok)throw Error(e.error.message);return e.data;});
  const idle=()=>page.waitForFunction(()=>document.querySelector('#loading').hidden);
  const prompt=async title=>{await page.locator('#text-dialog[open]').waitFor();await page.locator('#prompt-input').fill(title);await click('#text-form button[type=submit]');await idle();};
  const select=async(id,modifiers=[])=>{await click('#fit-button');await page.locator('.node[data-id="'+id+'"]').click({modifiers});};
  const apply=async operations=>{const rev=(await data()).revision;await page.evaluate(async({operations,rev})=>{const token=document.querySelector('meta[name=xmind-token]').content,r=await fetch('/api/apply',{method:'POST',headers:{'X-XMind-Token':token,'Content-Type':'application/json'},body:JSON.stringify({expectedRevision:rev,operations})}),e=await r.json();if(!e.ok)throw Error(e.error.message);},{operations,rev});};
  await click('#empty-new');await prompt('联调工作台');let doc=await data();const root=doc.document.sheets[0].root.id;
  await apply([{op:'add',id:'a',parent:root,title:'机械方案'},{op:'add',id:'b',parent:root,title:'电气方案'},{op:'add',id:'c',parent:'a',title:'画布折叠内的叶子'},{op:'add',id:'d',parent:root,title:'测试流程'},{op:'sheet-add',id:'second',title:'第二画布'}]);
  await click('#file-menu-button');await click('#reload-button');await click('#confirm-submit');await idle();
  assert.equal(await page.locator('#error-banner').isVisible(),false,await page.locator('#error-text').textContent());
  assert.equal(await page.locator('.engine-host svg').count(),1);
  await select('a');await click('#format-toggle');await click('[data-inspector=content]');
  await page.locator('#node-note').fill('备注：联调完成');await page.locator('#node-labels').fill('研发，联调');await page.locator('#node-href').fill('https://example.test/plan');
  await click('#apply-content');await idle();doc=await data();let a=doc.document.sheets[0].root.children[0];assert.equal(a.note,'备注：联调完成');assert.deepEqual(a.labels,['研发','联调']);assert.equal(a.href,'https://example.test/plan');
  const link=page.locator('#inspector-content a');assert.equal(await link.getAttribute('rel'),'noopener noreferrer');assert.equal(await link.getAttribute('target'),'_blank');
  await page.locator('#node-note').fill('失败后留下的草稿');await page.route('**/api/apply',route=>route.fulfill({status:409,contentType:'application/json',body:JSON.stringify({ok:false,error:{code:'REVISION_CONFLICT',message:'版本冲突（测试）'}})}),{times:1});
  await click('#apply-content');await idle();assert.match(await page.locator('#error-text').textContent(),/版本冲突/);assert.equal(await page.locator('#node-note').inputValue(),'失败后留下的草稿');assert.equal((await data()).document.sheets[0].root.children[0].note,'备注：联调完成');await click('#error-dismiss');await click('#apply-content');await idle();
  const pixel=Buffer.from(await page.evaluate(()=>{const canvas=document.createElement('canvas');canvas.width=16;canvas.height=12;const ctx=canvas.getContext('2d');ctx.fillStyle='#2870ff';ctx.fillRect(0,0,16,12);return canvas.toDataURL('image/png').split(',')[1];}),'base64');
  await click('#choose-image');await page.locator('#image-input').setInputFiles({name:'test.png',mimeType:'image/png',buffer:pixel});await page.waitForSelector('.node[data-id=a] image',{timeout:8000}).catch(async e=>{throw new Error((await page.locator('#error-text').textContent())+' '+JSON.stringify(await data()),{cause:e});});
  doc=await data();a=doc.document.sheets[0].root.children[0];assert.match(a.image.mime,/^image\/png$/);assert(resourceHeaders.some(([token,url])=>token&&!url.includes(encodeURIComponent(token))));
  await select('b',['Control']);await click('#relationship-button');await prompt('联调依赖');
  doc=await data();const rel=doc.document.sheets[0].relationships[0];assert.deepEqual([rel.from,rel.to,rel.title],['a','b','联调依赖']);
  await click('#range-button');await click('#create-boundary');await prompt('验证阶段');
  await click('#range-button');await click('#create-summary');await prompt('交付总览');
  doc=await data();const sheet=doc.document.sheets[0],bound=sheet.boundaries[0],sum=sheet.summaries[0];assert.deepEqual([bound.parent,bound.start,bound.end,bound.title],[root,0,1,'验证阶段']);assert.equal(sum.title,'交付总览');
  await click('[data-object-edit="'+rel.id+'"]');await prompt('关联改名');assert.equal((await data()).document.sheets[0].relationships[0].title,'关联改名');
  await click('[data-object-delete="'+bound.id+'"]');await click('#confirm-submit');await idle();assert.equal((await data()).document.sheets[0].boundaries.length,0);
  await click('#undo-button');await idle();assert.equal((await data()).document.sheets[0].boundaries[0].id,bound.id);await click('#redo-button');await idle();assert.equal((await data()).document.sheets[0].boundaries.length,0);
  await select('a');await click('.node[data-id=a] [data-control=collapse]');assert.equal(await page.locator('.node[data-id=c]').count(),0);
  async function download(action){const pending=page.waitForEvent('download');await click('#header-export');await click('#'+action);const file=await pending;assert.equal(await file.failure(),null);return fs.readFile(await file.path());}
  await page.locator('#node-note').fill('导出前的内容草稿');
  await page.route('**/api/apply',route=>route.fulfill({status:409,contentType:'application/json',body:JSON.stringify({ok:false,error:{code:'REVISION_CONFLICT',message:'导出提交冲突（测试）'}})}),{times:1});
  let blockedDownloads=0;const blocked=()=>blockedDownloads++;page.on('download',blocked);
  await click('#header-export');await click('#export-svg-current');await idle();assert.match(await page.locator('#error-text').textContent(),/导出提交冲突/);assert.equal(await page.locator('#node-note').inputValue(),'导出前的内容草稿');assert.equal(blockedDownloads,0);page.off('download',blocked);await click('#error-dismiss');
  const current=(await download('export-svg-current')).toString();assert.match(current,/画布折叠内的叶子/);assert(!current.includes('第二画布'));assert.equal((await data()).document.sheets[0].root.children[0].note,'导出前的内容草稿');
  const svg=(await download('export-svg-all')).toString();assert.match(svg,/画布折叠内的叶子/);assert.match(svg,/第二画布/);assert.match(svg,/data:image\/png;base64,/);assert.match(svg,/交付总览/);assert.match(svg,/关联改名/);assert(!svg.includes('blob:'));
  const parsed=await page.evaluate(s=>new DOMParser().parseFromString(s,'image/svg+xml').querySelector('parsererror')?.textContent||null,svg);assert.equal(parsed,null);
  const partial=(await download('export-svg-selection')).toString();assert.match(partial,/画布折叠内的叶子/);assert(!partial.includes('电气方案'));assert(!partial.includes('第二画布'));
  for(const action of ['export-png-all','export-png-current','export-png-selection']){const png=await download(action);assert.deepEqual(png.subarray(0,8),Buffer.from([137,80,78,71,13,10,26,10]));const dims=await page.evaluate(async encoded=>{const image=new Image();image.src='data:image/png;base64,'+encoded;await image.decode();return [image.naturalWidth,image.naturalHeight];},png.toString('base64'));assert(dims.every(n=>n>0));}
  await page.locator('#node-note').fill('原生副本也包含内容草稿');const native=await download('export-xmind'),nativePath=path.join(temp,'导出草稿.xmind');await fs.writeFile(nativePath,native);const reopened=JSON.parse(execFileSync(exe,['tree',nativePath],{encoding:'utf8'}));assert(reopened.ok);assert.equal(reopened.data.document.sheets[0].root.children[0].note,'原生副本也包含内容草稿');
  assert((await data()).dirty);assert(ops.length>7&&ops.every(x=>Number.isInteger(x.expectedRevision)));assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
  for(const [width,height,left] of [[1600,1000,236],[1360,900,210]]){await page.setViewportSize({width,height});const dims=await page.evaluate(()=>['.workbench-header','.toolbar','.statusbar','#outline-panel','#format-panel'].map((s,i)=>document.querySelector(s).getBoundingClientRect()[i<3?'height':'width']));assert.deepEqual(dims,[64,52,44,left,280]);}
  if(process.env.XMIND_V3_SCREENSHOT)await page.screenshot({path:process.env.XMIND_V3_SCREENSHOT});
  console.log('PASS engine, authority/revisions, drafts, content, resource headers, objects, undo/redo, SVG/PNG, layout');
 }finally{if(browser)await browser.close();server.kill();}
})().catch(e=>{console.error(e);process.exitCode=1;});