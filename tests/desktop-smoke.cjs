const assert=require('node:assert/strict');
const fs=require('node:fs');
const os=require('node:os');
const path=require('node:path');
const net=require('node:net');
const {spawn,spawnSync}=require('node:child_process');
const {chromium}=require('@playwright/test');
const exe=process.env.XMIND_DESKTOP_EXE||path.resolve(__dirname,'../dist/XMind Lite.exe');
const scratch=fs.mkdtempSync(path.join(os.tmpdir(),'xmind-desktop-smoke-'));
const profile=path.join(scratch,'profile');
const source=path.join(scratch,'项目人员 中文 空格.xmind');
const other=path.join(scratch,'另一个 文件.xmind');
const processes=[];
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
let browser,page,child;
const errors=[];
function native(command,arg=''){const result=spawnSync('python',[path.join(__dirname,'desktop-native.py'),String(child.pid),command,arg],{encoding:'utf8',timeout:20000,windowsHide:true});assert.equal(result.status,0,result.stderr);return JSON.parse(result.stdout);}
async function wait(test,label,timeout=12000){const end=Date.now()+timeout;let value;while(Date.now()<end){value=await test();if(value)return value;await sleep(60);}throw Error('超时：'+label+' '+JSON.stringify(value));}
async function call(name,...args){return page.evaluate(async({name,args})=>{const {Call}=await import('/wails/runtime.js');return Call.ByName('xmindlite/internal/desktop.Bridge.'+name,...args);},{name,args});}
async function state(){return (await call('Ready')).state;}
async function idle(){await page.waitForFunction(()=>!document.querySelector('#app').inert&&!document.querySelector('#app').classList.contains('is-busy'));}
async function dialog(button){await wait(()=>native('list').find(d=>d.controls.some(c=>c.text===button)),'原生按钮 '+button);}
async function choose(button){await dialog(button);native('click',button);}
async function edit(title){await idle();await page.locator('#canvas-area').focus();await page.keyboard.press('F2');await page.locator('#title-input').fill(title);}
async function commit(title){await edit(title);await page.locator('#title-input').press('Enter');await wait(async()=>{const s=await state();return s.session?.document.sheets[0].root.title===title},'编辑提交');}
async function queue(kind,arg=''){return call('Queue',kind,arg);}
async function fileDialog(target){await wait(()=>native('list').find(d=>d.controls.some(c=>c.class==='Edit'&&c.visible)),'文件对话框');native(target?'filename':'cancelFile',target);}
async function launch(initial){
 const port=await new Promise(resolve=>{const s=net.createServer();s.listen(0,'127.0.0.1',()=>{const p=s.address().port;s.close(()=>resolve(p));});});
 child=spawn(exe,['--profile-dir',profile,...(initial?[initial]:[])],{env:{...process.env,XMIND_DESKTOP_DEBUG_PORT:String(port)},stdio:'ignore',windowsHide:false});processes.push(child);
 await wait(async()=>{try{return (await fetch('http://127.0.0.1:'+port+'/json/version')).ok}catch{return false}},'WebView2 调试入口');
 browser=await chromium.connectOverCDP('http://127.0.0.1:'+port);page=browser.contexts()[0].pages()[0];page.on('pageerror',e=>errors.push(e.message));
 await page.waitForSelector('#empty-new');await wait(async()=>{try{return (await state()).session||!initial}catch{return false}},'桌面加载');native('show');await idle();
}
async function repeat(file){const p=spawn(exe,['--profile-dir',profile,...(file?[file]:[])],{windowsHide:true,stdio:'ignore'});processes.push(p);await wait(()=>p.exitCode!==null,'第二实例退出');assert.equal(p.exitCode,0);}
async function inspectFile(name){const r=spawnSync(path.resolve(__dirname,'../dist/xmind-lite.exe'),['inspect',name],{encoding:'utf8',windowsHide:true});assert.equal(r.status,0,r.stderr);return JSON.parse(r.stdout).data;}
(async()=>{
 fs.copyFileSync(path.resolve(__dirname,'artifacts/v3-demo.xmind'),source);fs.copyFileSync(source,other);
 const original=fs.readFileSync(source);
 await launch(source);
 let s=await state();assert.equal(s.session.path,source);assert(s.session.canSave);assert.equal(s.session.document.sheets.length,3);
 const mainMetrics=native('metrics');assert.deepEqual(mainMetrics.listeners,[],'桌面进程监听了 TCP 端口');
 await page.screenshot({path:path.join(scratch,'1280.png')});
 native('resize','960,640');await wait(()=>page.evaluate(()=>innerWidth<1000),'最小窗口');await page.screenshot({path:path.join(scratch,'960.png')});
 const layout=await page.evaluate(()=>({scroll:document.documentElement.scrollWidth,width:innerWidth,buttons:[...document.querySelectorAll('#header-save,#header-export,#file-menu-button')].map(b=>({id:b.id,left:b.getBoundingClientRect().left,right:b.getBoundingClientRect().right}))}));assert(layout.scroll<=layout.width);assert(layout.buttons.every(b=>b.left>=0&&b.right<=layout.width));
 native('resize','1280,800');
 await edit('同文件草稿');await repeat(source);await idle();assert.equal(await page.locator('#title-input').inputValue(),'同文件草稿');
 await repeat();await idle();assert.equal(native('list').length,0,'无参数第二实例弹出对话框');
 await queue('open',other);await choose('取消');await idle();assert.equal((await state()).session.path,source);assert.equal(await page.locator('#title-input').inputValue(),'同文件草稿');
 await queue('open',other);await choose('保存');await wait(async()=> (await state()).session?.path===other,'保存后切换');await idle();
 assert.notDeepEqual(fs.readFileSync(source),original);await inspectFile(source);
 await commit('直接保存');await page.keyboard.press('Control+s');await wait(async()=> !(await state()).session.dirty,'Ctrl+S 实际保存');assert.equal(native('list').length,0);
 await edit('关闭时的草稿');native('close');await choose('取消');await idle();assert.equal(await page.locator('#title-input').inputValue(),'关闭时的草稿');
 native('close');await choose('保存');await wait(()=>child.exitCode!==null,'保存后关闭');await browser.close();browser=null;
 await launch(other);s=await state();assert.equal(s.session.document.sheets[0].root.title,'关闭时的草稿');assert(!s.session.dirty);
 await commit('CLI 冲突后保留');fs.copyFileSync(source,other);const external=fs.readFileSync(other);await page.keyboard.press('Control+s');await page.waitForFunction(()=>!document.querySelector('#error-banner').hidden);assert((await state()).session.dirty);assert.deepEqual(fs.readFileSync(other),external);
 const currentPid=child.pid;native('close');await choose('保存');await idle();assert.equal(child.pid,currentPid);assert(child.exitCode===null&&(await state()).session.dirty,'保存失败未保留窗口');assert.deepEqual(fs.readFileSync(other),external);
 const copy=path.join(scratch,'冲突后 副本.xmind');await page.keyboard.press('Control+Shift+s');await fileDialog(copy);await wait(async()=> (await state()).session?.path===copy,'冲突后另存副本');assert.deepEqual(fs.readFileSync(other),external);assert(!(await state()).session.dirty);
 await page.keyboard.press('Control+Shift+s');await fileDialog();await idle();assert.equal((await state()).session.path,copy);
 await page.locator('#header-export').click();await page.locator('#export-svg-current').click();const svg=path.join(scratch,'导出.svg');await fileDialog(svg);await wait(()=>fs.existsSync(svg),'SVG 实际落盘');assert(fs.readFileSync(svg,'utf8').includes('<svg'));await idle();
 await page.locator('#header-export').click();await page.locator('#export-png-current').click();const png=path.join(scratch,'导出.png');await fileDialog(png);await wait(()=>fs.existsSync(png),'PNG 实际落盘');assert.equal(fs.readFileSync(png).subarray(1,4).toString(),'PNG');await idle();
 await commit('崩溃恢复 内容');await sleep(1100);const beforeCrash=native('metrics');child.kill();await wait(()=>child.exitCode!==null||child.signalCode!==null,'崩溃模拟退出');await browser.close();browser=null;
 await launch(source);s=await state();assert(s.recoveries.some(r=>r.filename===path.basename(copy)));assert.equal(s.session.path,source,'恢复记录阻挡了新文件');
 await queue('close');await page.locator('#empty-state').waitFor({state:'visible'});await idle();await page.screenshot({path:path.join(scratch,'home-recovery.png')});assert(await page.locator('#desktop-recoveries').isVisible());await page.locator('#desktop-recovery-later').click();assert(!(await page.locator('#desktop-recoveries').isVisible()));assert((await state()).recoveries.length>0);await queue('open',source);await wait(async()=> (await state()).session?.path===source,'稍后恢复后打开文件');await idle();
 const recovery=s.recoveries.find(r=>r.filename===path.basename(copy));await queue('restore',recovery.id);await wait(async()=> (await state()).session?.document.sheets[0].root.title==='崩溃恢复 内容','恢复内容');await idle();s=await state();assert(!s.session.canSave&&s.session.dirty&&s.session.path==='');
 native('close');await choose('保存');await fileDialog();await idle();assert(child.exitCode===null&&(await state()).session.dirty,'取消保存未保留窗口');
 native('close');await choose('不保存');await wait(()=>child.exitCode!==null,'不保存退出');await browser.close();browser=null;
 assert.deepEqual(errors,[],'WebView2 JavaScript 错误');
 console.log(JSON.stringify({ok:true,checks:['真实 WebView2 窗口','960 最小窗口','中文空格路径','单实例同文件保留草稿','无参数重复启动激活','保存/取消/不保存关闭','Ctrl+S 写盘','CLI 冲突与另存副本','取消另存为','保存失败关闭留在窗口','恢复稍后处理','SVG/PNG 原生导出','崩溃恢复不挡新文件','恢复后首次保存取消留在窗口'],memory:{opened:mainMetrics,edited:beforeCrash},screenshots:process.env.XMIND_KEEP_SHOTS?scratch:undefined},null,2));
 if(process.env.XMIND_KEEP_SHOTS)console.log('Screenshots: '+scratch);
})().catch(async e=>{console.error(e);try{console.error('dialogs',native('list'));console.error('ui',await page.evaluate(()=>({inert:document.querySelector('#app').inert,error:document.querySelector('#error-text').textContent,draft:document.querySelector('#title-input').value,hidden:document.querySelector('#title-input').hidden})));console.error('errors',errors);}catch{}process.exitCode=1;}).finally(async()=>{
 for(const p of processes)if(p.exitCode===null)p.kill();
 if(browser)await browser.close().catch(()=>{});
 await sleep(600);
 if(!process.env.XMIND_KEEP_SHOTS)fs.rmSync(scratch,{recursive:true,force:true,maxRetries:20,retryDelay:100});
});
