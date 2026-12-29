# appicon.png -> 多尺寸 icon.ico（wails 构建用）
from PIL import Image

src = Image.open(r"Q:\code\go\TestSecScan\TSS\TssLauncher\build\appicon.png").convert("RGBA")
print("source:", src.size)
if src.width != src.height:
    side = min(src.size)
    left = (src.width - side) // 2
    top = (src.height - side) // 2
    src = src.crop((left, top, left + side, top + side))

sizes = [(16,16),(24,24),(32,32),(48,48),(64,64),(128,128),(256,256)]
dst = src.resize((256,256), Image.LANCZOS)
dst.save(r"Q:\code\go\TestSecScan\TSS\TssLauncher\build\windows\icon.ico",
         format="ICO", sizes=sizes)
src.resize((512,512), Image.LANCZOS).save(
    r"Q:\code\go\TestSecScan\TSS\TssLauncher\frontend\dist\assets\logo.png")
print("icon.ico + logo.png written")
