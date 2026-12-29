# 下载 Vue3 全局构建（无 npm 打包，直接 <script> 使用）
import urllib.request, os

OUT = r"Q:\code\go\TestSecScan\TSS\TssLauncher\frontend\dist\vue"
os.makedirs(OUT, exist_ok=True)

def fetch(url):
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return r.read()

data = fetch("https://registry.npmjs.org/vue/-/vue-3.5.13.tgz")
import tarfile, io
tf = tarfile.open(fileobj=io.BytesIO(data), mode="r:gz")
names = tf.getnames()
cand = [n for n in names if n.endswith("dist/vue.global.prod.js")]
content = tf.extractfile(cand[0]).read()
fn = os.path.join(OUT, "vue.global.prod.js")
open(fn, "wb").write(content)
print("ok", fn, len(content))
