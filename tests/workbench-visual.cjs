const fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {spawn,execFileSync}=require('node:child_process');
const {chromium}=require('playwright');
const root=path.resolve(__dirname,'..'),exe=path.join(root,'dist/xmind-lite.exe'),scratch=fs.mkdtempSync(path.join(os.tmpdir(),'xmind-visual-'));
const cli=(args,input)=>{const e=JSON.parse(execFileSync(exe,args,{input,encoding:'utf8'}));if(!e.ok)throw Error(JSON.stringify(e.error));return e.data;};
(async()=>{
 const sample=path.join(scratch,'产品研发计划.xmind');cli(['new','--title','产品研发计划','--output',sample]);
 let doc=cli(['tree',sample]).document,sid=doc.sheets[0].id,rid=doc.sheets[0].root.id;
 const ops=[{op:'sheet-update',id:sid,title:'研发总览'}];
 const branches=[['dev','设计与开发',['机械结构','电气方案','控制软件'],'#edf3ff','#3667b8','#c5d6f5','#a4badf'],['req','需求与目标',['使用场景','技术指标','项目里程碑'],'#fbf5ea','#806533','#e9d9bc','#ceb187'],['test','测试与验证',['联调验证','可靠性测试','问题闭环'],'#eaf5ef','#3e826d','#c8dfd4','#8fbdaf'],['ship','交付与验收',['技术资料','客户验收','交付归档'],'#f4f1f8','#776292','#dcd5e8','#b0a4cb']];
 for(const [id,title,children,fill,text,border,line] of branches){ops.push({op:'add',id,parent:rid,title},{op:'format',id,style:{fontSize:15,width:156,fillColor:fill,textColor:text,borderColor:border,lineColor:line}});children.forEach((title,i)=>ops.push({op:'add',id:id+'-'+i,parent:id,title},{op:'format',id:id+'-'+i,style:{fontSize:14,bold:false,width:120,lineColor:line}}));}
 ops.push({op:'content',id:'dev',content:{note:'完成机械、电气与控制软件方案，评审通过后进入样机联调。',href:'https://example.com/spec',labels:['研发','方案评审']}},{op:'relationship-add',id:'link',parent:sid,content:{from:'dev-2',to:'test-0',title:'联调依赖'}},{op:'boundary-add',id:'phase',parent:'test',content:{start:0,end:2,title:'验证阶段'}},{op:'sheet-add',id:'issues',title:'问题清单'},{op:'sheet-add',id:'delivery',title:'交付计划'});
 const patched=path.join(scratch,'产品研发计划-编辑.xmind');cli(['apply',sample,'--output',patched],JSON.stringify(ops));
 const server=spawn(exe,['gui','--no-browser','--profile-dir',path.join(scratch,'profile')],{stdio:['ignore','pipe','pipe'],windowsHide:true});let browser;
 try{
  const url=await new Promise((resolve,reject)=>{let log='';const t=setTimeout(()=>reject(Error(log)),10000);server.stderr.on('data',b=>{log+=b;const m=log.match(/http:\/\/127\.0\.0\.1:\d+\//);if(m){clearTimeout(t);resolve(m[0]);}});server.on('error',reject);});
  browser=await chromium.launch({headless:true,channel:'chrome'});const page=await browser.newPage({viewport:{width:1600,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(url);await page.waitForFunction(()=>document.getElementById('loading').hidden);await page.locator('#file-input').setInputFiles(patched);await page.waitForSelector('.node[data-id=dev]');await page.locator('.node[data-id=dev]').click();await page.locator('[data-inspector=all]').click();await page.locator('#fit-button').click();await page.waitForTimeout(150);
  fs.mkdirSync(path.join(root,'outputs'),{recursive:true});
  for(const [width,height]of [[1600,1000],[1360,900],[900,700],[560,760]]){await page.setViewportSize({width,height});await page.locator('#fit-button').click();await page.waitForTimeout(120);await page.screenshot({path:path.join(root,'outputs',`workbench-actual-${width}x${height}.png`)});}
  if(errors.length)throw Error(errors.join('\n'));fs.mkdirSync(path.join(root,'tests','artifacts'),{recursive:true});fs.copyFileSync(patched,path.join(root,'tests','artifacts','v3-demo.xmind'));console.log(JSON.stringify({screenshots:4,scratch}));
 }finally{if(browser)await browser.close();server.kill();}
})().catch(e=>{console.error(e);process.exitCode=1;});
