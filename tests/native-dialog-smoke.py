import sys,ctypes,subprocess,tempfile,pathlib,re,urllib.request,urllib.error,json,threading,time,zipfile,io,hashlib,base64,traceback,datetime
from ctypes import wintypes as W
from PIL import Image
sys.stdout.reconfigure(encoding='utf-8')
project=pathlib.Path(__file__).resolve().parents[1];exe=project/'dist/xmind-lite.exe';artifacts=project/'tests/artifacts';artifacts.mkdir(parents=True,exist_ok=True)
root=pathlib.Path(tempfile.mkdtemp(prefix='xmind-native-v2-final-'));profile=root/'独占 profile';sha=lambda b:hashlib.sha256(b).hexdigest()
report={'schemaVersion':1,'scope':'real Windows native dialogs / isolated HTTP disk-save / crash recovery only','startedAt':datetime.datetime.now(datetime.timezone.utc).isoformat(),'exePath':str(exe),'exeSha256':sha(exe.read_bytes()),'temporaryRoot':str(root),'profileDir':str(profile),'realUserProfileUsed':False,'nativeAutomation':'ctypes EnumWindows/GetWindowThreadProcessId; own launched PID only; WM_SETTEXT observed filename Edit, WM_COMMAND; no global keys','runnerPath':__file__,'runnerSha256':sha(pathlib.Path(__file__).read_bytes()),'tests':[],'requests':[],'dialogs':[],'processes':[],'screenshots':[],'limitations':['No browser UI, Go, unit or mock tests executed','No original XMind application interoperability check','Preliminary DirectUI overwrite probe incorrectly expected Static filename text / IDYES; corrected to bounded WM_GETTEXT captions, PID-verified actual Yes BM_CLICK plus dialog-only screenshot. Preliminary revision conflict was stale harness state after cleanup, not a product failure','Preliminary automation attempt used GetWindowText on cross-process Edit, which cannot read control contents; corrected to bounded WM_GETTEXT. Preliminary harness failure is not product evidence']}
processes=[];state={}
u=ctypes.WinDLL('user32',use_last_error=True);g=ctypes.WinDLL('gdi32',use_last_error=True);CB=ctypes.WINFUNCTYPE(W.BOOL,W.HWND,W.LPARAM)
u.GetWindowThreadProcessId.argtypes=[W.HWND,ctypes.POINTER(W.DWORD)];u.GetWindowTextW.argtypes=[W.HWND,W.LPWSTR,ctypes.c_int];u.GetClassNameW.argtypes=[W.HWND,W.LPWSTR,ctypes.c_int];u.GetDlgCtrlID.argtypes=[W.HWND];u.IsWindowVisible.argtypes=[W.HWND];u.PostMessageW.argtypes=[W.HWND,W.UINT,W.WPARAM,W.LPARAM]
u.SendMessageTimeoutW.argtypes=[W.HWND,W.UINT,W.WPARAM,W.LPARAM,W.UINT,W.UINT,ctypes.POINTER(ctypes.c_size_t)];u.SendMessageTimeoutW.restype=W.LPARAM
u.GetWindowRect.argtypes=[W.HWND,ctypes.POINTER(W.RECT)];u.GetWindowDC.argtypes=[W.HWND];u.GetWindowDC.restype=W.HDC;u.ReleaseDC.argtypes=[W.HWND,W.HDC];u.PrintWindow.argtypes=[W.HWND,W.HDC,W.UINT]
g.CreateCompatibleDC.argtypes=[W.HDC];g.CreateCompatibleDC.restype=W.HDC;g.CreateCompatibleBitmap.argtypes=[W.HDC,ctypes.c_int,ctypes.c_int];g.CreateCompatibleBitmap.restype=W.HBITMAP;g.SelectObject.argtypes=[W.HDC,W.HANDLE];g.SelectObject.restype=W.HANDLE;g.DeleteObject.argtypes=[W.HANDLE];g.DeleteDC.argtypes=[W.HDC]
class BIH(ctypes.Structure):
 _fields_=[('size',W.DWORD),('width',W.LONG),('height',W.LONG),('planes',W.WORD),('bitcount',W.WORD),('compression',W.DWORD),('sizeimage',W.DWORD),('xppm',W.LONG),('yppm',W.LONG),('clrused',W.DWORD),('clrimportant',W.DWORD)]
class BI(ctypes.Structure):_fields_=[('header',BIH),('colors',W.DWORD*3)]
g.GetDIBits.argtypes=[W.HDC,W.HBITMAP,W.UINT,W.UINT,ctypes.c_void_p,ctypes.POINTER(BI),W.UINT]
def wintext(h):
 b=ctypes.create_unicode_buffer(4096);res=ctypes.c_size_t();u.SendMessageTimeoutW(h,0xD,len(b),ctypes.addressof(b),2,1000,ctypes.byref(res));return b.value
def winclass(h):
 b=ctypes.create_unicode_buffer(128);u.GetClassNameW(h,b,len(b));return b.value
def winpid(h):
 v=W.DWORD();u.GetWindowThreadProcessId(h,ctypes.byref(v));return v.value
def windows(pid,child=None):
 items=[]
 @CB
 def cb(h,l):
  if winpid(h)==pid:items.append({'hwnd':int(h),'pid':pid,'class':winclass(h),'text':wintext(h),'id':u.GetDlgCtrlID(h),'visible':bool(u.IsWindowVisible(h))})
  return True
 if child:u.EnumChildWindows(W.HWND(child),cb,0)
 else:u.EnumWindows(cb,0)
 return items
def dialogs(pid):return [v for v in windows(pid) if v['class']=='#32770' and v['visible']]
def send(pid,h,msg,w,l):
 assert winpid(h)==pid,'Refusing foreign window';res=ctypes.c_size_t();assert u.SendMessageTimeoutW(h,msg,w,l,2,3000,ctypes.byref(res)),'Window message timeout';return res.value
def post(pid,h,id):
 assert winpid(h)==pid,'Refusing foreign window';assert u.PostMessageW(h,0x111,id,0),'PostMessage failed'
def cancel_own(p):
 if p.poll() is None:
  for d in dialogs(p.pid):post(p.pid,d['hwnd'],2)
def screenshot(pid,h,name):
 assert winpid(h)==pid;r=W.RECT();assert u.GetWindowRect(h,ctypes.byref(r));width=r.right-r.left;height=r.bottom-r.top;assert 0<width<5000 and 0<height<5000
 dc=u.GetWindowDC(h);mem=g.CreateCompatibleDC(dc);bitmap=g.CreateCompatibleBitmap(dc,width,height);old=g.SelectObject(mem,bitmap)
 try:
  assert u.PrintWindow(h,mem,0),'PrintWindow failed';g.SelectObject(mem,old);info=BI();info.header=BIH(ctypes.sizeof(BIH),width,-height,1,32,0,0,0,0,0,0);buf=ctypes.create_string_buffer(width*height*4);assert g.GetDIBits(mem,bitmap,0,height,buf,ctypes.byref(info),0)==height
  image=Image.frombytes('RGB',(width,height),buf.raw,'raw','BGRX');assert len(set(image.resize((40,30)).getdata()))>8,'Blank screenshot';dest=artifacts/name;image.save(dest);report['screenshots'].append({'file':str(dest),'pid':pid,'hwnd':h,'rect':{'left':r.left,'top':r.top,'right':r.right,'bottom':r.bottom},'method':'PrintWindow only own HWND; no desktop capture','sha256':sha(dest.read_bytes())})
 finally:g.DeleteObject(bitmap);g.DeleteDC(mem);u.ReleaseDC(h,dc)
def record(name,status,details):
 report['tests'].append({'name':name,'status':status,'details':details});print(status.upper(),name,json.dumps(details,ensure_ascii=False),flush=True)
def run(name,func):
 try:record(name,'pass',func());return True
 except Exception as e:record(name,'fail',{'error':str(e),'traceback':traceback.format_exc()});return False
class Client:
 def __init__(self):
  self.p=subprocess.Popen([str(exe),'gui','--no-browser','--profile-dir',str(profile)],stderr=subprocess.PIPE,stdout=subprocess.DEVNULL);processes.append(self.p);self.log=[];q=[]
  def stderr():
   for raw in iter(self.p.stderr.readline,b''):
    line=raw.decode('utf-8',errors='replace').strip();self.log.append(line);m=re.search(r'http://127\.0\.0\.1:\d+/',line)
    if m:q.append(m.group())
  threading.Thread(target=stderr,daemon=True).start();end=time.monotonic()+12
  while not q and self.p.poll() is None and time.monotonic()<end:time.sleep(.05)
  assert q,'No loopback URL on stderr: '+str(self.log);self.url=q[0];html=urllib.request.urlopen(self.url,timeout=5).read().decode('utf-8');m=re.search(r'name="xmind-token" content="([^"]+)"',html);assert m,'Missing HTML meta token';self.token=m.group(1);self.s=None
  report['processes'].append({'pid':self.p.pid,'arguments':[str(exe),'gui','--no-browser','--profile-dir',str(profile)],'address':self.url,'stderr':self.log,'tokenObtainedFromHTML':True})
 def raw(self,path,body=None):
  headers={'X-XMind-Token':self.token,'Origin':self.url.rstrip('/')};payload=None
  if body is not None:payload=json.dumps(body,ensure_ascii=False).encode('utf-8');headers['Content-Type']='application/json'
  req=urllib.request.Request(self.url+path.lstrip('/'),data=payload,headers=headers)
  try:
   with urllib.request.urlopen(req,timeout=40) as r:status=r.status;b=r.read()
  except urllib.error.HTTPError as e:status=e.code;b=e.read()
  if path=='/api/export':return status,b
  parsed=json.loads(b);report['requests'].append({'pid':self.p.pid,'endpoint':path,'body':body,'status':status,'response':parsed});return status,parsed
 def api(self,path,body=None):
  status,res=self.raw(path,body);assert status==200 and res.get('ok'),(status,res);d=res['data']
  if isinstance(d,dict) and 'document' in d:self.s=d
  return d
 def rev(self):return self.s['revision'] if self.s else self.api('/api/recent')['revision']
 def edit(self,title):return self.api('/api/apply',{'expectedRevision':self.rev(),'operations':[{'op':'update','id':'r1','title':title}]})
 def export(self):
  code,data=self.raw('/api/export');assert code==200;return data
 def stop(self,forced=False):
  if forced:self.p.kill()
  else:self.api('/api/shutdown',{'expectedRevision':self.rev()})
  code=self.p.wait(8);report['processes'][-1]['exitCode']=code;report['processes'][-1]['termination']='forced own Popen.kill' if forced else 'api/shutdown';return code
 def native(self,path,body,target=None,cancel=False,overwrite=False,capture=None):
  result={};start=time.monotonic();pid=self.p.pid
  def worker():
   try:result['response']=self.raw(path,body)
   except Exception as e:result['error']=repr(e)
  t=threading.Thread(target=worker,daemon=True);t.start()
  try:
   end=time.monotonic()+12;d=None
   while time.monotonic()<end:
    choices=dialogs(pid)
    if choices:d=choices[0];break
    if not t.is_alive():break
    time.sleep(.05)
   assert d,'Real native dialog not observed; '+repr(result);h=d['hwnd'];children=windows(pid,h);entry={'endpoint':path,'pid':pid,'dialog':d,'children':children,'target':str(target) if target else None,'cancelledByAutomation':cancel,'overwritePrompt':None};report['dialogs'].append(entry)
   if target:
    edits=[v for v in children if v['class']=='Edit' and v['visible']];assert len(edits)==1,'Ambiguous filename Edit';eh=edits[0]['hwnd'];buf=ctypes.create_unicode_buffer(str(target));send(pid,eh,0xC,0,ctypes.addressof(buf));assert wintext(eh)==str(target),'Unicode filename not accepted';entry['verifiedFilenameControl']=wintext(eh)
   time.sleep(.2)
   if capture:
    try:screenshot(pid,h,capture)
    except Exception as e:entry['screenshotError']=repr(e)
   post(pid,h,2 if cancel else 1)
   if overwrite:
    end=time.monotonic()+10;prompt=None
    while time.monotonic()<end:
     choices=[v for v in dialogs(pid) if v['hwnd']!=h]
     if choices:prompt=choices[0];break
     if not t.is_alive():break
     time.sleep(.05)
    assert prompt,'Windows overwrite prompt not observed';ph=prompt['hwnd'];controls=windows(pid,ph);entry['overwritePrompt']={'dialog':prompt,'children':controls};assert prompt['text']=='确认另存为','Unexpected overwrite dialog';yes=[v for v in controls if v['class']=='Button' and (v['text'].startswith('是') or v['text'].lower().startswith('yes'))];no=[v for v in controls if v['class']=='Button' and (v['text'].startswith('否') or v['text'].lower().startswith('no'))];assert len(yes)==1 and len(no)==1,'Cannot identify actual Yes/No controls';screenshot(pid,ph,'v2-native-overwrite-confirm.png');entry['overwritePrompt']['confirmationMethod']='BM_CLICK actual PID-verified Yes button by observed caption';send(pid,yes[0]['hwnd'],0xF5,0,0)
   t.join(12);assert not t.is_alive(),'HTTP still blocked after native action';assert 'error' not in result,result;status,res=result['response'];assert status==200 and res.get('ok'),(status,res);data=res['data']
   if 'document' in data:self.s=data
   entry['durationSeconds']=round(time.monotonic()-start,3);entry['responseStatus']=status;return data,entry
  finally:
   if t.is_alive():cancel_own(self.p);t.join(4)
 def no_dialog_save(self):
  result={};seen=[];rev=self.rev()
  def worker():
   try:result['response']=self.raw('/api/save',{'expectedRevision':rev})
   except Exception as e:result['error']=repr(e)
  t=threading.Thread(target=worker,daemon=True);t.start();end=time.monotonic()+10
  try:
   while t.is_alive() and time.monotonic()<end:seen.extend(dialogs(self.p.pid));time.sleep(.005)
   t.join(.5);assert not t.is_alive(),'Authorized save blocked';assert not seen,'Authorized save opened native dialog';assert 'error' not in result,result;status,res=result['response']
   if status==200:self.s=res['data']
   return status,res
  finally:
   if t.is_alive():cancel_own(self.p);t.join(3)
def fixture(title):
 content=[{'id':'s1','class':'sheet','title':'主画布 中文','vendorSheet':{'retain':'原样'},'rootTopic':{'id':'r1','class':'topic','title':title,'vendorRoot':{'opaque':[1,'中文']},'children':{'attached':[{'id':'child1','class':'topic','title':'子主题 一','children':{'attached':[]}}]}}},{'id':'s2','class':'sheet','title':'第二画布','rootTopic':{'id':'r2','class':'topic','title':'第二中心','children':{'attached':[]}}}];b=io.BytesIO()
 with zipfile.ZipFile(b,'w',zipfile.ZIP_DEFLATED) as z:
  z.writestr('content.json',json.dumps(content,ensure_ascii=False));z.writestr('metadata.json',json.dumps({'dataStructureVersion':'2','activeSheetId':'s1','vendorMetadata':'must remain'}));z.writestr('manifest.json',json.dumps({'file-entries':{'content.json':{},'metadata.json':{},'resources/opaque.bin':{}},'vendorManifest':73}));z.writestr('resources/opaque.bin',bytes(range(256))*17);z.writestr('attachments/中文 空格.txt','未引用资源仍须保留\n'.encode())
 return b.getvalue()
def entries(data):
 with zipfile.ZipFile(io.BytesIO(data)) as z:return {name:z.read(name) for name in z.namelist()}
def title(data):return json.loads(entries(data)['content.json'])[0]['rootTopic']['title']
def retained(data):
 initial=entries(original);saved=entries(data);assert set(initial)==set(saved);assert all(initial[n]==saved[n] for n in initial if n!='content.json');c=json.loads(saved['content.json']);assert len(c)==2 and c[0]['vendorSheet']=={'retain':'原样'} and c[0]['rootTopic']['vendorRoot']=={'opaque':[1,'中文']};assert c[1]==json.loads(initial['content.json'])[1];return {'entries':sorted(saved),'opaqueBinarySha256':sha(saved['resources/opaque.bin']),'secondSheetAndUnknownFieldsRetained':True}
src=root/'中文 原始 导图.xmind';dest=root/'保存目录 中文'/'新中文 保存文件.xmind';dest.parent.mkdir();existing=root/'已存在 覆盖目标.xmind';recovered=root/'恢复 后重新确认保存.xmind';original=fixture('原始标题 中文');src.write_bytes(original);old_existing=fixture('覆盖前旧文件');existing.write_bytes(old_existing)
try:
 v=subprocess.run([str(exe),'--version'],capture_output=True,timeout=6);report['version']={'exitCode':v.returncode,'stdout':v.stdout.decode('utf8',errors='replace'),'stderr':v.stderr.decode('utf8',errors='replace')};c=Client()
 def initial():
  r=c.api('/api/recent');status,d=c.raw('/api/document');assert r['revision']==0 and r['recentFiles']==[];assert status==404 and d['error']['code']=='NO_DOCUMENT';return {'initialRecent':r,'documentHTTP':status,'noEmptyDocumentCreated':True}
 run('isolated_start_and_GET_recent',initial)
 def open_test():
  d,e=c.native('/api/files/open',{'expectedRevision':c.rev()},src,capture='v2-native-open.png');assert d['filename']==src.name and d['path']=='' and not d['canSave'] and not d['dirty'] and d['savedAt']=='';assert c.export()==original;return {'pid':c.p.pid,'dialogHWND':e['dialog']['hwnd'],'unicodePath':str(src),'filename':d['filename'],'canSave':d['canSave'],'dirty':d['dirty'],'savedAt':d['savedAt'],'archiveByteExact':True}
 assert run('real_native_open_unicode_space_path',open_test),'Native open prerequisite failed'
 def first_save():
  d=c.edit('真实修改 第一版');assert d['dirty'] and not d['canSave'];saved,e=c.native('/api/save',{'expectedRevision':c.rev()},dest,capture='v2-native-save.png');disk=dest.read_bytes();assert title(disk)=='真实修改 第一版';assert src.read_bytes()==original;assert saved['canSave'] and not saved['dirty'] and saved['path']==str(dest) and saved['savedAt'];datetime.datetime.fromisoformat(saved['savedAt'].replace('Z','+00:00'));state['firstSaved']=disk;return {'originalSha256Unchanged':sha(src.read_bytes()),'savedFile':str(dest),'savedSha256':sha(disk),'canSave':saved['canSave'],'dirty':saved['dirty'],'savedAt':saved['savedAt'],'retention':retained(disk)}
 assert run('real_native_first_save_new_unicode_path_and_disk',first_save),'First save prerequisite failed'
 def undo_test():
  savedat=c.s['savedAt'];assert c.s['canUndo'];d=c.api('/api/undo',{'expectedRevision':c.rev()});assert d['document']['sheets'][0]['root']['title']=='原始标题 中文' and d['dirty'] and d['canSave'] and d['savedAt']==savedat;assert dest.read_bytes()==state['firstSaved'];r=c.api('/api/redo',{'expectedRevision':c.rev()});assert not r['dirty'] and r['document']['sheets'][0]['root']['title']=='真实修改 第一版';return {'undoAfterDiskSave':True,'undoDirty':d['dirty'],'diskUnaffectedByUndo':True,'redoMatchesSavedBaseline':not r['dirty']}
 run('undo_redo_history_survives_real_disk_save',undo_test)
 def second_save():
  prior=dest.read_bytes();savedat=c.s['savedAt'];before=set(dest.parent.glob(dest.name+'.*.bak'));c.edit('真实修改 第二版 CtrlS');code,res=c.no_dialog_save();assert code==200 and res['ok'],(code,res);d=res['data'];backups=list(set(dest.parent.glob(dest.name+'.*.bak'))-before);assert len(backups)==1 and backups[0].read_bytes()==prior;assert title(dest.read_bytes())=='真实修改 第二版 CtrlS' and not d['dirty'] and d['canSave'] and d['savedAt']!=savedat;assert src.read_bytes()==original;return {'api':'/api/save','ownDialogObserved':False,'backupFile':str(backups[0]),'backupSha256':sha(backups[0].read_bytes()),'previousTargetSha256':sha(prior),'canSave':d['canSave'],'dirty':d['dirty'],'savedAt':d['savedAt'],'retention':retained(dest.read_bytes())}
 assert run('authorized_CtrlS_API_no_dialog_exact_backup',second_save),'Authorized save prerequisite failed'
 def cancel_test():
  c.edit('取消另存仍保留的未保存修改');memory=c.export();before=c.s.copy();disk=dest.read_bytes();r,e=c.native('/api/save',{'expectedRevision':c.rev(),'saveAs':True},cancel=True);assert r=={'cancelled':True};d=c.api('/api/document');assert d['dirty'] and d['revision']==before['revision'] and d['savedAt']==before['savedAt'] and d['path']==before['path'];assert c.export()==memory and dest.read_bytes()==disk;return {'cancelResponse':r,'dirtyAfterCancel':d['dirty'],'revisionUnchanged':True,'memoryAndDiskUnchanged':True,'dialogHWND':e['dialog']['hwnd']}
 run('real_native_saveAs_cancel_preserves_dirty',cancel_test)
 def overwrite_test():
  before=set(root.glob(existing.name+'.*.bak'));r,e=c.native('/api/save',{'expectedRevision':c.rev(),'saveAs':True},existing,overwrite=True,capture='v2-native-save-overwrite.png');backups=list(set(root.glob(existing.name+'.*.bak'))-before);assert len(backups)==1 and backups[0].read_bytes()==old_existing;assert title(existing.read_bytes())=='取消另存仍保留的未保存修改' and not r['dirty'] and r['canSave'] and r['path']==str(existing);return {'actualWindowsOverwritePrompt':e['overwritePrompt'],'ownedTarget':str(existing),'backupFile':str(backups[0]),'backupEqualsPriorTarget':True,'savedSha256':sha(existing.read_bytes())}
 run('real_native_saveAs_existing_target_Windows_confirmation',overwrite_test)
 def external_conflict():
  c.edit('磁盘冲突时内存未保存完整包');before=c.s.copy();memory=c.export();target=pathlib.Path(c.s['path']);external=fixture('外部程序 新磁盘版本');target.write_bytes(external);code,res=c.no_dialog_save();assert code==422 and res['error']['code']=='HASH_CONFLICT',(code,res);d=c.api('/api/document');assert d['dirty'] and d['revision']==before['revision'] and d['savedAt']==before['savedAt'];assert c.export()==memory and target.read_bytes()==external and src.read_bytes()==original;state['crashMemory']=memory;state['crashRecent']=d['recentFiles'];return {'HTTP':code,'error':res['error'],'dirtyAfterFailure':d['dirty'],'revisionAndSavedAtUnchanged':True,'memorySha256':sha(memory),'externalDiskSha256':sha(external),'externalDiskNotOverwritten':True}
 assert run('external_change_rejects_save_preserves_memory',external_conflict),'Conflict prerequisite failed'
 def checkpoint():
  end=time.monotonic()+8;rec=None
  while time.monotonic()<end:
   try:
    rec=json.loads((profile/'recovery.json').read_text('utf8'))
    if base64.b64decode(rec['archive'])==state['crashMemory']:break
   except (OSError,json.JSONDecodeError):pass
   time.sleep(.1)
  assert rec and base64.b64decode(rec['archive'])==state['crashMemory'];s=c.api('/api/recovery/status',{});assert s['available'] and not s.get('error');return {'recoveryFile':str(profile/'recovery.json'),'archiveSha256':rec['archiveHash'],'revision':rec['revision'],'fullArchiveByteExact':True,'status':s}
 assert run('real_recovery_checkpoint_contains_complete_archive',checkpoint),'Checkpoint prerequisite failed';c.stop(forced=True);c=Client()
 def restart_recent():
  r=c.api('/api/recent');assert r['recentFiles']==state['crashRecent'];status,doc=c.raw('/api/document');assert status==404 and doc['error']['code']=='NO_DOCUMENT';return {'newPID':c.p.pid,'sameIsolatedProfile':str(profile),'recentFiles':r['recentFiles'],'revision':r['revision'],'noAutoOverwriteOrEmptyDocument':True}
 run('force_kill_own_PID_restart_persisted_recent',restart_recent)
 def recover():
  s=c.api('/api/recovery/status',{});assert s['available'];r=c.api('/api/recovery/restore',{'expectedRevision':c.rev()});memory=c.export();assert memory==state['crashMemory'];assert r['dirty'] and not r['canSave'] and r['path']=='' and r['savedAt']=='';return {'archiveSha256':sha(memory),'byteExactPreCrashArchive':True,'dirty':r['dirty'],'canSave':r['canSave'],'path':r['path'],'savedAt':r['savedAt'],'retention':retained(memory)}
 assert run('crash_recovery_restore_complete_package_no_target_authorization',recover),'Restore prerequisite failed'
 def restore_save_undo():
  prior=c.export();c.edit('恢复后编辑 然后保存');r,e=c.native('/api/save',{'expectedRevision':c.rev()},recovered,capture='v2-native-save-recovered.png');assert not r['dirty'] and r['canSave'] and title(recovered.read_bytes())=='恢复后编辑 然后保存';disk=recovered.read_bytes();d=c.api('/api/undo',{'expectedRevision':c.rev()});assert c.export()==prior and d['dirty'] and d['canSave'];assert recovered.read_bytes()==disk;return {'recoveryFirstSaveRealDialog':True,'savedPath':str(recovered),'undoAfterRecoveredEditAndSave':True,'undoArchiveEqualsRestoredSnapshot':True,'diskRetainsSavedEdit':True,'canSaveAfterUndo':d['canSave'],'dirtyAfterUndo':d['dirty']}
 run('recovery_then_real_save_then_undo',restore_save_undo)
 def close_test():
  status,res=c.raw('/api/close',{'expectedRevision':c.rev(),'discard':False});assert status==409 and res['error']['code']=='UNSAVED_CHANGES';r=c.api('/api/close',{'expectedRevision':c.rev(),'discard':True});assert r['closed'];docstatus,doc=c.raw('/api/document');assert docstatus==404;assert not (profile/'recovery.json').exists();c.s=None;state['cleanRecent']=c.api('/api/recent')['recentFiles'];return {'dirtyCloseHTTP':status,'dirtyCloseCode':res['error']['code'],'explicitDiscardClose':r,'recoveryRemoved':True}
 run('real_HTTP_close_dirty_guard_explicit_discard',close_test);c.stop();c=Client()
 def final_restart():
  r=c.api('/api/recent');s=c.api('/api/recovery/status',{});assert r['recentFiles']==state['cleanRecent'];assert not s['available'];assert src.read_bytes()==original;return {'recentFilesPersistedAfterNormalExit':r['recentFiles'],'recoveryUnavailableAfterDiscard':not s['available'],'originalUnchangedThroughAllFlows':True}
 run('normal_exit_restart_recent_and_discard_persistence',final_restart);c.stop()
except Exception as e:report['fatalError']={'error':str(e),'traceback':traceback.format_exc()};print('FATAL',traceback.format_exc(),flush=True)
finally:
 for p in processes:
  if p.poll() is None:
   cancel_own(p);time.sleep(.2)
   if p.poll() is None:p.kill()
   try:p.wait(5)
   except subprocess.TimeoutExpired:pass
 report['allSpawnedProcessesStopped']=all(p.poll() is not None for p in processes);report['finalExeSha256']=sha(exe.read_bytes());report['exeUnchangedDuringTest']=report['exeSha256']==report['finalExeSha256'];report['finishedAt']=datetime.datetime.now(datetime.timezone.utc).isoformat()
 expected=['isolated_start_and_GET_recent','real_native_open_unicode_space_path','real_native_first_save_new_unicode_path_and_disk','undo_redo_history_survives_real_disk_save','authorized_CtrlS_API_no_dialog_exact_backup','real_native_saveAs_cancel_preserves_dirty','real_native_saveAs_existing_target_Windows_confirmation','external_change_rejects_save_preserves_memory','real_recovery_checkpoint_contains_complete_archive','force_kill_own_PID_restart_persisted_recent','crash_recovery_restore_complete_package_no_target_authorization','recovery_then_real_save_then_undo','real_HTTP_close_dirty_guard_explicit_discard','normal_exit_restart_recent_and_discard_persistence']
 for name in expected:
  if not any(t['name']==name for t in report['tests']):record(name,'skip',{'reason':'Earlier prerequisite/fatal error prevented execution; no mock substitute'})
 report['summary']={s:sum(t['status']==s for t in report['tests']) for s in ['pass','fail','skip']};report['overall']='pass' if not report['summary']['fail'] and not report['summary']['skip'] and not report.get('fatalError') else 'fail';path=artifacts/'native-v2-results.json';path.write_text(json.dumps(report,ensure_ascii=False,indent=2),encoding='utf8');print('REPORT',str(path),json.dumps(report['summary']),'finalExeSha256',report['finalExeSha256'],flush=True)
