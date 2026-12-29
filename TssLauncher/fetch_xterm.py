# 下载 xterm.js 资源（多源重试，诊断用脚本保留在工具目录）
import urllib.request, tarfile, io, os, sys

OUT = r"Q:\code\go\TestSecScan\TSS\TssLauncher\frontend\dist\xterm"
os.makedirs(OUT, exist_ok=True)

def fetch(url, timeout=30):
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.read()

def grab_tarball(pkg_url, wanted):
    data = fetch(pkg_url)
    tf = tarfile.open(fileobj=io.BytesIO(data), mode="r:gz")
    names = tf.getnames()
    got = []
    for w in wanted:
        cand = [n for n in names if n.endswith(w)]
        if not cand:
            print("missing in tar:", w, "have:", [n for n in names if "css" in n or "addon" in n][:12])
            continue
        content = tf.extractfile(cand[0]).read()
        fn = os.path.join(OUT, os.path.basename(cand[0]))
        open(fn, "wb").write(content)
        got.append(fn)
        print("ok", fn, len(content))
    return got

got = grab_tarball("https://registry.npmjs.org/@xterm/xterm/-/xterm-5.5.0.tgz",
                   ["lib/xterm.js", "css/xterm.css"])
ok = len(got) >= 1

if ok:
    try:
        grab_tarball("https://registry.npmjs.org/@xterm/addon-fit/-/addon-fit-0.10.0.tgz",
                     ["lib/addon-fit.js"])
    except Exception as e:
        print("fit fail:", e)

sys.exit(0 if ok else 1)
