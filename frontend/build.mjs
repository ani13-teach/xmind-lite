import {readFile,writeFile,readdir,stat} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import path from 'node:path';
import {build} from 'esbuild';

const root=fileURLToPath(new URL('..',import.meta.url));
const modules=path.join(root,'node_modules'),output=path.join(root,'internal','server','web');
const names={
  'simple-mind-map': 'index.js',
  '@svgdotjs/svg.js': 'dist/svg.esm.js',
  deepmerge: 'dist/es.js',
  eventemitter3: 'index.js',
  uuid: 'dist/esm-browser/index.js'
};
const info=JSON.parse(await readFile(path.join(modules,'simple-mind-map','package.json'),'utf8'));
if(info.version!=='0.14.0-fix.3')throw Error('Wrong simple-mind-map version');
const installed=new Set();
const deps={name:'offline-engine-source',setup(build){
  // Only local, explicitly browser-compatible source can enter the embedded
  // engine. Never include full.js (plugins and tools for the upstream app).
  build.onResolve({filter:/.*/},async({path:specifier,importer})=>{
    let file;
    if(Object.hasOwn(names,specifier)){
      const dir=path.join(modules,specifier);installed.add(specifier);file=path.join(dir,names[specifier]);
    }else if(specifier.startsWith('.')&&importer){
      const preferred=path.resolve(path.dirname(importer),specifier);
      if(!preferred.startsWith(modules+path.sep))throw Error('Import outside dependencies '+specifier);
      for(const candidate of [preferred,preferred+'.js',path.join(preferred,'index.js')]){
        if(await stat(candidate).then(s=>s.isFile(),()=>false)){file=candidate;break;}
      }
    }
    if(!file)throw Error('Unexpected engine import: '+specifier+' from '+importer);
    return {path:file,namespace:'engine-source'};
  });
  build.onLoad({filter:/.*/,namespace:'engine-source'},async({path:file})=>({contents:await readFile(file,'utf8'),loader:file.endsWith('.json')?'json':'js'}));
}};
const result=await build({entryPoints:['simple-mind-map'],bundle:true,format:'esm',minify:true,legalComments:'inline',platform:'browser',target:'chrome100',write:false,plugins:[deps]});
const bundle=result.outputFiles[0].text;
if(/\beval\s*\(|new\s+Function\s*\(/.test(bundle))throw Error('Dynamic code in engine bundle');
const licenses=[];
for(const name of [...installed].sort()){
  const dir=path.join(modules,name),meta=JSON.parse(await readFile(path.join(dir,'package.json'),'utf8'));
  const files=(await readdir(dir)).filter(f=>/^(license|licence|copying|notice)(\..*)?$/i.test(f));
  if(!files.length){
    if(name!=='simple-mind-map')throw Error('Missing license: '+name);
    licenses.push(name+' '+meta.version+'\n'+(await readFile(new URL('./simple-mind-map.LICENSE.txt',import.meta.url),'utf8')).trim());
  }
  for(const f of files)licenses.push(name+' '+meta.version+' / '+f+'\n'+(await readFile(path.join(dir,f),'utf8')).trim());
}
await writeFile(path.join(output,'THIRD_PARTY_LICENSES.txt'),licenses.join('\n\n')+'\n');
await writeFile(path.join(output,'engine.js'),'// simple-mind-map@0.14.0-fix.3, bundled from npm. See THIRD_PARTY_LICENSES.txt.\n'+bundle);
console.log('Bundled simple-mind-map@0.14.0-fix.3 and local browser dependencies.');
