/* Integration test; development-only Playwright. No production dependencies. */
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const {spawn, execFileSync} = require('node:child_process');
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const project = path.resolve(__dirname,'..');
const output = path.join(__dirname,'artifacts');
fs.mkdirSync(output,{recursive:true});
const exe = path.join(project,'dist','xmind-lite.exe');
function cli(args) {return JSON.parse(execFileSync(exe,args,{encoding:'utf8'})).data;}
const input = path.join(output,'研发计划.xmind');
if (fs.existsSync(input)) fs.unlinkSync(input);
cli(['new','--title','研发项目计划','--output',input]);
let tree=cli(['tree',input]).document, root=tree.sheets[0].root.id;
const ops = [
 {op:'add',id:'requirements',parent:root,title:'需求与目标'},
 {op:'add',id:'r1',parent:'requirements',title:'明确核心任务与验收边界'},
 {op:'add',id:'r2',parent:'requirements',title:'保持轻量，文件留在本机'},
 {op:'add',id:'implementation',parent:root,title:'实现与交付'},
 {op:'add',id:'i1',parent:'implementation',title:'AI 命令行 · 批量编辑'},
 {op:'add',id:'i2',parent:'implementation',title:'图形编辑 · 导入与导出'},
 {op:'add',id:'validation',parent:root,title:'风险与验证'},
 {op:'add',id:'v1',parent:'validation',title:'异常保护与文件完整性'},
 {op:'add',id:'v2',parent:'validation',title:'中文、长标题与多画布'}
];
const patch=path.join(output,'demo-patch.json');fs.writeFileSync(patch,JSON.stringify({operations:ops}));
cli(['apply',input,'--patch',patch,'--in-place']);
execFileSync('python',['-c',`import zipfile,json,sys,pathlib
p=pathlib.Path(sys.argv[1])
with zipfile.ZipFile(p/'legacy.xmind','w') as z:z.writestr('content.xml','<xmap-content/>')
with zipfile.ZipFile(p/'研发计划.xmind') as z: entries={i.filename:z.read(i) for i in z.infolist()}
s=json.loads(entries['content.json']);s[0]['relationships']=[{'id':'rel','end1Id':s[0]['rootTopic']['id'],'end2Id':'validation'}]
s.append({'id':'sheet2','class':'sheet','title':'第二画布','rootTopic':{'id':'second-root','title':'独立画布','children':{'attached':[]}}})
entries['content.json']=json.dumps(s,ensure_ascii=False).encode()
with zipfile.ZipFile(p/'complex.xmind','w') as z:
 for n,b in entries.items():z.writestr(n,b)
`,output],{encoding:'utf8'});
const child=spawn(exe,['gui','--no-browser'],{cwd:project,stdio:['ignore','pipe','pipe']});
let stderr=''; let browser;
async function address() {
 return await new Promise((resolve,reject)=>{
  const timer=setTimeout(()=>reject(new Error('GUI startup timed out: '+stderr)),10000);
  child.stderr.on('data',chunk=>{stderr+=chunk;const m=stderr.match(/http:\/\/127\.0\.0\.1:\d+\//);if(m){clearTimeout(timer);resolve(m[0]);}});
  child.on('error',reject);child.on('exit',code=>{if(!stderr.includes('http:'))reject(new Error('Server exit '+code+stderr));});
 });
}
(async()=>{
 const url=await address();
 browser=await chromium.launch({headless:true,executablePath:process.env.CHROME_PATH || 'C:/Program Files/Google/Chrome/Application/chrome.exe'});
 const context=await browser.newContext({viewport:{width:1360,height:820},acceptDownloads:true});
 const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
 await page.goto(url);await page.waitForSelector('#empty-state:not([hidden])');
 assert(await page.locator('#export-button').isDisabled());
 await page.screenshot({path:path.join(output,'01-empty.png')});
 async function session(){return await page.evaluate(async()=>{const t=document.querySelector('meta[name=xmind-token]').content;return (await (await fetch('/api/document',{headers:{'X-XMind-Token':t}})).json()).data;});}
 async function waitIdle(){await page.waitForFunction(()=>document.getElementById('loading').hidden);}
 async function fillDialog(value){await page.locator('#text-dialog').waitFor({state:'visible'});await page.locator('#title-input').fill(value);await page.locator('#text-form button[type=submit]').click();await page.locator('#text-dialog').waitFor({state:'hidden'});await waitIdle();}
 async function openFile(file,discard=false){await page.locator('#file-input').setInputFiles(file);if(discard){await page.locator('#confirm-dialog').waitFor({state:'visible'});await page.locator('#confirm-submit').click();}await waitIdle();}
 await openFile(input);await page.locator('.node').first().waitFor();assert.equal((await session()).document.sheets[0].root.title,'研发项目计划');
 for(const [name,width,height] of [['02-desktop',1360,820],['03-narrow',900,700],['04-small',560,760]]){
  await page.setViewportSize({width,height});await page.locator('#fit-button').click();await page.screenshot({path:path.join(output,name+'.png')});
  const bounds=await page.evaluate(()=>({body:document.body.scrollWidth,viewport:innerWidth}));assert(bounds.body<=bounds.viewport,JSON.stringify(bounds));
 }
 await page.setViewportSize({width:1360,height:820});await page.locator('#fit-button').click();
 await page.locator('.node.root').dblclick();await fillDialog('研发项目计划 · 轻量可靠的 XMind 编辑与 AI 自动化');
 assert.equal((await session()).document.sheets[0].root.title,'研发项目计划 · 轻量可靠的 XMind 编辑与 AI 自动化');
 await page.locator('.node.selected').focus();await page.keyboard.press('Tab');await fillDialog('<img src=x onerror=alert(1)> 中文节点 🚀');
 let s=await session();const added=s.document.sheets[0].root.children.at(-1);assert(added.title.startsWith('<img'));assert.equal(await page.locator('svg img').count(),0);
 await page.locator('#undo-button').click();await waitIdle();assert.equal((await session()).document.sheets[0].root.children.length,3);
 await page.locator('#redo-button').click();await waitIdle();assert.equal((await session()).document.sheets[0].root.children.length,4);
 await page.locator('.node').filter({hasText:added.title}).click();
 await page.locator('#move-button').click();await page.locator('#move-parent').selectOption('validation');await page.locator('#move-position').selectOption('0');await page.locator('#move-form button[type=submit]').click();await waitIdle();
 s=await session();assert.equal(s.document.sheets[0].root.children[2].children[0].id,added.id);
 await page.locator('#delete-button').click();await page.locator('#confirm-submit').click();await waitIdle();assert.equal((await session()).document.sheets[0].root.children[2].children.length,2);
 await page.locator('#undo-button').click();await waitIdle();
 await page.locator('.node.root').click();const revision=(await session()).revision;await page.locator('#collapse-button').click();assert.equal(await page.locator('.node').count(),1);assert.equal((await session()).revision,revision);await page.locator('#collapse-button').click();
 const transform=await page.locator('#viewport').getAttribute('transform');await page.locator('#zoom-in').click();assert.notEqual(await page.locator('#viewport').getAttribute('transform'),transform);await page.locator('#fit-button').click();
 const dlPromise=page.waitForEvent('download');await page.locator('#export-button').click();const download=await dlPromise;const exported=path.join(output,'browser-export.xmind');await download.saveAs(exported);await waitIdle();
 assert.equal(cli(['tree',exported]).document.sheets[0].root.title,s.document.sheets[0].root.title);assert((await session()).dirty);
 await page.screenshot({path:path.join(output,'05-edited.png')});
 await page.locator('#new-button').click();await page.locator('#confirm-dialog').waitFor({state:'visible'});await page.locator('#confirm-cancel').click();assert.equal((await session()).revision,revision);
 await openFile(path.join(output,'legacy.xmind'),true);await page.locator('#error-banner').waitFor({state:'visible'});assert((await page.locator('#error-text').innerText()).includes('LEGACY_FORMAT'));assert.equal((await session()).document.sheets[0].root.id,root);
 await page.screenshot({path:path.join(output,'06-legacy-error.png')});
 await openFile(path.join(output,'complex.xmind'),true);await page.waitForFunction(()=>document.getElementById('add-button').disabled);assert(await page.locator('#add-button').isDisabled());assert(!await page.locator('#edit-button').isDisabled());
 await page.screenshot({path:path.join(output,'07-complex.png')});
 await page.locator('#sheet-select').selectOption('sheet2');assert(!await page.locator('#add-button').isDisabled());
 await page.locator('#add-button').click();await fillDialog('第二画布上的新节点');assert.equal((await session()).document.sheets[1].root.children[0].title,'第二画布上的新节点');
 assert.deepEqual(errors,[]);
 await page.locator('#exit-button').click();await page.locator('#confirm-submit').click();await page.waitForFunction(()=>document.getElementById('exit-button').disabled);
 await browser.close();browser=null;
 const result={ok:true,checks:['empty','file-open','3-viewports','rename','keyboard-add','safe-text','undo-redo','move','delete','presentation-only-collapse','zoom','download-roundtrip','dirty-protection','legacy-preserves-session','complex-readonly','multi-sheet','shutdown'],screenshots:7};
 fs.writeFileSync(path.join(output,'browser-results.json'),JSON.stringify(result,null,2));console.log(JSON.stringify(result));
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();if(child.exitCode===null)child.kill();});
