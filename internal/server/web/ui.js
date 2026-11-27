export const icons={save:'M4 3h13l3 3v15H4z M8 3v6h8V3 M8 21v-8h8v8',export:'M12 3v13m-5-5 5 5 5-5M4 15v5h16v-5',image:'M3 4h18v16H3z M3 17l6-6 5 5 2-3 5 4 M16 8h.01',link:'M9 15l6-6 M8 18l-2 2a4 4 0 0 1-5-5l5-5a4 4 0 0 1 6 0 M16 6l2-2a4 4 0 0 1 5 5l-5 5a4 4 0 0 1-6 0',range:'M8 4H4v4 M16 4h4v4 M4 16v4h4 M20 16v4h-4 M8 12h8',file:'M5 3h8l4 4v14H5z M13 3v5h4 M8 12h6 M8 16h6',outline:'M4 5h2 M9 5h11 M4 12h2 M9 12h11 M4 19h2 M9 19h11',undo:'M8 5L3 10l5 5 M3 10h11a6 6 0 0 1 0 12',redo:'M16 5l5 5-5 5 M21 10H10a6 6 0 0 0 0 12',brush:'M5 3h14v7H5z M12 10v4h4v7h-5v-7',plus:'M12 4v16 M4 12h16',format:'M4 20L12 4l8 16 M7 14h10',structure:'M4 9h5v6H4z M15 3h5v5h-5z M15 16h5v5h-5z M9 12h3V5h3 M12 12v7h3',palette:'M12 3a9 9 0 1 0 0 18h2a2 2 0 0 0 0-4h-1a2 2 0 0 1 0-4h4a4 4 0 0 0 4-4 9 9 0 0 0-9-6z M7 8h.01 M11 6h.01 M16 7h.01 M6 13h.01',search:'M10 3a7 7 0 1 0 0 14 7 7 0 0 0 0-14z M15 15l6 6',more:'M5 12h.01 M12 12h.01 M19 12h.01',center:'M12 3v4 M12 17v4 M3 12h4 M17 12h4 M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8',fit:'M4 9V4h5 M15 4h5v5 M20 15v5h-5 M9 20H4v-5',list:'M4 5h16 M4 12h16 M4 19h16'};
export function installIcons(root=document){for(const span of root.querySelectorAll('[data-icon]')){const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 24 24');svg.classList.add('icon');svg.setAttribute('aria-hidden','true');const p=document.createElementNS(svg.namespaceURI,'path');p.setAttribute('d',icons[span.dataset.icon]||icons.more);svg.append(p);span.replaceChildren(svg);}}
export const styleGroups=[
  ['主题文字',[
    ['fontFamily','字体','text'],['fontSize','字号','number',8,72],['bold','加粗','bool'],['italic','斜体','bool'],['underline','下划线','bool'],['textColor','文字颜色','color'],['align','文字对齐','select',[['left','左对齐'],['center','居中'],['right','右对齐']]]]],
  ['外观',[
    ['fillColor','背景颜色','color'],['shape','主题形状','select',[['rounded','圆角矩形'],['rect','矩形'],['ellipse','椭圆'],['diamond','菱形']]],['width','固定宽度','number',60,600],['borderColor','边框颜色','color'],['borderWidth','边框粗细','number',0,12]]],
  ['连线',[
    ['lineColor','连线颜色','color'],['lineWidth','连线粗细','number',0,12],['lineStyle','连线样式','select',[['solid','实线'],['dashed','虚线']]],['lineShape','连线形状','select',[['curve','曲线'],['straight','直线'],['elbow','折线']]]]]
];
export function createStyleFields(container,onChange){
  const fields=new Map();
  for(const [heading,defs] of styleGroups){const section=document.createElement('section');section.className='inspector-section';const h=document.createElement('h3');h.textContent=heading;section.append(h);
    if(heading==='连线'){const label=document.createElement('label');label.textContent='应用范围';const select=document.createElement('select');select.id='line-scope';select.setAttribute('aria-label','连线应用范围');for(const [v,t] of [['selected','选中分支'],['branch','选中整分支'],['sheet','整个画布']]){const o=new Option(t,v);select.add(o);}label.append(select);section.append(label);}
    for(const [key,labelText,type,a,b] of defs){const label=document.createElement('label');label.htmlFor='style-'+key;const caption=document.createElement('span');caption.textContent=labelText;label.append(caption);const wrap=document.createElement('span');wrap.className='style-field-wrap';
      const control=document.createElement(type==='select'||type==='bool'?'select':'input');control.id='style-'+key;control.dataset.styleKey=key;control.setAttribute('aria-label',labelText);control.title=labelText;
      if(control.tagName==='SELECT'){control.add(new Option('混合','__mixed'));if(type==='bool'){control.add(new Option('否','false'));control.add(new Option('是','true'));}else for(const [v,t]of a)control.add(new Option(t,v));}
      else{control.type=type==='color'?'text':type; if(type==='number'){control.min=a;control.max=b;control.step='any';}if(type==='color'){control.placeholder='#RRGGBB';control.maxLength=7;control.pattern='#[0-9a-fA-F]{6}';}if(key==='fontFamily')control.maxLength=200;}
      control.addEventListener('change',()=>{if(control.value==='__mixed')return;let value=control.value;if(type==='number')value=value===''?null:Number(value);if(type==='bool')value=value==='true';if(type==='color'&&!/^#[\da-f]{6}$/i.test(value)){control.setCustomValidity('请输入完整颜色，例如 #2870ff');control.reportValidity();return;}control.setCustomValidity('');if(!control.checkValidity()){control.reportValidity();return;}onChange(key,value);});control.addEventListener('input',()=>{control.setCustomValidity('');control.removeAttribute('aria-invalid');});
      let picker=null;if(type==='color'){picker=document.createElement('input');picker.type='color';picker.id='color-'+key;picker.className='color-picker';picker.setAttribute('aria-label','选择'+labelText);picker.title='点击选择'+labelText;picker.addEventListener('change',()=>{control.value=picker.value;control.setCustomValidity('');onChange(key,picker.value);});wrap.append(picker);}
      const clear=document.createElement('button');clear.type='button';clear.className='style-clear';clear.textContent='↺';clear.title='清除此属性覆盖，继承主题';clear.setAttribute('aria-label','恢复'+labelText+'的主题默认');clear.dataset.clearStyle=key;clear.addEventListener('click',()=>onChange(key,null));wrap.append(control,clear);label.append(wrap);section.append(label);fields.set(key,{control,caption,clear,type,picker});
    }container.append(section);
  }return fields;
}

/** Compact frequently-used properties; each action invokes the same native format path. */
export function createQuickStyles(host,change,advanced){
  const el=(tag,txt)=>{const e=document.createElement(tag);if(txt)e.textContent=txt;return e;};
  const section=(title)=>{const e=el('section');e.className='inspector-section quick-style';e.append(el('h3',title));host.append(e);return e;};
  const row=(parent,children)=>{const e=el('div');e.className='quick-row';e.append(...children);parent.append(e);return e;};
  const label=(name,input)=>{const e=el('label',name);e.append(input);return e;};
  const keys=new Map(),buttons=new Map(),swatches=new Map();
  const field=(key,type,opts=[])=>{const c=el(type==='select'?'select':'input');if(type==='select'){c.add(new Option('混合','__mixed'));for(const [v,t] of opts)c.add(new Option(t,v));}else c.type=type;c.dataset.quickStyle=key;c.addEventListener('change',()=>{if(c.value==='__mixed')return;if(c.checkValidity())change(key,type==='number'?Number(c.value):c.value);else c.reportValidity();});keys.set(key,c);return c;};
  const type=section('文字');const font=field('fontFamily','select',[['Microsoft YaHei','微软雅黑'],['Segoe UI','Segoe UI'],['SimSun','宋体'],['Arial','Arial']]);row(type,[label('字体',font)]);
  const size=field('fontSize','number');size.min=8;size.max=72;size.required=true;const ink=field('textColor','color');row(type,[label('字号',size),label('颜色',ink)]);
  const toggle=(key,name,value)=>{const b=el('button',value);b.type='button';b.dataset.quickStyle=key;b.setAttribute('aria-label',name);b.title=name;b.addEventListener('click',()=>change(key,key==='align'?(b.dataset.value==='center'?'left':b.dataset.value==='left'?'right':'center'):b.getAttribute('aria-pressed')!=='true'));buttons.set(key,b);return b;};
  row(type,[toggle('bold','切换加粗','B'),toggle('italic','切换斜体','I'),toggle('underline','切换下划线','U'),toggle('align','切换对齐方式','≡')]).classList.add('quick-toggles');
  const visual=section('外观');row(visual,[label('形状',field('shape','select',[['rounded','圆角矩形'],['rect','矩形'],['ellipse','椭圆'],['diamond','菱形']]))]);
  const chips=el('span');chips.className='quick-swatches';for(const [v,t] of [['#edf3ff','蓝色'],['#e9f4ef','绿色'],['#faf4e9','米色'],['#f3eff8','紫色'],['#ffffff','白色']]){const b=el('button');b.type='button';b.style.setProperty('--swatch',v);b.title=t;b.setAttribute('aria-label','填充'+t);b.addEventListener('click',()=>change('fillColor',v));chips.append(b);swatches.set(v,b);}row(visual,[label('填充',chips)]);
  row(visual,[label('连线',field('lineShape','select',[['curve','曲线'],['straight','直线'],['elbow','折线']]))]);
  const more=el('button','全部样式属性…');more.type='button';more.className='advanced-style-link';more.addEventListener('click',advanced);visual.append(more);
  return (all,on,display)=>{const mixed=k=>all.some(s=>s[k]!==all[0]?.[k]),value=k=>mixed(k)?null:display?.[k]??all[0]?.[k];for(const [key,c] of keys){c.disabled=!on;if(c===document.activeElement)continue;const v=value(key);if(key==='fontFamily'&&v&&![...c.options].some(o=>o.value===v))c.add(new Option(v,v));c.value=v??(c.type==='select-one'?'__mixed':c.type==='color'?'#ffffff':'');}
    for(const [k,b] of buttons){const v=value(k);b.disabled=!on;b.dataset.value=v??'';b.setAttribute('aria-pressed',v===null?'mixed':String(k==='align'?v!=='center':!!v));}for(const [v,b] of swatches){b.disabled=!on;b.setAttribute('aria-pressed',String(value('fillColor')===v));}};
}
