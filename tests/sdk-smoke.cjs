/* Independent modern XMind schema/SDK integration; development dependencies only. */
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const {execFileSync}=require('node:child_process');
const base=process.env.XMIND_TEST_MODULES || 'C:/Users/WJZN/AppData/Local/Temp/xmind-lite-browser-test/node_modules';
const sdk=require(path.join(base,'xmind')),model=require(path.join(base,'xmind-model')),Zip=require(path.join(base,'jszip'));
const project=path.resolve(__dirname,'..'),out=path.join(__dirname,'artifacts');fs.mkdirSync(out,{recursive:true});
const exe=path.join(project,'dist','xmind-lite.exe');
function cli(args){return JSON.parse(execFileSync(exe,args,{encoding:'utf8'})).data;}
(async()=>{
 const w=new sdk.Workbook();const sheets=w.createSheets([{s:'官方 SDK 生成',t:'兼容性验证'},{s:'保留画布',t:'不应被修改'}]);
 const topic=new sdk.Topic({sheet:w.getSheet(sheets[0].id)});
 topic.add({title:'中文节点',customId:'sdk-child'});
 const childId=topic.cid('中文节点',{customId:'sdk-child'});
 topic.on(childId).note('备注应保持原样').marker(new sdk.Marker().priority('1'));
 assert.equal(w.validate().status,true);
 const zipper=new sdk.Zipper({path:out,workbook:w,filename:'sdk-fixture'});assert(await zipper.save());
 const input=path.join(out,'sdk-fixture.xmind'),target=path.join(out,'sdk-revised.xmind');
 if(fs.existsSync(target))fs.unlinkSync(target);
 const initial=fs.readFileSync(input);const original=await Zip.loadAsync(initial,{checkCRC32:true});const sheetsBefore=JSON.parse(await original.file('content.json').async('string'));
 const info=cli(['inspect',input]);assert.equal(info.sheets.length,2);
 cli(['update',input,'--id',childId,'--title','AI 编辑完成','--output',target]);
 assert.deepEqual(fs.readFileSync(input),initial);
 const after=await Zip.loadAsync(fs.readFileSync(target),{checkCRC32:true});const result=JSON.parse(await after.file('content.json').async('string'));
 assert.equal(model.validator(result).status,true);
 assert.deepEqual(result[1],sheetsBefore[1]);
 const oldChild=sheetsBefore[0].rootTopic.children.attached[0],newChild=result[0].rootTopic.children.attached[0];
 assert.equal(newChild.title,'AI 编辑完成');newChild.title=oldChild.title;assert.deepEqual(newChild,oldChild);
 for(const [name,entry] of Object.entries(original.files))if(name!=='content.json'&&!entry.dir)assert.deepEqual(await after.file(name).async('nodebuffer'),await entry.async('nodebuffer'));
 for(const name of ['研发计划.xmind','browser-export.xmind','v2-demo.xmind','v2-browser-export.xmind']){
  const z=await Zip.loadAsync(fs.readFileSync(path.join(out,name)),{checkCRC32:true});const body=JSON.parse(await z.file('content.json').async('string'));const validation=model.validator(body);assert.equal(validation.status,true,JSON.stringify(validation.errors));
 }
 const report={ok:true,checks:['official-sdk-input','two-sheets','CLI-title-update','notes-markers-preserved','unedited-sheet-preserved','original-archive-unchanged','resources-preserved','official-model-validation-of-new-and-edited-files'],nativeXMindAppTested:false};
 fs.writeFileSync(path.join(out,'sdk-results.json'),JSON.stringify(report,null,2));console.log(JSON.stringify(report));
})().catch(e=>{console.error(e);process.exitCode=1;});
