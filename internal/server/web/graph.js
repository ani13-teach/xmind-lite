/** Offline, deterministic tree/style/layout helpers. All IDs remain opaque strings. */
export function indexTree(root) {
  const result = new Map(), stack = [{node:root,parent:null,index:0,depth:0}];
  while (stack.length) {
    const e=stack.pop();
    if (!e.node || typeof e.node.id!=='string' || !e.node.id || result.has(e.node.id)) throw new Error('节点标识缺失或重复，未替换当前画面。');
    result.set(e.node.id,e);
    const children=e.node.children||[];
    for(let i=children.length-1;i>=0;i--) stack.push({node:children[i],parent:e.node.id,index:i,depth:e.depth+1});
  }
  return result;
}
export function descendants(entries,id) {
  const ids=new Set(), stack=[id];
  while(stack.length){const n=stack.pop(); if(ids.has(n))continue; ids.add(n); for(const c of entries.get(n)?.node.children||[])stack.push(c.id);}
  return ids;
}
/** Remove descendant selections when their ancestor is also selected. */
export function topSelection(entries,selected) {
  return [...entries.keys()].filter(id=>selected.has(id)).filter(id=>{
    let e=entries.get(id); if(!e)return false;
    while(e.parent){if(selected.has(e.parent))return false; e=entries.get(e.parent); if(!e)break;}
    return true;
  });
}
const blueBranches=[['#edf3ff','#5785d7','#abc0e7','#244989'],['#faf4e9','#c09046','#ddc39a','#785321'],['#e9f4ef','#469986','#a8cdbe','#225a4d'],['#f3eff8','#8c7cad','#c8b9db','#634e7c']];
export const branchPalette=index=>blueBranches[index%blueBranches.length];
const palettes={blue:['#2870ff','#eff4ff'],green:['#17846b','#edf8f4'],mono:['#252525','#f2f2f2'],pastel:['#8166be','#f3effa']};
export const styleKeys=['fontFamily','fontSize','bold','italic','underline','textColor','fillColor','borderColor','borderWidth','lineColor','lineWidth','shape','align','width','lineStyle','lineShape'];
export function effectiveStyle(node,depth,theme='blue') {
  const p=palettes[theme]||palettes.blue;
  const base={fontFamily:'Microsoft YaHei',fontSize:depth===0?27:depth===1?15:14,bold:depth<2,italic:false,underline:false,textColor:depth===0?'#ffffff':'#252525',fillColor:depth===0?p[0]:depth===1?p[1]:'#ffffff',borderColor:'#d8dee8',borderWidth:1,lineColor:'#c8d2e0',lineWidth:1,shape:'rounded',align:'center',lineStyle:'solid',lineShape:'curve'};
  for(const k of styleKeys)if(node.style?.[k]!==undefined&&node.style[k]!==null)base[k]=node.style[k];
  return base;
}
function glyphWidth(char,size){return /[^\x00-\xff]/.test(char)?size:/[MWmw@#%&]/.test(char)?size*.85:/[il .,':;!|]/.test(char)?size*.3:size*.59;}
export function wrapTitle(title,width=230,fontSize=15) {
  const lines=[];let line='',used=0;
  for(const c of Array.from(String(title||'（无标题）').replace(/\r\n?/g,'\n'))){
    const w=glyphWidth(c,fontSize);
    if(c==='\n'||(used+w>width&&line)){lines.push(line||' ');line='';used=0;if(c==='\n')continue;}
    line+=c;used+=w;
  }
  lines.push(line||' ');return lines;
}
export function measureNode(node,depth=0,theme='blue'){
  const style=effectiveStyle(node,depth,theme),fs=style.fontSize;
  const rawWidth=Math.max(...String(node.title||'（无标题）').split('\n').map(l=>Array.from(l).reduce((v,c)=>v+glyphWidth(c,fs),0)),0);
  const shapePad=style.shape==='diamond'?2.2:style.shape==='ellipse'?1.4:1;
  const w=style.width||Math.ceil(Math.max(depth===0?236:depth===1?154:108,Math.min(300,rawWidth+32),Math.min(240,node.image?.width||0)+24)*shapePad);
  const textWidth=Math.max(20,(w-32)/shapePad),lines=wrapTitle(node.title,textWidth,fs);
  const imageHeight=node.image?.width>0&&node.image?.height>0?Math.min(1,(w-24)/node.image.width,170/node.image.height)*node.image.height:0;
  const h=Math.ceil(Math.max(depth===0?80:depth===1?51:40,(lines.length*fs*1.4+(depth>1?16:24))*shapePad)+imageHeight+(imageHeight?10:0));
  return {w,h,lines,style,imageHeight,children:[],span:0};
}
/** Four native structures; measured width/font-size and full multiline titles.
 * Iterative passes avoid stack overflow on deeply nested imported trees. */
export function layoutTree(root,collapsed=new Set(),structure='map',theme='blue'){
  const entries=indexTree(root),sizes=new Map(),visible=[];
  const stack=[root];
  while(stack.length){const node=stack.pop(),e=entries.get(node.id),s=measureNode(node,e.depth,theme);s.children=collapsed.has(node.id)?[]:node.children||[];sizes.set(node.id,s);visible.push(node);for(let i=s.children.length-1;i>=0;i--)stack.push(s.children[i]);}
  const org=structure==='org',gap=org?28:20;
  for(let i=visible.length-1;i>=0;i--){const s=sizes.get(visible[i].id);const total=s.children.reduce((sum,c)=>sum+sizes.get(c.id).span,0)+Math.max(0,s.children.length-1)*gap;s.span=Math.max(org?s.w:s.h,total);}
  const nodes=[],r=sizes.get(root.id);nodes.push({id:root.id,parent:null,node:root,depth:0,x:0,y:0,...r,dir:1});
  if(org){
    const rows=new Map();for(const n of visible){const d=entries.get(n.id).depth;rows.set(d,Math.max(rows.get(d)||0,sizes.get(n.id).h));}
    const ys=[0];for(let d=1;d<rows.size;d++)ys[d]=ys[d-1]+rows.get(d-1)+72;
    const tasks=[{node:root,center:r.w/2}];
    while(tasks.length){const t=tasks.pop(),s=sizes.get(t.node.id),e=entries.get(t.node.id);if(e.depth)nodes.push({id:t.node.id,parent:e.parent,node:t.node,depth:e.depth,x:t.center-s.w/2,y:ys[e.depth],...s,dir:0});
      const span=s.children.reduce((sum,c)=>sum+sizes.get(c.id).span,0)+Math.max(0,s.children.length-1)*gap;let x=t.center-span/2;
      for(const c of s.children){const cs=sizes.get(c.id);tasks.push({node:c,center:x+cs.span/2});x+=cs.span+gap;}
    }
  }else{
    const sides=new Map(),columns={left:new Map(),right:new Map()};
    r.children.forEach((n,i)=>{const dir=structure==='left'?-1:structure==='right'?1:i%2===0?1:-1;const q=[n];while(q.length){const c=q.pop(),d=entries.get(c.id).depth; sides.set(c.id,dir);const cols=dir===1?columns.right:columns.left;cols.set(d,Math.max(cols.get(d)||0,sizes.get(c.id).w));q.push(...sizes.get(c.id).children);}});
    const xs={left:[0],right:[0]};for(const side of ['left','right'])for(let d=1;d<=columns[side].size;d++)xs[side][d]=d===1?(side==='right'?r.w+76:-76-columns[side].get(d)):side==='right'?xs[side][d-1]+columns[side].get(d-1)+76:xs[side][d-1]-76-columns[side].get(d);
    for(const dir of [1,-1]){
      const children=r.children.filter(n=>sides.get(n.id)===dir);const total=children.reduce((sum,c)=>sum+sizes.get(c.id).span,0)+Math.max(0,children.length-1)*gap;let top=r.h/2-total/2;const tasks=[];
      for(const c of children){tasks.push({node:c,top});top+=sizes.get(c.id).span+gap;}
      while(tasks.length){const t=tasks.pop(),s=sizes.get(t.node.id),e=entries.get(t.node.id),side=dir===1?'right':'left';const y=t.top+(s.span-s.h)/2;const x=xs[side][e.depth]+(dir===-1?columns.left.get(e.depth)-s.w:0);nodes.push({id:t.node.id,parent:e.parent,node:t.node,depth:e.depth,x,y,...s,dir});
        const total=s.children.reduce((sum,c)=>sum+sizes.get(c.id).span,0)+Math.max(0,s.children.length-1)*gap;let childTop=t.top+(s.span-total)/2;for(const c of s.children){tasks.push({node:c,top:childTop});childTop+=sizes.get(c.id).span+gap;}
      }
    }
  }
  const minX=Math.min(...nodes.map(n=>n.x)),minY=Math.min(...nodes.map(n=>n.y));let width=0,height=0;
  for(const n of nodes){n.x-=minX;n.y-=minY;width=Math.max(width,n.x+n.w);height=Math.max(height,n.y+n.h);}
  return {nodes,width,height,byId:new Map(nodes.map(n=>[n.id,n]))};
}
export function connectorPath(parent,child,structure){
  const org=structure==='org';const x1=org?parent.x+parent.w/2:child.dir===-1?parent.x:parent.x+parent.w,y1=org?parent.y+parent.h:parent.y+parent.h/2;
  const x2=org?child.x+child.w/2:child.dir===-1?child.x+child.w:child.x,y2=org?child.y:child.y+child.h/2;
  if(child.style.lineShape==='straight')return `M${x1},${y1} L${x2},${y2}`;
  if(child.style.lineShape==='elbow')return org?`M${x1},${y1} V${(y1+y2)/2} H${x2} V${y2}`:`M${x1},${y1} H${(x1+x2)/2} V${y2} H${x2}`;
  return org?`M${x1},${y1} C${x1},${(y1+y2)/2} ${x2},${(y1+y2)/2} ${x2},${y2}`:`M${x1},${y1} C${(x1+x2)/2},${y1} ${(x1+x2)/2},${y2} ${x2},${y2}`;
}
export function visibleRows(entries,collapsed){const rows=[];let blockedDepth=-1;for(const e of entries.values()){if(blockedDepth>=0&&e.depth>blockedDepth)continue;blockedDepth=-1;rows.push(e);if(collapsed.has(e.node.id))blockedDepth=e.depth;}return rows;}
function literalPattern(query,flags='iu'){return new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g,'\\$&'),flags);}
export function replaceTitle(title,query,replacement){return query?title.replace(literalPattern(query,'giu'),()=>replacement):title;}
export function searchTitles(sheets,query){if(!query)return [];const hits=[],pattern=literalPattern(query);for(const s of sheets)for(const e of indexTree(s.root).values())if(pattern.test(e.node.title))hits.push({sheetId:s.id,id:e.node.id,title:e.node.title,sheetTitle:s.title});return hits;}
