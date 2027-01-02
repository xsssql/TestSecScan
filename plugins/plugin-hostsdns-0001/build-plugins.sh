#!/usr/bin/env bash
# build-plugins.sh —— 构建插件 **全部 wasm 目标**（Controller / scan / aiagent）。
#
# 背景：插件源码目录里的 .go 文件带 `//go:build ignore`（防止被主模块 `go build ./...` 当自身代码编译），
# 因此**不能原地编译** —— 必须先把带该 tag 的文件复制到临时目录并剥掉该行，再编译。
# 这个脚本把这套"复制 → 剥 tag → 编译 → 落 build/"流程固定下来，供第三方开发者照抄。
#
# ★ 构建模式（buildmode）不再在脚本里按端硬编码 —— 改为**读源码自声明**：
#   源码头注释里的 `//tss:buildmode <c-shared|command>` 就是唯一事实来源。
#   这与构建服务（TestSecVulnService/internal/buildwasm）完全同一套口径：同一份源码
#   交给本脚本或交给构建服务，都会得到同样的产物形态。
#   - scan         应用插件：宿主清空 _start、改调 _initialize + 直调 应用_* 导出 ⇒ 必须 c-shared
#   - controller  订阅式插件：宿主实例化后直接调 _start（读 stdin/写 stdout）    ⇒ 普通命令模块
#   - aiagent     订阅式插件：优先 _start、退回 plugin_handle                    ⇒ 普通命令模块
#   没写指令时按端兜底：scan → c-shared，其余 → 普通模式。
#
# 用法（在插件根目录执行）：
#   bash build-plugins.sh
#
# 产物：
#   Plugin/Controller/<id>/build/controller.wasm
#   Plugin/scan/<id>/build/<id>.wasm
#   Plugin/aiagent/<id>/build/aiagent.wasm
#
# 注意（★ 另一个必踩的坑）：必须 `GOWORK=off`，否则 go.work 会把插件源码纳入主工程模块解析。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
ID="plugin-hostsdns-0001"

# declared_buildmode <srcdir> <target> —— 读源码 `//tss:buildmode` 自声明；缺省按端兜底。
# 输出：c-shared 或空（空 = 普通命令模块）。
declared_buildmode() {
  local srcdir="$1" target="$2"
  local mode=""
  # 只扫每个 .go 文件头部（指令按约定写在头注释），grep 首个命中即可。
  mode="$(grep -rhoE '^[[:space:]]*//[[:space:]]*tss:buildmode[[:space:]]*:?[[:space:]]*[A-Za-z-]+' "$srcdir"/*.go 2>/dev/null \
          | head -n1 \
          | sed -E 's#.*tss:buildmode[[:space:]]*:?[[:space:]]*##' || true)"
  case "$(printf '%s' "$mode" | tr '[:upper:]' '[:lower:]')" in
    c-shared|cshared|shared|library|lib) echo "c-shared"; return ;;
    command|exe|default|exec)           echo "";         return ;;
  esac
  # 未声明（或值无法识别）⇒ 按端兜底
  if [ "$(printf '%s' "$target" | tr '[:upper:]' '[:lower:]')" = "scan" ]; then
    echo "c-shared"
  else
    echo ""
  fi
}

build_one() {
  local srcdir="$1" outname="$2" outdir="$3" target="$4"
  local tmp
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' RETURN
  local n=0
  for f in "$srcdir"/*.go; do
    # 剥掉首行的 //go:build ignore
    sed '1{/^\/\/go:build ignore$/d}' "$f" > "$tmp/$(basename "$f")"
    n=$((n+1))
  done
  cp "$srcdir/go.mod" "$tmp/go.mod"

  # ★ 构建模式：读源码自声明（与构建服务同一套口径），缺省按端兜底。
  local bmode flag=""
  bmode="$(declared_buildmode "$srcdir" "$target")"
  if [ -n "$bmode" ]; then flag="-buildmode=$bmode"; fi

  mkdir -p "$outdir"
  ( cd "$tmp" && GOWORK=off GOOS=wasip1 GOARCH=wasm go build $flag -o "$outdir/$outname" . )
  local size
  size="$(find "$outdir/$outname" -printf '%s' 2>/dev/null || stat -c%s "$outdir/$outname")"
  echo "  ✓ $outname（$size bytes，$n 个源文件，buildmode=${bmode:-command}）"
}

echo "[1/3] Controller 端…"
build_one "$ROOT/Plugin/Controller/$ID/src" "controller.wasm" "$ROOT/Plugin/Controller/$ID/build" "controller"

echo "[2/3] scan 端…"
# 源目录历史名 wasmsrc，归一化后叫 src —— 两个都认，缺哪个报清楚。
SCAN_SRC="$ROOT/Plugin/scan/$ID/wasmsrc"
[ -d "$SCAN_SRC" ] || SCAN_SRC="$ROOT/Plugin/scan/$ID/src"
build_one "$SCAN_SRC" "$ID.wasm" "$ROOT/Plugin/scan/$ID/build" "scan"

echo "[3/3] aiagent 端…"
build_one "$ROOT/Plugin/aiagent/$ID/src" "aiagent.wasm" "$ROOT/Plugin/aiagent/$ID/build" "aiagent"

echo "完成。"
