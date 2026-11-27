import {indexTree,descendants,topSelection,connectorPath} from './graph.js';
const NS='http://www.w3.org/2000/svg', IMAGE_TYPES=new Set(['image/png','image/jpeg','image/gif']);
const s=(tag,attrs={})=>{const el=document.createElementNS(NS,tag);for(const [k,v] of Object.entries(attrs))el.setAttribute(k,String(v));return el;};
const elem=(tag,text)=>{const e=document.createElement(tag);if(text!==undefined)e.textContent=text;return e;};
const button=(text,fn)=>{const b=elem('button',text);b.type='button';b.addEventListener('click',fn);return b;};
const text=(value,attrs)=>{const t=s('text',attrs);t.textContent=value;return t;};
const dataURL=blob=>new Promise((resolve,reject)=>{const reader=new FileReader();reader.onload=()=>resolve(reader.result);reader.onerror=()=>reject(Error('无法读取图片数据。'));reader.readAsDataURL(blob);});
async function decode(url){const img=new Image();img.src=url;await img.decode();return img;}
export function safeLink(value){if(!value)return null;try{const url=new URL(value);return /^https?:$/.test(url.protocol)?url.href:null;}catch{return null;}}
export function createResources(request,change,error){
  const cache=new Map();let generation=0;
  function release(name,item){item.controller.abort();if(item.url)URL.revokeObjectURL(item.url);cache.delete(name);}
  function sync(sheets){const used=new Set();for(const sheet of sheets)for(const {node} of indexTree(sheet.root).values())if(node.image?.resource)used.add(node.image.resource);for(const [name,item] of cache)if(!used.has(name))release(name,item);}
  function get(name){if(cache.has(name))return cache.get(name);const gen=generation,controller=new AbortController(),item={url:null,blob:null,error:null,controller};cache.set(name,item);
    item.ready=(async()=>{try{const response=await request(name,controller.signal),blob=await response.blob();if(!IMAGE_TYPES.has(blob.type))throw Error('资源格式不是受支持的 PNG、JPEG 或 GIF');if(cache.get(name)!==item)return item;item.url=URL.createObjectURL(blob);await decode(item.url);if(cache.get(name)!==item)return item;item.blob=blob;}catch(e){if(gen!==generation||controller.signal.aborted)return item;if(item.url)URL.revokeObjectURL(item.url);item.url=null;item.error=e;error('图片资源加载失败：'+name+'。'+e.message);}if(gen===generation)change();return item;})();return item;
  }
  return {get,sync,reset(){generation++;for(const [name,item] of cache)release(name,item);}};
}
export function rangeSelection(entries,selection){const a=[...selection].map(id=>entries.get(id));if(!a.length||a.some(n=>!n?.parent||n.parent!==a[0].parent))return null;a.sort((x,y)=>x.index-y.index);if(a.some((x,i)=>x.index!==a[0].index+i))return null;return {parent:a[0].parent,start:a[0].index,end:a.at(-1).index};}
const kinds={relationship:['relationships','关联线'],boundary:['boundaries','外框'],summary:['summaries','概要']};
export function createContent({$,sheet,view,entries,busy,revision,mutate,invoke,showError,promptText,confirmAction,resources,onDraft,showPanel}){
  const host=$('inspector-content'),style=$('inspector-style'),quick=$('inspector-quick-style'),drafts=new Map(),objectDrafts=new Map();let filter='all',id=null,version=-1,objectId=null;
  const identity=()=>view().selected.size===1?[...view().selected][0]:null;
  const note=elem('textarea'),labels=elem('input'),href=elem('input');note.id='node-note';note.rows=3;note.placeholder='输入备注';labels.id='node-labels';labels.placeholder='输入标签，使用逗号分隔';href.id='node-href';href.placeholder='https://…';href.inputMode='url';
  const save=button('应用内容',()=>invoke(()=>commit()));save.id='apply-content';
  const discard=button('放弃草稿',()=>{drafts.delete(id);version=-1;update();onDraft();});discard.id='discard-content';
  const contentActions=elem('div');contentActions.className='inline-controls content-apply';contentActions.append(save,discard);
  const link=elem('a','打开链接 ↗');link.target='_blank';link.rel='noopener noreferrer';
  const imgBlock=elem('div'),img=elem('img');img.className='resource-thumb';img.alt='主题图片预览';const imgState=elem('span');imgState.setAttribute('role','status');imgBlock.className='asset-row';imgBlock.append(img,imgState);
  const choose=button('选择图片…',()=>invoke(chooseImage));choose.id='choose-image';const remove=button('移除图片',()=>invoke(()=>mutate([{op:'content',id,content:{image:null}}])));remove.id='remove-image';
  const imageActions=elem('div');imageActions.className='inline-controls';imageActions.append(choose,remove);
  const objectList=elem('div');objectList.id='object-list';const fields=elem('div');
  const section=(title,...children)=>{const w=elem('section');w.className='content-section';w.append(elem('h3',title),...children);return w;};
  for(const [key,label,control] of [['note','备注',note],['labels','标签',labels],['href','链接',href]]){control.setAttribute('aria-label',label);control.addEventListener('input',()=>{if(id)drafts.set(id,{...drafts.get(id),[key]:control.value});updateButtons();onDraft();});}
  fields.append(section('备注',note),section('标签',labels),section('超链接',href,link),section('图片与附件',imgBlock,imageActions));
  host.append(fields,contentActions,section('关联线、概要与外框',objectList));
  function setFilter(value){filter=value;style.hidden=filter!=='style';quick.hidden=filter!=='all';host.hidden=filter==='style';for(const b of $('inspector-tabs').querySelectorAll('button'))b.setAttribute('aria-pressed',String(b.dataset.inspector===value));}
  for(const b of $('inspector-tabs').querySelectorAll('button'))b.addEventListener('click',()=>setFilter(b.dataset.inspector));
  function updateButtons(){const locked=!id||busy();for(const x of [note,labels,href,choose])x.disabled=locked;save.disabled=locked||!drafts.has(id);discard.hidden=!drafts.has(id);discard.disabled=locked;remove.disabled=locked;}
  function currentTitle(n){return n?.title||'（无标题）';}
  function update(){const next=identity(),v=revision(),node=entries().get(next)?.node;
    if(next!==id||v!==version){id=next;version=v;const d=drafts.get(id);note.value=d?.note??node?.note??'';labels.value=d?.labels??(node?.labels||[]).join('，');href.value=d?.href??node?.href??'';}
    fields.hidden=!id;contentActions.hidden=!id;const url=safeLink(node?.href);link.hidden=!url;if(url)link.href=url;else link.removeAttribute('href');
    const image=node?.image;imgBlock.hidden=!image;remove.hidden=!image;
    if(image){const resource=resources.get(image.resource);img.hidden=!resource.blob;if(resource.blob&&img.getAttribute('src')!==resource.url)img.src=resource.url;else if(!resource.blob)img.removeAttribute('src');imgState.textContent=resource.error?'图片加载失败':resource.blob?'图片 · '+image.width+' × '+image.height:'正在读取图片…';}else img.removeAttribute('src');
    updateButtons();updateObjects();
  }
  function operation(id){const d=drafts.get(id),content={};if(d.href!==undefined){content.href=d.href.trim();if(content.href&&!safeLink(content.href))throw Error('超链接仅支持完整的 HTTP 或 HTTPS 地址。');}if(d.note!==undefined)content.note=d.note;if(d.labels!==undefined)content.labels=[...new Set(d.labels.split(/[,，\n]/).map(x=>x.trim()).filter(Boolean))];return {op:'content',id,content};}
  async function commit(all=false){if(all&&objectDrafts.size){showError('有未应用的对象名称草稿。请在属性栏完成编辑或放弃该草稿，再保存。');return false;}const ids=all?[...drafts.keys()]:drafts.has(id)?[id]:[];if(!ids.length)return true;const sent=ids.map(id=>[id,drafts.get(id)]),ok=await mutate(ids.map(operation));if(ok){for(const [key,draft] of sent)if(drafts.get(key)===draft)drafts.delete(key);version=-1;}update();onDraft();return !!ok;}
  let imageTarget=null;
  function chooseImage(){if(!identity()||busy())return;imageTarget={id:identity(),rev:revision()};$('image-input').click();}
  $('image-input').addEventListener('change',()=>{const file=$('image-input').files[0],target=imageTarget;$('image-input').value='';imageTarget=null;if(!file||!target)return;invoke(async()=>{
    if(file.size>8*1024*1024||!IMAGE_TYPES.has(file.type))throw Error('仅支持不超过 8 MiB 的 PNG、JPEG 或 GIF 单张图片。');
    const sig=new Uint8Array(await file.slice(0,8).arrayBuffer());const mime=sig[0]===137&&sig[1]===80&&sig[2]===78&&sig[3]===71?'image/png':sig[0]===255&&sig[1]===216&&sig[2]===255?'image/jpeg':String.fromCharCode(...sig.slice(0,6)).match(/^GIF8[79]a$/)?'image/gif':null;
    if(mime!==file.type)throw Error('图片文件的内容与格式不符，未导入。');
    let decoded,data;try{data=await dataURL(file);decoded=await decode(data);}catch{throw Error('图片无法解码，未导入。');}
    if(target.rev!==revision()||!entries().has(target.id))throw Error('选择图片期间文档已改变，请重新选择。');
    const w=decoded.naturalWidth,h=decoded.naturalHeight,factor=Math.min(1,240/w,170/h);
    if(!w||!h)throw Error('图片没有有效尺寸。');
    const ok=await mutate([{op:'content',id:target.id,content:{image:{data,width:Math.max(1,Math.round(w*factor)),height:Math.max(1,Math.round(h*factor))}}}]);if(ok){showPanel();setFilter('content');}
  });});
  function openObjects(target=null){objectId=target;setFilter('content');updateObjects();(target?Array.from(objectList.children).find(row=>row.dataset.objectId===target):objectList)?.scrollIntoView({block:'nearest'});}
  let objectKey='';
  function updateObjects(){const current=sheet(),key=JSON.stringify([current?.id,version,busy(),objectId]);if(key===objectKey)return;objectKey=key;objectList.replaceChildren();
    for(const [kind,[prop,label]] of Object.entries(kinds))for(const o of current?.[prop]||[]){const row=elem('div');row.className='object-row';row.dataset.objectId=o.id;row.classList.toggle('active',objectId===o.id);
      const title=elem('strong',o.title||label),description=elem('small',kind==='relationship'?currentTitle(entries().get(o.from)?.node)+' → '+currentTitle(entries().get(o.to)?.node):currentTitle(entries().get(o.parent)?.node)+' · '+(o.start+1)+'–'+(o.end+1));
      const draft=objectDrafts.get(o.id);const edit=button(draft===undefined?'改文字':'继续编辑',()=>invoke(async()=>{const title=await promptText('编辑'+label,'输入名称（可留空）',objectDrafts.get(o.id)??o.title??'',false);if(title===null)return;objectDrafts.set(o.id,title);const ok=await mutate([{op:kind+'-update',id:o.id,content:{title}}]);if(ok)objectDrafts.delete(o.id);objectKey='';updateObjects();onDraft();}));
      const del=button('删除',()=>invoke(async()=>{if(await confirmAction('删除'+label+'？','此操作可撤销。','删除')==='yes'&&await mutate([{op:kind+'-delete',id:o.id}])){objectDrafts.delete(o.id);onDraft();}}));edit.disabled=del.disabled=busy();edit.dataset.objectEdit=del.dataset.objectDelete=o.id;
      const bar=elem('div');bar.className='inline-controls';bar.append(edit,del);if(draft!==undefined){const abandon=button('放弃草稿',()=>{objectDrafts.delete(o.id);objectKey='';updateObjects();onDraft();});abandon.disabled=busy();bar.append(abandon);}row.append(title,description,bar);objectList.append(row);}
    if(!objectList.children.length)objectList.append(elem('small','当前画布没有关联线、概要或外框。'));
  }
  async function createRange(kind){const range=rangeSelection(entries(),view().selected);if(!range){showError('请选择连续的同级分支（不能选中心主题）。');return;}const label=kinds[kind][1],title=await promptText('新建'+label,'输入名称（可留空）',label,false);if(title===null)return;const id=crypto.randomUUID(),ok=await mutate([{op:kind+'-add',id,parent:range.parent,content:{start:range.start,end:range.end,title}}]);if(ok){showPanel();openObjects(id);}}
  async function pickTarget(from){const d=elem('dialog'),f=elem('form');d.setAttribute('aria-label','选择关联终点');f.method='dialog';const label=elem('label','关联到');const select=elem('select');select.id='relationship-target';select.setAttribute('aria-label','关联到');for(const e of entries().values())if(e.node.id!==from){const o=elem('option','　'.repeat(Math.min(e.depth,6))+currentTitle(e.node));o.value=e.node.id;select.append(o);}if(!select.options.length){showError('至少需要两个主题才能建立关联线。');return null;}
    const cancel=button('取消',()=>d.close()),submit=elem('button','下一步');submit.type='submit';submit.className='primary';const actions=elem('div');actions.className='dialog-actions';actions.append(cancel,submit);label.append(select);f.append(elem('h2','选择关联终点'),label,actions);d.append(f);document.body.append(d);let target=null;f.addEventListener('submit',()=>{target=select.value;});const result=new Promise(resolve=>d.addEventListener('close',()=>{d.remove();resolve(target);},{once:true}));d.showModal();return result;
  }
  async function createRelationship(){const [from,target]=view().selected;if(!from)return;const to=target||await pickTarget(from);if(!to||from===to)return;const title=await promptText('新建关联线','输入名称（可留空）','',false);if(title===null)return;const id=crypto.randomUUID(),ok=await mutate([{op:'relationship-add',id,parent:sheet().id,content:{from,to,title}}]);if(ok){showPanel();openObjects(id);}}
  return {update,commit,setFilter,hasDraft:()=>drafts.size>0||objectDrafts.size>0,reset(){drafts.clear();objectDrafts.clear();id=null;version=-1;objectId=null;objectKey='';setFilter('all');},chooseImage,createRange,createRelationship,openObjects};
}

export function imageSize(node,width){const i=node.image;if(!i?.resource||!(i.width>0&&i.height>0))return null;const factor=Math.min(1,(width-24)/i.width,170/i.height);return {w:i.width*factor,h:i.height*factor};}
export function drawTopicContent(g,n,resources,embedded=null){const size=imageSize(n.node,n.w);if(size){const r=n.node.image.resource,url=embedded?embedded.get(r):resources.get(r).blob&&resources.get(r).url;if(url)g.append(s('image',{href:url,x:(n.w-size.w)/2,y:10,width:size.w,height:size.h}));}
  if(n.node.note||n.node.href||n.node.labels?.length){const glyph=n.node.note?'▤':n.node.href?'↗':'#';g.append(text(glyph,{x:n.w-9,y:n.h-8,'text-anchor':'end','font-size':10,fill:n.style.textColor,opacity:.7}));}
}
function drawBranchObjects(sheet,layout){const results=[];for(const [kind,prop] of [['boundary','boundaries'],['summary','summaries']])for(const o of sheet[prop]||[]){const p=layout.byId.get(o.parent);if(!p)continue;const siblings=(p.node.children||[]).slice(o.start,o.end+1).map(n=>layout.byId.get(n.id)).filter(Boolean);if(!siblings.length)continue;const wanted=new Set(siblings.map(n=>n.id));let left=Infinity,top=Infinity,right=-Infinity,bottom=-Infinity;
    for(const n of layout.nodes){if(!wanted.has(n.id)&&!wanted.has(n.parent))continue;wanted.add(n.id);left=Math.min(left,n.x);top=Math.min(top,n.y);right=Math.max(right,n.x+n.w);bottom=Math.max(bottom,n.y+n.h);}results.push({kind,o,left,top,right,bottom,dir:siblings.every(n=>n.dir===-1)?-1:1});}return results;}
export function drawObjects(container,sheet,layout,{layer,interactive=false}={}){
  if(layer==='behind')for(const {kind,o,left,top,right,bottom,dir} of drawBranchObjects(sheet,layout)){
    const g=s('g',interactive?{class:'graph-object','data-object-id':o.id,tabindex:0,role:'button','aria-label':(o.title||kinds[kind][1])+' · 管理对象'}:{});
    if(kind==='boundary'){g.append(s('rect',{x:left-15,y:top-23,width:right-left+30,height:bottom-top+36,rx:10,fill:'#e7f5f0','fill-opacity':.58,stroke:'#78aa9c','stroke-dasharray':'5 4',class:'object-shape'}));g.append(text(o.title||'外框',{x:left-7,y:top-7,fill:'#3d7468','font-size':12}));}
    else{const x=dir===-1?left-13:right+13,mid=(top+bottom)/2;g.append(s('path',{d:'M'+x+','+top+' Q'+(x+dir*30)+','+mid+' '+x+','+bottom,stroke:'#8299c1','stroke-width':2,fill:'none',class:'object-shape'}));g.append(text(o.title||'概要',{x:x+dir*20,y:mid+4,fill:'#365686','text-anchor':dir===-1?'end':'start','font-size':13}));}container.append(g);
  }
  if(layer==='front')for(const o of sheet.relationships||[]){const a=layout.byId.get(o.from),b=layout.byId.get(o.to);if(!a||!b)continue;const ax=a.x+a.w/2,ay=a.y+a.h/2,bx=b.x+b.w/2,by=b.y+b.h/2,dx=bx-ax,dy=by-ay,ar=1/Math.max(Math.abs(dx)/(a.w/2+4),Math.abs(dy)/(a.h/2+4),1),br=1/Math.max(Math.abs(dx)/(b.w/2+4),Math.abs(dy)/(b.h/2+4),1);
    const x=ax+dx*ar,y=ay+dy*ar,u=bx-dx*br,v=by-dy*br,k=Math.min(45,Math.hypot(dx,dy)/3),length=Math.hypot(dx,dy)||1,c=(x+u)/2-dy/length*k,d=(y+v)/2+dx/length*k;
    const path='M'+x+','+y+' Q'+c+','+d+' '+u+','+v,g=s('g',interactive?{class:'graph-object','data-object-id':o.id,tabindex:0,role:'button','aria-label':(o.title||'关联线')+' · 管理对象'}:{});
    g.append(s('path',{d:path,fill:'none',stroke:'#7894bc','stroke-dasharray':'6 5','stroke-width':1.5,class:'object-shape'}));
    if(interactive)g.append(s('path',{d:path,fill:'none',stroke:'transparent','stroke-width':12}));
    const angle=Math.atan2(v-d,u-c),p=(a)=>[u-8*Math.cos(a),v-8*Math.sin(a)].join(',');g.append(s('polyline',{points:p(angle-.55)+' '+u+','+v+' '+p(angle+.55),fill:'none',stroke:'#7894bc','stroke-width':1.5}));
    if(o.title){const tx=(x+2*c+u)/4,ty=(y+2*d+v)/4;g.append(text(o.title,{x:tx,y:ty-8,fill:'#536988','font-size':12,'text-anchor':'middle',stroke:'#f9fbfd','stroke-width':5,'paint-order':'stroke'}));}container.append(g);
  }
}

const MAX_DIM=16384,MAX_PIXELS=42_000_000;
export async function exportVisual({type,sheets,selection,resources,engineLayout}){
  const svg=s('svg'),embedded=new Map(),items=[];let width=1,height=0;
  for(const sheet of sheets){const full=engineLayout(sheet.root,new Set(),sheet.structure,sheet.theme);const table=indexTree(sheet.root);let nodes=full.nodes;
    if(selection){const ids=new Set();for(const id of topSelection(table,selection))for(const d of descendants(table,id))ids.add(d);nodes=nodes.filter(n=>ids.has(n.id));}
    if(!nodes.length)continue;const byId=new Map(nodes.map(n=>[n.id,n])),layout={nodes,byId};
    let minX=Infinity,minY=Infinity,maxX=-Infinity,maxY=-Infinity;for(const n of nodes){minX=Math.min(minX,n.x);minY=Math.min(minY,n.y);maxX=Math.max(maxX,n.x+n.w);maxY=Math.max(maxY,n.y+n.h);if(n.node.image?.resource)embedded.set(n.node.image.resource,'');}
    const labels=[...(sheet.relationships||[]),...(sheet.summaries||[]),...(sheet.boundaries||[])];const margin=labels.length?labels.reduce((w,o)=>Math.max(w,String(o.title||'').length*13+40),64):32;
    const w=maxX-minX+2*margin,h=maxY-minY+2*margin+34;items.push({sheet,layout,x:margin-minX,y:height+margin+34-minY,headingY:height+28});height+=h;width=Math.max(width,w);
  }
  if(!items.length)throw Error('没有可导出的主题。');width=Math.ceil(width);height=Math.ceil(height);
  if(type==='png'&&(width>MAX_DIM||height>MAX_DIM||width*height>MAX_PIXELS))throw Error('导图超出 PNG 画布尺寸限制，请导出 SVG 或缩小选区。');
  const fontSpecs=new Set();for(const {layout} of items)for(const n of layout.nodes)fontSpecs.add(n.style.fontSize+'px '+n.style.fontFamily);
  if(document.fonts){await document.fonts.ready;await Promise.all([...fontSpecs].map(f=>document.fonts.load(f)));}
  for(const name of embedded.keys()){const item=await resources.get(name).ready;if(!item.blob)throw Error('图片资源读取失败，未生成文件：'+name);embedded.set(name,await dataURL(item.blob));}
  for(const [k,v] of Object.entries({width,height,viewBox:'0 0 '+width+' '+height}))svg.setAttribute(k,v);
  svg.append(s('rect',{width,height,fill:'#f9fbfd'}));
  for(const {sheet,layout,x,y,headingY} of items){svg.append(text(sheet.title||'画布',{x:20,y:headingY,fill:'#354564','font-weight':'bold','font-family':'Microsoft YaHei, sans-serif','font-size':15}));const g=s('g',{transform:'translate('+x+' '+y+')'});svg.append(g);drawObjects(g,sheet,layout,{layer:'behind'});
    for(const n of layout.nodes){const parent=layout.byId.get(n.parent);if(parent)g.append(s('path',{d:connectorPath(parent,n,sheet.structure),fill:'none',stroke:n.style.lineColor,'stroke-width':n.style.lineWidth,'stroke-dasharray':n.style.lineStyle==='dashed'?'6 4':'none'}));}
    for(const n of layout.nodes){const group=s('g',{transform:'translate('+n.x+' '+n.y+')'});g.append(group);const st=n.style,attrs={fill:st.fillColor,stroke:st.borderColor,'stroke-width':st.borderWidth};
      group.append(st.shape==='ellipse'?s('ellipse',{cx:n.w/2,cy:n.h/2,rx:n.w/2,ry:n.h/2,...attrs}):st.shape==='diamond'?s('polygon',{points:n.w/2+',0 '+n.w+','+n.h/2+' '+n.w/2+','+n.h+' 0,'+n.h/2,...attrs}):s('rect',{width:n.w,height:n.h,rx:st.shape==='rounded'?9:0,...attrs}));
      const imageH=(imageSize(n.node,n.w)?.h||0),left=st.align==='left',right=st.align==='right',tx=left?16:right?n.w-16:n.w/2,lineHeight=st.fontSize*1.4,start=(n.h+imageH-n.lines.length*lineHeight)/2+st.fontSize;
      const t=s('text',{x:tx,fill:st.textColor,'font-size':st.fontSize,'font-family':st.fontFamily,'font-weight':st.bold?'700':'400','font-style':st.italic?'italic':'normal','text-decoration':st.underline?'underline':'none','text-anchor':left?'start':right?'end':'middle'});for(const [i,line] of n.lines.entries()){const span=s('tspan',{x:tx,y:start+i*lineHeight});span.textContent=line;t.append(span);}group.append(t);drawTopicContent(group,n,resources,embedded);}
    drawObjects(g,sheet,layout,{layer:'front'});
  }
  const blob=new Blob([new XMLSerializer().serializeToString(svg)],{type:'image/svg+xml;charset=utf-8'});if(type==='svg')return blob;
  const url=URL.createObjectURL(blob);try{const img=await decode(url),canvas=elem('canvas');canvas.width=width;canvas.height=height;const ctx=canvas.getContext('2d');if(!ctx)throw Error('无法分配 PNG 画布。');ctx.drawImage(img,0,0);const data=await new Promise(resolve=>canvas.toBlob(resolve,'image/png'));if(!data?.size||data.type!=='image/png')throw Error('浏览器未生成有效的 PNG。');return data;}catch(e){throw Error('PNG 导出失败：'+e.message);}finally{URL.revokeObjectURL(url);}
}
