import MindMap from './engine.js';
import {indexTree,measureNode,branchPalette} from './graph.js';

const layouts={map:'mindMap',right:'logicalStructure',left:'logicalStructureLeft',org:'organizationStructure'};
let geometries=new WeakMap();
let engine;
export function resetEngine(){if(engine){engine.destroy();engine=null;}document.querySelector('.engine-host')?.remove();geometries=new WeakMap();}
function init(){
  const host=document.createElement('div');
  host.className='engine-host';host.setAttribute('aria-hidden','true');host.inert=true;
  document.body.append(host);
  engine=new MindMap({el:host,readonly:true,addHistoryOnInit:false,notShowExpandBtn:true,
    customCheckEnableShortcut:()=>false,enableShortcutOnlyWhenMouseInSvg:false,
    themeConfig:{root:{marginX:0,marginY:0},second:{marginX:76,marginY:26},node:{marginX:42,marginY:18}}});
  engine.keyCommand.pause();engine.keyCommand.unBindEvent();
  engine.command.exec=()=>{};engine.command.addHistory=()=>{};
  return engine;
}
// Read-only geometry projection. Only Go snapshots and local collapse state go in;
// measured SVG nodes and interactive hit targets consume the engine's coordinates.
// The pinned engine's doLayout() is these same three phases scheduled on timers.
// Calling the phases inline keeps focus/drag hit testing and rendered geometry atomic.
export function engineLayout(root,collapsed=new Set(),structure='map',theme='blue'){
  const key=JSON.stringify([structure,theme,[...collapsed].sort()]);let cache=geometries.get(root);
  if(cache?.has(key))return cache.get(key);
  const model=engine||init(),r=model.renderer;
  const mapped=new Map(),measured=new Map(),branch=new Map(),entries=indexTree(root);
  for(const e of entries.values()){
    if(e.parent&&!mapped.has(e.parent))continue;
    const item={data:{uid:e.node.id,text:'',expand:!collapsed.has(e.node.id)},children:[]};
    if(e.parent){const parent=mapped.get(e.parent);if(!parent.data.expand)continue;parent.children.push(item);}
    mapped.set(e.node.id,item);const n=measureNode(e.node,e.depth,theme);const p=e.depth===1?branchPalette(e.index):branch.get(e.parent);branch.set(e.node.id,p);
    if(p&&theme==='blue'){const [fill,dot,line,ink]=p;if(e.node.style?.lineColor==null)n.style.lineColor=line;if(e.depth===1){if(e.node.style?.fillColor==null)n.style.fillColor=fill;if(e.node.style?.borderColor==null)n.style.borderColor=line;if(e.node.style?.textColor==null)n.style.textColor=ink;n.branchDot=dot;}}
    measured.set(e.node.id,n);
  }
  const kind=layouts[structure]||layouts.right;
  if(model.opt.layout!==kind){model.opt.layout=kind;r.setLayout();}
  const l=r.layout,original=l.createNode;
  r.renderTree=mapped.get(root.id);r.lastNodeCache=Object.assign(Object.create(null),r.nodeCache);r.nodeCache=Object.create(null);
  l.createNode=function(data,...args){const n=original.call(this,data,...args),size=measured.get(data.data.uid);n.width=size.w;n.height=size.h;return n;};
  let result;
  try{
    l.computedBaseValue();
    if(kind===layouts.org){l.computedLeftValue();l.adjustLeftValue();}
    else{l.computedTopValue();l.adjustTopValue();}
    const nodes=[],byId=new Map();let minX=Infinity,minY=Infinity,maxX=-Infinity,maxY=-Infinity;
    for(const [id,modelNode] of mapped){const e=entries.get(id),n=modelNode._node,native=measured.get(id);
      const item={id,parent:e.parent,depth:e.depth,node:e.node,...native,x:n.left,y:n.top,dir:kind===layouts.org?0:kind===layouts.left||n.dir==='left'?-1:1};
      if(!Number.isFinite(item.x)||!Number.isFinite(item.y))throw Error('引擎返回了无效坐标。');
      minX=Math.min(minX,item.x);minY=Math.min(minY,item.y);maxX=Math.max(maxX,item.x+item.w);maxY=Math.max(maxY,item.y+item.h);
      nodes.push(item);byId.set(id,item);
    }
    for(const n of nodes){n.x-=minX;n.y-=minY;}
    result={nodes,byId,width:maxX-minX,height:maxY-minY};
  }finally{l.createNode=original;r.renderTree=null;}
  if(!cache){cache=new Map();geometries.set(root,cache);}
  if(cache.size>=6)cache.delete(cache.keys().next().value);cache.set(key,result);return result;
}
