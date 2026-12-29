# 截取 TssLauncher 主窗口（诊断用）
import ctypes, sys, time
from ctypes import wintypes
from PIL import ImageGrab

user32 = ctypes.windll.user32
EnumWindows = user32.EnumWindows
GetWindowTextW = user32.GetWindowTextW
GetWindowRect = user32.GetWindowRect
IsWindowVisible = user32.IsWindowVisible

found = []
WNDENUMPROC = ctypes.WINFUNCTYPE(wintypes.BOOL, wintypes.HWND, wintypes.LPARAM)

def cb(hwnd, lparam):
    if IsWindowVisible(hwnd):
        buf = ctypes.create_unicode_buffer(256)
        GetWindowTextW(hwnd, buf, 256)
        t = buf.value
        if t and ("TSS" in t or "启动器" in t or "Launcher" in t):
            found.append((hwnd, t))
    return True

EnumWindows(WNDENUMPROC(cb), 0)
print("windows:", found)
if not found:
    sys.exit(2)

hwnd, title = max(found, key=lambda x: x[0])
user32.ShowWindow(hwnd, 9)
user32.SetForegroundWindow(hwnd)
time.sleep(1.0)
rect = wintypes.RECT()
GetWindowRect(hwnd, ctypes.byref(rect))
w, h = rect.right - rect.left, rect.bottom - rect.top
print("rect:", rect.left, rect.top, w, h, "title:", title)
img = ImageGrab.grab(bbox=(rect.left, rect.top, rect.right, rect.bottom))
img.save(r"Q:\code\go\TestSecScan\TSS\TssLauncher\_uicapture.png")
print("saved")
