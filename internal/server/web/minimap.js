/** Local navigation only: no document mutation, external resources or labels. */
const NS='http://www.w3.org/2000/svg';
const el=(tag,attrs)=>{const e=document.createElementNS(NS,tag);for(const[k,v]of Object.entries(attrs||{}))e.setAttribute(k,String(v));return e;};
export function minimapProjection(layout,width=160,height=110,padding=8){const scale=Math.min((width-2*padding)/Math.max(1,layout.width),(height-2*padding)/Math.max(1,layout.height));return {scale,x:(width-layout.width*scale)/2,y:(height-layout.height*scale)/2,width,height};}
export function minimapWorld(projection,x,y){return {x:(x-projection.x)/projection.scale,y:(y-projection.y)/projection.scale};}
export function minimapViewport(projection,view,size){return {x:projection.x-view.panX/view.zoom*projection.scale,y:projection.y-view.panY/view.zoom*projection.scale,w:size.width/view.zoom*projection.scale,h:size.height/view.zoom*projection.scale};}
export function createMinimap(root,{getLayout,getView,getSize,isVisible,onCenter,onPan}){
  const canvas=root.querySelector('svg'),scene=root.querySelector('#minimap-scene'),windowRect=root.querySelector('#minimap-viewport');let previous=null,projection=null,drag=null;
  function update(){const layout=getLayout(),visible=isVisible()&&!!layout;root.hidden=!visible;if(!visible){if(drag){const id=drag.id;drag=null;if(canvas.hasPointerCapture(id))canvas.releasePointerCapture(id);}if(!layout){scene.replaceChildren();previous=null;}return;}
    projection=minimapProjection(layout);if(previous!==layout){previous=layout;const fills=new Map();let links='';for(const n of layout.nodes){if(n.parent){const p=layout.byId.get(n.parent);links+=`M${p.x+p.w/2},${p.y+p.h/2}L${n.x+n.w/2},${n.y+n.h/2}`;}const color=n.style.fillColor;fills.set(color,(fills.get(color)||'')+`M${n.x},${n.y}h${n.w}v${n.h}h-${n.w}z`);}const f=document.createDocumentFragment();f.append(el('path',{d:links,fill:'none',stroke:'#c8d2e0','stroke-width':1/projection.scale}));for(const[color,d]of fills)f.append(el('path',{class:'minimap-topics',d,fill:color,stroke:'#a9b9d0','stroke-width':.5/projection.scale}));scene.replaceChildren(f);scene.setAttribute('transform',`translate(${projection.x} ${projection.y}) scale(${projection.scale})`);}
    const raw=minimapViewport(projection,getView(),getSize());
    // Clip the window footprint to the navigator; use a 5px minimum handle for
    // huge diagrams, while keeping exact world geometry in data attributes.
    const x=Math.max(1,Math.min(154,raw.x)),y=Math.max(1,Math.min(104,raw.y));const right=Math.max(x+5,Math.min(159,raw.x+raw.w)),bottom=Math.max(y+5,Math.min(109,raw.y+raw.h));for(const[k,v]of Object.entries({x,y,width:right-x,height:bottom-y}))windowRect.setAttribute(k,v);windowRect.dataset.worldX=String(-getView().panX/getView().zoom);windowRect.dataset.worldY=String(-getView().panY/getView().zoom);windowRect.dataset.worldWidth=String(getSize().width/getView().zoom);windowRect.dataset.worldHeight=String(getSize().height/getView().zoom);
  }
  function point(event){const r=canvas.getBoundingClientRect();return {x:(event.clientX-r.left)*160/r.width,y:(event.clientY-r.top)*110/r.height};}
  canvas.addEventListener('pointerdown',e=>{if(e.button!==0||!projection||!isVisible())return;e.preventDefault();e.stopPropagation();const p=point(e);if(e.target!==windowRect){const world=minimapWorld(projection,p.x,p.y),layout=getLayout();onCenter({x:Math.max(0,Math.min(layout.width,world.x)),y:Math.max(0,Math.min(layout.height,world.y))});}drag={id:e.pointerId,point:p};canvas.setPointerCapture(e.pointerId);canvas.focus({preventScroll:true});});
  canvas.addEventListener('pointermove',e=>{if(!drag||drag.id!==e.pointerId||!projection)return;e.preventDefault();const p=point(e);onPan((p.x-drag.point.x)/projection.scale,(p.y-drag.point.y)/projection.scale);drag.point=p;});
  function end(e){if(drag?.id!==e.pointerId)return;drag=null;if(canvas.hasPointerCapture(e.pointerId))canvas.releasePointerCapture(e.pointerId);}
  for(const name of ['pointerup','pointercancel','lostpointercapture'])canvas.addEventListener(name,end);
  canvas.addEventListener('keydown',e=>{if(!projection||!isVisible())return;const direction={ArrowLeft:[-1,0],ArrowRight:[1,0],ArrowUp:[0,-1],ArrowDown:[0,1]}[e.key];if(direction){e.preventDefault();e.stopPropagation();const size=getSize(),v=getView();onPan(direction[0]*size.width/v.zoom*.1,direction[1]*size.height/v.zoom*.1);}else if(e.key==='Home'){e.preventDefault();e.stopPropagation();const l=getLayout();onCenter({x:l.width/2,y:l.height/2});}});
  return {update};
}
