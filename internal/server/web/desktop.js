const enabled=document.querySelector('meta[name="xmind-token"]')?.content==='desktop';
let runtime=null,lastTitle='',panelTimer=0;
const getRuntime=()=>runtime||(runtime=import('/wails/runtime.js'));
async function call(method,...args){const {Call}=await getRuntime();return Call.ByName('xmindlite/internal/desktop.Bridge.'+method,...args);}
const message=error=>error?.cause?.message||error?.message||String(error);
async function encoded(blob){const bytes=new Uint8Array(await blob.arrayBuffer());let text='';for(let i=0;i<bytes.length;i+=32768)text+=String.fromCharCode(...bytes.subarray(i,i+32768));return btoa(text);}
export const desktop={
  enabled,
  async dispatch(path,body){return call('Dispatch',path,body??{});},
  async action(kind,argument=''){return call('Queue',kind,argument);},
  async refresh(){return (await call('Ready')).state;},
  async export(format){return call('Export',format);},
  async exportVisual(name,blob){return call('ExportVisual',name,await encoded(blob));},
  title(draft){const key=document.title+'|'+draft;if(lastTitle===key)return;lastTitle=key;call('Title',draft).catch(()=>{});},
  panels(left,format){clearTimeout(panelTimer);panelTimer=setTimeout(()=>call('Panels',left||'',format).catch(()=>{}),200);},
  async start({prepare,commit,finish,visibility,initial,error}){
    const {Events}=await getRuntime();
    Events.On('desktop:prepare',async e=>{const a=e.data;try{const draft=await prepare(a);await call('Prepared',a.id,true,draft);}catch(err){error(message(err));await call('Prepared',a.id,false,false);}});
    Events.On('desktop:commit',async e=>{let ok=false;try{ok=await commit();}catch(err){error(message(err));}await call('Committed',e.data.id,ok);});
    Events.On('desktop:finished',e=>{lastTitle='';finish(e.data);});
    Events.On('desktop:visibility',e=>visibility(e.data));
    document.addEventListener('click',e=>{const link=e.target.closest('a[href]');if(!link)return;e.preventDefault();const url=link.getAttribute('href');if(/^https?:\/\//i.test(url))call('OpenLink',url).catch(err=>error(message(err)));},true);
    const data=await call('Ready');initial(data);await call('Started');
  }
};
