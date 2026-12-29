# 提取 index.html 的主 <script> 内容并用 node --check 验证语法
import re, subprocess, sys

html = open(r"Q:\code\go\TestSecScan\TSS\TssLauncher\frontend\dist\index.html", encoding="utf-8").read()
scripts = re.findall(r"<script>(.*?)</script>", html, re.S)
print("inline script blocks:", len(scripts))
for i, s in enumerate(scripts):
    p = rf"Q:\code\go\TestSecScan\TSS\TssLauncher\_script{i}.js"
    open(p, "w", encoding="utf-8").write(s)
    r = subprocess.run(["node", "--check", p], capture_output=True)
    print(f"block {i}: exit={r.returncode}")
    if r.returncode != 0:
        print(r.stderr.decode("utf-8", "replace")[:2000])
