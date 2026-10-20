"""Cancel a native dialog only for the explicitly supplied test child PID."""
import ctypes
from ctypes import wintypes
import sys
import time

pid = int(sys.argv[1])
u = ctypes.WinDLL('user32', use_last_error=True)
u.EnumWindows.argtypes = [ctypes.WINFUNCTYPE(wintypes.BOOL, wintypes.HWND, wintypes.LPARAM), wintypes.LPARAM]
u.GetWindowThreadProcessId.argtypes = [wintypes.HWND, ctypes.POINTER(wintypes.DWORD)]
u.GetClassNameW.argtypes = [wintypes.HWND, wintypes.LPWSTR, ctypes.c_int]
u.IsWindowVisible.argtypes = [wintypes.HWND]
u.PostMessageW.argtypes = [wintypes.HWND, wintypes.UINT, wintypes.WPARAM, wintypes.LPARAM]
callback_type = ctypes.WINFUNCTYPE(wintypes.BOOL, wintypes.HWND, wintypes.LPARAM)
for _ in range(150):
    dialogs = []
    @callback_type
    def inspect(h, _):
        owner = wintypes.DWORD()
        u.GetWindowThreadProcessId(h, ctypes.byref(owner))
        if owner.value == pid and u.IsWindowVisible(h):
            cls = ctypes.create_unicode_buffer(128)
            u.GetClassNameW(h, cls, 128)
            if cls.value == '#32770':
                dialogs.append(h)
        return True
    u.EnumWindows(inspect, 0)
    if dialogs:
        if not u.PostMessageW(dialogs[0], 0x111, 2, 0):
            raise ctypes.WinError(ctypes.get_last_error())
        print('cancelled-owned-save-dialog')
        break
    time.sleep(.05)
else:
    raise RuntimeError('No native dialog belonging to the test process appeared')
