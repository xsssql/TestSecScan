# 按 pid 找 TssLauncher 的全部窗口（含隐藏），唤起并截图
import ctypes, sys, time
from ctypes import wintypes
from PIL import ImageGrab

user32 = ctypes.windll.user32
import subprocess
out = subprocess.run(["tasklist", "/FI", "IMAGENAME eq TssLauncher.exe", "/FO", "CSV", "/NH"],
                     capture_output=True).stdout.decode("gbk", "replace").strip()
pid = None
for line in out.splitlines():
    if "TssLauncher" in line:
        pid = int(line.split('","')[1]); break
print("pid:", pid)
if not pid:
    sys.exit(2)

EnumWindows = user32.EnumWindows
GetWindowTextW = user32.GetWindowTextW
GetWindowRect = user32.GetWindowRect
IsWindowVisible = user32.IsWindowVisible
found = []
WNDENUMPROC = ctypes.WINFUNCTYPE(wintypes.BOOL, wintypes.HWND, wintypes.LPARAM)

def cb(hwnd, lparam):
    p = wintypes.DWORD()
    user32.GetWindowThreadProcessId(hwnd, ctypes.byref(p))
    if p.value == pid:
        buf = ctypes.create_unicode_buffer(256)
        GetWindowTextW(hwnd, buf, 256)
        rect = wintypes.RECT()
        GetWindowRect(hwnd, ctypes.byref(rect))
        found.append((hwnd, buf.value, IsWindowVisible(hwnd),
                      rect.left, rect.top, rect.right, rect.bottom))
    return True

EnumWindows(WNDENUMPROC(cb), 0)
print("windows of pid:", found)

# 主窗口 = 有标题的最大窗口；优先精确标题
titled = [f for f in found if f[1].strip()]
print("titled windows:", titled)
if titled:
    big = max(titled, key=lambda x: (x[5]-x[3]) * (x[6]-x[4]))
else:
    big = max(found, key=lambda x: (x[5]-x[3]) * (x[6]-x[4]))
hwnd, title, vis, l, t, r, b = big
user32.ShowWindow(hwnd, 9)   # SW_RESTORE
user32.SetForegroundWindow(hwnd)
time.sleep(1.2)
rect = wintypes.RECT()
GetWindowRect(hwnd, ctypes.byref(rect))
w, h = rect.right - rect.left, rect.bottom - rect.top
print("after show:", title, rect.left, rect.top, w, h)
img = ImageGrab.grab(bbox=(rect.left, rect.top, rect.right, rect.bottom))
img.save(r"Q:\code\go\TestSecScan\TSS\TssLauncher\_uicapture.png")
print("saved", img.size)
