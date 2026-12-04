import ctypes
import json
import sys
from ctypes import wintypes as W

sys.stdout.reconfigure(encoding='utf-8')
sys.stderr.reconfigure(encoding='utf-8')
pid, command = int(sys.argv[1]), sys.argv[2]
argument = sys.argv[3] if len(sys.argv) > 3 else ''
u = ctypes.WinDLL('user32', use_last_error=True)
CB = ctypes.WINFUNCTYPE(W.BOOL, W.HWND, W.LPARAM)
u.SendMessageTimeoutW.argtypes = [W.HWND, W.UINT, W.WPARAM, W.LPARAM, W.UINT, W.UINT, ctypes.POINTER(ctypes.c_size_t)]
u.SendMessageTimeoutW.restype = W.LPARAM
u.PostMessageW.argtypes = [W.HWND, W.UINT, W.WPARAM, W.LPARAM]
u.SetWindowPos.argtypes = [W.HWND, W.HWND, ctypes.c_int, ctypes.c_int, ctypes.c_int, ctypes.c_int, W.UINT]

def owner(h):
    value = W.DWORD()
    u.GetWindowThreadProcessId(h, ctypes.byref(value))
    return value.value

def text(h):
    buf = ctypes.create_unicode_buffer(4096)
    result = ctypes.c_size_t()
    u.SendMessageTimeoutW(h, 0xD, len(buf), ctypes.addressof(buf), 2, 1000, ctypes.byref(result))
    return buf.value

def windows(parent=None):
    result = []
    @CB
    def visit(h, _):
        if owner(h) == pid:
            cls = ctypes.create_unicode_buffer(128)
            u.GetClassNameW(h, cls, len(cls))
            result.append({'hwnd': int(h), 'class': cls.value, 'text': text(h), 'visible': bool(u.IsWindowVisible(h))})
        return True
    if parent:
        u.EnumChildWindows(W.HWND(parent), visit, 0)
    else:
        u.EnumWindows(visit, 0)
    return result

def send(h, msg, w=0, l=0):
    assert owner(h) == pid, 'Foreign window'
    result = ctypes.c_size_t()
    assert u.SendMessageTimeoutW(h, msg, w, l, 2, 2000, ctypes.byref(result)), 'Window message timed out'
    return result.value

roots = windows()
dialogs = [r for r in roots if r['visible'] and r['class'] == '#32770']
if command == 'list':
    print(json.dumps([dict(r, controls=windows(r['hwnd'])) for r in dialogs], ensure_ascii=False))
elif command == 'click':
    buttons = [c for d in dialogs for c in windows(d['hwnd']) if c['class'] == 'Button' and c['text'] == argument and c['visible']]
    assert len(buttons) == 1, json.dumps(dialogs, ensure_ascii=False)
    send(buttons[0]['hwnd'], 0xF5)
    print('{}')
elif command in ('filename', 'cancelFile'):
    assert len(dialogs) == 1, dialogs
    dialog = dialogs[0]
    if command == 'filename':
        edits = [c for c in windows(dialog['hwnd']) if c['class'] == 'Edit' and c['visible']]
        assert len(edits) == 1, edits
        buf = ctypes.create_unicode_buffer(argument)
        send(edits[0]['hwnd'], 0xC, 0, ctypes.addressof(buf))
        assert text(edits[0]['hwnd']) == argument
    assert owner(dialog['hwnd']) == pid
    u.PostMessageW(dialog['hwnd'], 0x111, 1 if command == 'filename' else 2, 0)
    print('{}')
elif command in ('close', 'resize', 'show'):
    main = [r for r in roots if r['class'] == 'WailsWebviewWindow' and r['text'] != '__wails_hidden_mainthread']
    assert len(main) == 1, main
    h = main[0]['hwnd']
    if command == 'close':
        u.PostMessageW(h, 0x10, 0, 0)
    elif command == 'show':
        u.ShowWindow(h, 9)
    else:
        width, height = map(int, argument.split(','))
        assert 960 <= width <= 3840 and 640 <= height <= 2160
        u.SetWindowPos(h, 0, 0, 0, width, height, 0x16)
    print('{}')
elif command == 'metrics':
    import subprocess
    script = '''[Console]::OutputEncoding=[Text.Encoding]::UTF8
$all=Get-CimInstance Win32_Process
$ids=[System.Collections.Generic.HashSet[int]]::new();[void]$ids.Add(PID_VALUE)
for($i=0;$i -lt 8;$i++) { foreach($p in $all) { if($ids.Contains([int]$p.ParentProcessId)) { [void]$ids.Add([int]$p.ProcessId) } } }
$values=@(foreach($idValue in $ids) { $p=Get-Process -Id $idValue -ErrorAction SilentlyContinue; if($p){ @{pid=$p.Id;name=$p.ProcessName;workingSet=$p.WorkingSet64;privateCommit=$p.PrivateMemorySize64} } })
$listeners=@(Get-NetTCPConnection -OwningProcess PID_VALUE -State Listen -ErrorAction SilentlyContinue | ForEach-Object { $_.LocalPort })
@{processes=$values;listeners=$listeners;workingSet=($values | Measure-Object workingSet -Sum).Sum;privateCommit=($values | Measure-Object privateCommit -Sum).Sum} | ConvertTo-Json -Depth 4 -Compress
'''.replace('PID_VALUE', str(pid))
    result = subprocess.run(['powershell', '-NoProfile', '-Command', script], capture_output=True, timeout=15)
    assert result.stdout, result.stderr.decode('utf-8', errors='replace')
    data = json.loads(result.stdout.decode('utf-8-sig'))
    data['workingSet'] = sum(v['workingSet'] for v in data['processes'])
    data['privateCommit'] = sum(v['privateCommit'] for v in data['processes'])
    print(json.dumps(data))
else:
    raise RuntimeError('Unknown command')
