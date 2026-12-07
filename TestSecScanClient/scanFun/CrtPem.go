package scanFun

import (
	"encoding/base64"
	"fmt"
	"github.com/TestSecTcpSec/mitmca"
	T "github.com/xsssql/tools/tools"
	"os"
	"path/filepath"
	"strings"
)

// 获取证书文件下载
func GetCertPath() string {
	// 获取可执行文件所在目录
	certPath := filepath.Join(T.GetRunPath(true), "ScanConfig")
	os.MkdirAll(certPath, 0755)
	return certPath
}

// htmlEscape 转义插入 HTML 的文本（指纹/来源等来自证书，虽是自产内容，
// 但下载页会被浏览器直接渲染，仍按不可信输入处理）
func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(s)
}

// buildCertDownloadPage 构建证书下载HTML页面。
//
// 参数：证书 PEM、代理监听地址、证书指纹、证书来源（controller/local）。
//
// 与旧版的差异（2026-09-23）：
//   - 下载文件名改为用户指定的 **root.cer / TestSecscan.pem**（旧版硬编码 TestSecScan-CA.*）；
//   - 增加 `http://tss` 与 `http://testsecscan` 的**别名说明**（用户要求的入口，
//     需要在 hosts 里指向代理机器）；
//   - 显示证书指纹与来源，便于多节点部署时确认"各节点用的是不是同一张证书"；
//   - 增加 Linux 的 `update-ca-trust`（RHEL 系）备选步骤。
//
// 2026-10-28 追加：Android 页签增加 `<subject_hash_old>.0` 证书下载。
// Android 系统证书库（/system/etc/security/cacerts/）只认这个文件名，旧流程要求用户
// 先装 openssl 再执行 `openssl x509 -subject_hash_old -in root.cer` 并手工改名；
// 现在由 mitmca.SubjectHashOld 在 Go 里直接算（算法与 OpenSSL 逐字节一致），
// 每台机器证书不同、文件名随证书自动变化。
func buildCertDownloadPage(certPEM []byte, listenAddr, fingerprint, source string, gm GMRootCertStatus) string {
	certB64 := base64.StdEncoding.EncodeToString(certPEM)

	// Android 系统证书库文件名 <subject_hash_old>.0。证书来自已解析成功的 CA，
	// 正常不会失败；万一失败退回通用名，保证页面仍能下载到证书本体。
	androidFile, err := mitmca.AndroidCertFileName(certPEM)
	if err != nil || androidFile == "" {
		androidFile = "TestSecscan.0"
	}

	// 国密根证书（2026-11-03）：与 RSA 那套并列展示。下载内容为空时页面上不会有
	// 对应按钮（bind 对不存在的元素直接返回）。
	gmCertB64 := ""
	gmAndroidFile := "TestSecscan-GM.0"
	if gm.Ready {
		gmCertB64 = base64.StdEncoding.EncodeToString(gm.CertPEM)
		if name, gerr := mitmca.GMAndroidCertFileName(gm.CertPEM); gerr == nil && name != "" {
			gmAndroidFile = name
		}
	}
	gmSection := buildGMDownloadSection(gm, gmAndroidFile)

	// 证书来源文案（内联在页面里，与四端语言包无关：这是**浏览器直接打开的独立页面**，
	// 不经过 GUI/节点语言包体系，故按页面自身的中英切换显示）
	srcZh := "本机自签（控制器尚未下发）"
	srcEn := "Locally self-signed (controller has not delivered yet)"
	if source == "controller" {
		srcZh = "控制器统一下发"
		srcEn = "Delivered by controller"
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>TestSecScan - Root Certificate</title>
    <style>
        :root {
            --bg: #fafafa; --card-bg: #ffffff; --text: #171717; --muted: #737373;
            --border: #e5e5e5; --accent: #171717; --step-bg: #f5f5f5;
            --ease: cubic-bezier(0.23, 1, 0.32, 1);
        }
        @media (prefers-color-scheme: dark) {
            :root {
                --bg: #0a0a0a; --card-bg: #121212; --text: #ededed;
                --muted: #a3a3a3; --border: #262626; --accent: #ffffff; --step-bg: #1a1a1a;
            }
        }
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
            background-color: var(--bg); color: var(--text);
            min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 20px;
        }
        .card {
            background: var(--card-bg); border: 1px solid var(--border); border-radius: 20px;
            padding: 40px; max-width: 600px; width: 100%%; text-align: center;
            box-shadow: 0 10px 40px rgba(0,0,0,0.02); animation: cardIn 0.8s var(--ease);
            position: relative;
        }
        .icon-wrapper { width: 48px; height: 48px; margin: 0 auto 20px; color: var(--text); }
        h1 { font-size: 22px; font-weight: 600; margin-bottom: 8px; }
        .subtitle { color: var(--muted); font-size: 14px; margin-bottom: 24px; }

        .btn-group { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 20px; justify-content: center; }
        .btn {
            flex: 1 1 150px; display: flex; align-items: center; justify-content: center; gap: 8px;
            background: var(--accent); color: var(--card-bg); border-radius: 10px;
            padding: 12px; font-size: 13px; font-weight: 500; text-decoration: none; transition: all 0.3s var(--ease);
        }
        .btn:hover { transform: translateY(-2px); opacity: 0.9; }
        .btn-outline { background: transparent; border: 1px solid var(--border); color: var(--text); }
        /* 页签内的行内下载按钮（不参与 .btn-group 的平分宽度） */
        .dl-inline {
            display: inline-flex; align-items: center; gap: 6px; margin-top: 8px;
            background: var(--accent); color: var(--card-bg); border-radius: 8px;
            padding: 8px 14px; font-size: 12px; font-weight: 500; text-decoration: none;
            transition: all 0.3s var(--ease);
        }
        .dl-inline:hover { transform: translateY(-1px); opacity: 0.9; }
        .proxy-info { font-size: 12px; color: var(--muted); margin-bottom: 8px; }
        .tag { background: var(--step-bg); padding: 2px 8px; border-radius: 4px; font-family: monospace; color: var(--text); }
        .meta-info { font-size: 11px; color: var(--muted); margin-bottom: 6px; word-break: break-all; }
        .alias-tip {
            text-align: left; background: var(--step-bg); border-radius: 10px;
            padding: 12px 14px; font-size: 12px; line-height: 1.7; color: var(--muted);
            margin-bottom: 20px;
        }
        .alias-tip b { color: var(--text); }

        .divider { border: none; border-top: 1px solid var(--border); margin: 24px 0; }

        /* Tabs */
        .tabs { display: flex; gap: 8px; margin-bottom: 20px; overflow-x: auto; padding-bottom: 8px; -webkit-overflow-scrolling: touch; }
        .tabs::-webkit-scrollbar { height: 4px; }
        .tabs::-webkit-scrollbar-thumb { background: var(--border); border-radius: 10px; }
        .tab-btn {
            padding: 6px 14px; border-radius: 8px; border: 1px solid var(--border);
            background: transparent; color: var(--muted); cursor: pointer; font-size: 12px;
            white-space: nowrap; transition: all 0.2s;
        }
        .tab-btn.active { background: var(--text); color: var(--card-bg); border-color: var(--text); }
        
        .tab-content { display: none; text-align: left; animation: fadeIn 0.3s var(--ease); }
        .tab-content.active { display: block; }

        .step { display: flex; gap: 12px; margin-bottom: 10px; }
        .step-num { 
            width: 18px; height: 18px; border-radius: 4px; background: var(--step-bg);
            color: var(--muted); display: flex; align-items: center; justify-content: center;
            font-size: 10px; font-weight: 700; flex-shrink: 0; margin-top: 2px;
        }
        .step-text { font-size: 13px; line-height: 1.5; color: var(--muted); }
        .step-text b { color: var(--text); font-weight: 600; }

        [lang-content] { display: none; }
        html[lang="zh"] [lang-content="zh"] { display: block; }
        html[lang="en"] [lang-content="en"] { display: block; }
        .lang-toggle { position: absolute; top: 15px; right: 20px; font-size: 11px; color: var(--muted); cursor: pointer; }

        @keyframes cardIn { from { opacity: 0; transform: translateY(15px); } to { opacity: 1; transform: translateY(0); } }
        @keyframes fadeIn { from { opacity: 0; } to { opacity: 1; } }
    </style>
</head>
<body>
<div class="card">
    <div class="lang-toggle" onclick="toggleLang()" id="lang-btn">English</div>
    <div class="icon-wrapper">
        <svg fill="none" stroke="currentColor" stroke-width="1.5" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
            <path d="M9 12.75L11.25 15 15 9.75m-3-7.036A11.959 11.959 0 013.598 6 11.99 11.99 0 003 9.744c0 5.548 4.076 10.14 9 10.84 4.924-.7 9-5.292 9-10.84 0-1.29-.204-2.527-.588-3.686A11.959 11.959 0 0112 2.714z" stroke-linecap="round" stroke-linejoin="round"></path>
        </svg>
    </div>

    <div lang-content="zh">
        <h1>根证书下载</h1>
        <p class="subtitle">首次使用前必须安装此证书以启用流量解析</p>
    </div>
    <div lang-content="en">
        <h1>Root Certificate</h1>
        <p class="subtitle">Install CA certificate to enable traffic analysis</p>
    </div>

    <div class="btn-group">
        <a class="btn" href="#" id="download-crt">⬇ root.cer</a>
        <a class="btn btn-outline" href="#" id="download-pem">⬇ TestSecscan.pem</a>
    </div>
    
    <div class="proxy-info">
        <span lang-content="zh">代理地址：</span><span lang-content="en">Proxy: </span>
        <span class="tag">%[1]s</span>
    </div>
    <div class="meta-info">
        <span lang-content="zh">证书来源：</span><span lang-content="en">Source: </span><span lang-content="zh">%[4]s</span><span lang-content="en">%[6]s</span>
    </div>
    <div class="meta-info">
        <span lang-content="zh">证书指纹：</span><span lang-content="en">Fingerprint: </span>%[3]s
    </div>

%[8]s

    <div class="alias-tip">
        <div lang-content="zh">
            也可通过 <b>http://tss</b> 或 <b>http://testsecscan</b> 打开本页面（两者与本页内容完全一致）。
            需先在 <b>hosts</b> 文件里把这两个域名指向 <span class="tag">%[5]s</span>，
            例如增加一行 <span class="tag">%[5]s  tss testsecscan</span>。
            Windows 路径：<span class="tag">C:\Windows\System32\drivers\etc\hosts</span>；
            Linux/macOS 路径：<span class="tag">/etc/hosts</span>。
        </div>
        <div lang-content="en">
            You can also open this page via <b>http://tss</b> or <b>http://testsecscan</b> (identical content).
            Point both names at <span class="tag">%[5]s</span> in your <b>hosts</b> file first,
            e.g. add the line <span class="tag">%[5]s  tss testsecscan</span>.
            Windows: <span class="tag">C:\Windows\System32\drivers\etc\hosts</span>;
            Linux/macOS: <span class="tag">/etc/hosts</span>.
        </div>
    </div>

    <hr class="divider">

    <div class="tabs">
        <button class="tab-btn active" id="btn-win" onclick="showTab('win')">Windows</button>
        <button class="tab-btn" id="btn-mac" onclick="showTab('mac')">macOS</button>
        <button class="tab-btn" id="btn-chrome" onclick="showTab('chrome')">Chrome/Edge</button>
        <button class="tab-btn" id="btn-firefox" onclick="showTab('firefox')">Firefox</button>
        <button class="tab-btn" id="btn-android" onclick="showTab('android')">Android</button>
        <button class="tab-btn" id="btn-linux" onclick="showTab('linux')">Linux</button>
    </div>

    <div id="win" class="tab-content active">
        <div class="step"><div class="step-num">1</div><div class="step-text"><b lang-content="zh">双击</b><b lang-content="en">Double-click</b> root.cer</div></div>
        <div class="step"><div class="step-num">2</div><div class="step-text"><b lang-content="zh">安装证书</b><b lang-content="en">Install Certificate</b></div></div>
        <div class="step"><div class="step-num">3</div><div class="step-text"><span lang-content="zh">选择<b>当前用户</b> -> 下一步</span><span lang-content="en">Select <b>Current User</b> -> Next</span></div></div>
        <div class="step"><div class="step-num">4</div><div class="step-text"><span lang-content="zh">选择<b>将所有的证书都放入下列存储</b> -> 浏览</span><span lang-content="en">Select <b>Place all certs in store</b> -> Browse</span></div></div>
        <div class="step"><div class="step-num">5</div><div class="step-text"><span lang-content="zh">选择<b>受信任的根证书颁发机构</b> -> 确定</span><span lang-content="en">Select <b>Trusted Root CAs</b> -> OK</span></div></div>
        <div class="step"><div class="step-num">6</div><div class="step-text"><span lang-content="zh">点击<b>下一步</b> -> 完成</span><span lang-content="en">Click <b>Next</b> -> Finish</span></div></div>
    </div>

    <div id="mac" class="tab-content">
        <div class="step"><div class="step-num">1</div><div class="step-text"><span lang-content="zh">双击证书文件打开<b>钥匙串访问</b></span><span lang-content="en">Double-click to open <b>Keychain Access</b></span></div></div>
        <div class="step"><div class="step-num">2</div><div class="step-text"><span lang-content="zh">在<b>系统</b>钥匙串中找到该证书</span><span lang-content="en">Find the cert in <b>System</b> keychain</span></div></div>
        <div class="step"><div class="step-num">3</div><div class="step-text"><span lang-content="zh">双击证书 -> 展开<b>信任</b> -> 选择<b>始终信任</b></span><span lang-content="en">Double-click -> Expand <b>Trust</b> -> <b>Always Trust</b></span></div></div>
    </div>

    <div id="chrome" class="tab-content">
        <div class="step"><div class="step-num">1</div><div class="step-text"><span lang-content="zh">设置 -> 隐私和安全 -> 安全 -> 管理证书</span><span lang-content="en">Settings -> Privacy -> Security -> Manage Certs</span></div></div>
        <div class="step"><div class="step-num">2</div><div class="step-text"><span lang-content="zh"><b>受信任的根证书颁发机构</b> -> 导入</span><span lang-content="en"><b>Trusted Root CAs</b> -> Import</span></div></div>
        <div class="step"><div class="step-num">3</div><div class="step-text"><span lang-content="zh">选择证书文件 -> 下一步 -> 完成</span><span lang-content="en">Select file -> Next -> Finish</span></div></div>
    </div>

    <div id="firefox" class="tab-content">
        <div class="step"><div class="step-num">1</div><div class="step-text"><span lang-content="zh">设置 -> 隐私与安全 -> 证书 -> 查看证书</span><span lang-content="en">Settings -> Privacy -> Certs -> View Certs</span></div></div>
        <div class="step"><div class="step-num">2</div><div class="step-text"><span lang-content="zh"><b>证书颁发机构</b> -> 导入</span><span lang-content="en"><b>Authorities</b> -> Import</span></div></div>
        <div class="step"><div class="step-num">3</div><div class="step-text"><span lang-content="zh">勾选<b>信任此CA以标识网站</b> -> 确定</span><span lang-content="en">Check <b>Trust this CA to identify websites</b> -> OK</span></div></div>
    </div>

    <div id="android" class="tab-content">
        <div class="step"><div class="step-num">1</div><div class="step-text"><span lang-content="zh">设置 -> 安全 -> 更多安全设置 -> 加密与凭据</span><span lang-content="en">Settings -> Security -> Encryption & credentials</span></div></div>
        <div class="step"><div class="step-num">2</div><div class="step-text"><span lang-content="zh">从存储设备安装 -> <b>CA 证书</b></span><span lang-content="en">Install from storage -> <b>CA certificate</b></span></div></div>
        <div class="step"><div class="step-num">3</div><div class="step-text"><span lang-content="zh">选择下载的证书文件 -> 确认安装</span><span lang-content="en">Select the file -> Confirm Install</span></div></div>
        <div class="step"><div class="step-num">4</div><div class="step-text"><span lang-content="zh">系统证书库（需 root）只认文件名 <b>&lt;subject_hash_old&gt;.0</b>；本页已按当前证书自动算好，无需 openssl：</span><span lang-content="en">The system store (root required) only accepts the name <b>&lt;subject_hash_old&gt;.0</b>. It is computed from the current certificate automatically — no openssl needed:</span></div></div>
        <div class="step"><div class="step-num"></div><div class="step-text"><a class="dl-inline" href="#" id="download-android">⬇ %[7]s</a></div></div>
        <div class="step"><div class="step-num">5</div><div class="step-text"><span lang-content="zh">Android 9 及以下：放进 <span class="tag">/system/etc/security/cacerts/</span>，权限 <span class="tag">chmod 644</span>，重启生效。Android 10 及以上系统证书位于只读的 <span class="tag">/apex/com.android.conscrypt/cacerts/</span>，重启会还原，需用 Magisk 模块注入。</span><span lang-content="en">Android 9 and below: put it in <span class="tag">/system/etc/security/cacerts/</span> with <span class="tag">chmod 644</span>, then reboot. Android 10+ keeps system CAs in read-only <span class="tag">/apex/com.android.conscrypt/cacerts/</span> which is restored on reboot — inject it with a Magisk module.</span></div></div>
    </div>

    <div id="linux" class="tab-content">
        <div class="step"><div class="step-num">1</div><div class="step-text"><span lang-content="zh">将证书复制到证书目录：</span><span lang-content="en">Copy cert to: </span></div></div>
        <div class="step"><div class="step-num"></div><div class="step-text"><code class="tag">sudo cp root.cer /usr/local/share/ca-certificates/TestSecscan.crt</code></div></div>
        <div class="step"><div class="step-num">2</div><div class="step-text"><span lang-content="zh">更新证书库（Debian/Ubuntu）：</span><span lang-content="en">Update store (Debian/Ubuntu): </span></div></div>
        <div class="step"><div class="step-num"></div><div class="step-text"><code class="tag">sudo update-ca-certificates</code></div></div>
        <div class="step"><div class="step-num">3</div><div class="step-text"><span lang-content="zh">RHEL/CentOS/Fedora 系改用：</span><span lang-content="en">For RHEL/CentOS/Fedora use: </span></div></div>
        <div class="step"><div class="step-num"></div><div class="step-text"><code class="tag">sudo cp root.cer /etc/pki/ca-trust/source/anchors/TestSecscan.crt &amp;&amp; sudo update-ca-trust</code></div></div>
    </div>
</div>

<script>
    function setLang(l) { document.documentElement.lang = l; document.getElementById('lang-btn').innerText = l==='zh'?'English':'中文'; }
    function toggleLang() { setLang(document.documentElement.lang==='zh'?'en':'zh'); }
    setLang((navigator.language||'en').includes('zh')?'zh':'en');

    function showTab(id) {
        document.querySelectorAll('.tab-btn').forEach(b => b.classList.remove('active'));
        document.getElementById('btn-' + id).classList.add('active');
        document.querySelectorAll('.tab-content').forEach(c => c.classList.remove('active'));
        document.getElementById(id).classList.add('active');
    }

    function bind(id, b64, file, mime) {
        const el = document.getElementById(id);
        if (!el) return;
        el.onclick = function(e) {
            e.preventDefault();
            const bin = atob(b64), arr = new Uint8Array(bin.length);
            for(let i=0;i<bin.length;i++) arr[i]=bin.charCodeAt(i);
            const url = URL.createObjectURL(new Blob([arr], {type:mime}));
            const a = document.createElement("a"); a.href=url; a.download=file; a.click();
        };
    }
    // 下载文件名与磁盘文件名一致（用户指定：root.cer / TestSecscan.pem）
    bind('download-crt', "%[2]s", "root.cer", "application/x-x509-ca-cert");
    bind('download-pem', "%[2]s", "TestSecscan.pem", "application/x-pem-file");
    // Android 系统证书：文件名由 subject_hash_old 决定（每台机器证书不同则名字不同）
    bind('download-android', "%[2]s", "%[7]s", "application/x-x509-ca-cert");
    // 国密根证书（SM2/TLCP）：未就绪时页面上没有这些按钮，bind 会直接返回
    bind('download-gm-crt', "%[9]s", "GMroot.cer", "application/x-x509-ca-cert");
    bind('download-gm-pem', "%[9]s", "TestSecscan-GM.pem", "application/x-pem-file");
    bind('download-gm-android', "%[9]s", "%[10]s", "application/x-x509-ca-cert");
</script>
</body>
</html>`, listenAddr, certB64, htmlEscape(fingerprint), htmlEscape(srcZh), htmlEscape(proxyHostOnly(listenAddr)), htmlEscape(srcEn), htmlEscape(androidFile), gmSection, gmCertB64, htmlEscape(gmAndroidFile))
}

// buildGMDownloadSection 构建"国密根证书"区块（未就绪时只显示提示，不显示下载按钮）。
//
// 国密证书（SM2/TLCP）与普通 HTTPS 的 RSA 根证书是两套独立信任链：访问国密站点
// 必须安装这一张。页面本身是独立 HTML（不走 GUI 语言包），中英切换用 lang-content。
func buildGMDownloadSection(gm GMRootCertStatus, gmAndroidFile string) string {
	if !gm.Ready {
		return `<hr class="divider">
    <div class="alias-tip">
        <div lang-content="zh"><b>国密根证书（SM2 / TLCP）尚未生成。</b>请先按页面说明启动一次被动流量监听，或等待控制器下发后再刷新本页。</div>
        <div lang-content="en"><b>The GM (SM2 / TLCP) root certificate is not ready.</b> Start passive traffic interception once or wait for the controller to deliver it, then reload this page.</div>
    </div>`
	}

	gmSrcZh := "本机自签（控制器尚未下发）"
	gmSrcEn := "Locally self-signed (controller has not delivered yet)"
	if gm.Source == "controller" {
		gmSrcZh = "控制器统一下发"
		gmSrcEn = "Delivered by controller"
	}

	return fmt.Sprintf(`<hr class="divider">
    <div class="meta-info" style="margin-bottom:10px;">
        <b style="font-size:14px;" lang-content="zh">国密根证书（SM2 / TLCP）</b>
        <b style="font-size:14px;" lang-content="en">GM Root Certificate (SM2 / TLCP)</b>
    </div>
    <div class="alias-tip">
        <div lang-content="zh">访问使用<b>国密 TLS（TLCP / SM2）</b>的站点前需要安装这张证书；普通 HTTPS 站点仍使用上面的 root.cer。两者相互独立，互不替代。</div>
        <div lang-content="en">Install this certificate before visiting sites that use <b>GM TLS (TLCP / SM2)</b>; regular HTTPS sites still use root.cer above. The two trust chains are independent.</div>
    </div>
    <div class="btn-group">
        <a class="btn" href="#" id="download-gm-crt">⬇ GMroot.cer</a>
        <a class="btn btn-outline" href="#" id="download-gm-pem">⬇ TestSecscan-GM.pem</a>
    </div>
    <div class="meta-info">
        <span lang-content="zh">国密证书指纹：</span><span lang-content="en">GM fingerprint: </span>%[1]s
    </div>
    <div class="meta-info">
        <span lang-content="zh">国密证书来源：</span><span lang-content="en">GM source: </span><span lang-content="zh">%[2]s</span><span lang-content="en">%[3]s</span>
    </div>
    <div class="step"><div class="step-num"></div><div class="step-text"><span lang-content="zh">Android 系统证书库文件名（&lt;subject_hash_old&gt;.0）：</span><span lang-content="en">Android system store name (&lt;subject_hash_old&gt;.0): </span><a class="dl-inline" href="#" id="download-gm-android">⬇ %[4]s</a></div></div>`,
		htmlEscape(gm.Fingerprint), htmlEscape(gmSrcZh), htmlEscape(gmSrcEn), htmlEscape(gmAndroidFile))
}

// proxyHostOnly 从监听地址里取出"用户应填进 hosts 的主机名/地址"（去掉端口与通配地址）。
// 0.0.0.0 是监听通配地址，用户不能在 hosts 里指向它，故替换为回环地址。
func proxyHostOnly(listenAddr string) string {
	host := listenAddr
	if idx := strings.LastIndex(listenAddr, ":"); idx > 0 {
		host = listenAddr[:idx]
	}
	host = strings.Trim(host, "[]")
	switch host {
	case "", "0.0.0.0", "::":
		return "127.0.0.1"
	}
	return host
}

func buildCertNotReadyPage() string {
	return `<!DOCTYPE html>
<html lang="zh">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title id="page-title">TestSecScan</title>
    <style>
        /* 1. 变量定义 & 基础样式 (保留简约现代风格) */
        :root {
            --bg-color: #fafafa;
            --card-bg: #ffffff;
            --text-main: #171717;
            --text-muted: #737373;
            --border-color: #e5e5e5;
            --shadow: 0 10px 40px rgba(0, 0, 0, 0.04);
            
            /* 定义现代缓动函数 (Cubic Bezier) */
            --ease-out-quint: cubic-bezier(0.23, 1, 0.32, 1);
            --ease-in-out-circ: cubic-bezier(0.785, 0.135, 0.15, 0.86);
        }

        @media (prefers-color-scheme: dark) {
            :root {
                --bg-color: #0a0a0a;
                --card-bg: #121212;
                --text-main: #ededed;
                --text-muted: #a3a3a3;
                --border-color: #262626;
                --shadow: 0 10px 40px rgba(0, 0, 0, 0.2);
            }
        }

        * {
            box-sizing: border-box;
            margin: 0;
            padding: 0;
        }

        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
            background-color: var(--bg-color);
            color: var(--text-main);
            display: flex;
            align-items: center;
            justify-content: center;
            min-height: 100vh;
            -webkit-font-smoothing: antialiased;
            overflow: hidden; /* 防止动画期间出现滚动条 */
        }

        /* 2. 核心卡片样式 & 入场动画 */
        .card {
            background: var(--card-bg);
            border: 1px solid var(--border-color);
            border-radius: 12px;
            padding: 48px 32px;
            text-align: center;
            max-width: 400px;
            width: 90%;
            box-shadow: var(--shadow);
            
            /* 设置入场动画 */
            animation: cardFadeInSlide 0.8s var(--ease-out-quint) forwards;
            
            /* 交互时的微动过渡 */
            transition: transform 0.4s var(--ease-out-quint), box-shadow 0.4s var(--ease-out-quint);
            
            /* 初始状态 (用于动画) */
            opacity: 0;
            transform: translateY(20px);
        }

        /* 卡片悬停时的精细微动 */
        .card:hover {
            transform: translateY(-2px);
            box-shadow: 0 15px 50px rgba(0, 0, 0, 0.06);
        }
        @media (prefers-color-scheme: dark) {
            .card:hover {
                box-shadow: 0 15px 50px rgba(0, 0, 0, 0.3);
            }
        }

        /* 3. 内部元素样式 & 顺序动画 */
        .icon {
            width: 44px;
            height: 44px;
            margin: 0 auto 24px;
            color: var(--text-muted);
            
            /* 图标呼吸动画 (缓动) */
            animation: iconPulse 3s var(--ease-in-out-circ) infinite;
        }

        h1 {
            font-size: 20px;
            font-weight: 600;
            margin-bottom: 12px;
            letter-spacing: -0.02em;
            
            /* 内部元素稍晚入场 */
            animation: elementFadeIn 0.6s var(--ease-out-quint) 0.3s forwards;
            opacity: 0;
        }

        p {
            color: var(--text-muted);
            font-size: 14px;
            line-height: 1.6;
            
            /* 内部元素最晚入场 */
            animation: elementFadeIn 0.6s var(--ease-out-quint) 0.5s forwards;
            opacity: 0;
        }

        /* 4. 动画关键帧定义 */
        @keyframes cardFadeInSlide {
            to {
                opacity: 1;
                transform: translateY(0);
            }
        }

        @keyframes elementFadeIn {
            to {
                opacity: 1;
            }
        }

        @keyframes iconPulse {
            0% { transform: scale(1); opacity: 1; }
            50% { transform: scale(1.05); opacity: 0.7; }
            100% { transform: scale(1); opacity: 1; }
        }

        /* (可选) 增加一个切换语言的按钮，用于测试或手动切换 */
        .lang-switch {
            position: absolute;
            top: 20px;
            right: 20px;
            background: transparent;
            border: 1px solid var(--border-color);
            color: var(--text-muted);
            padding: 6px 12px;
            border-radius: 20px;
            font-size: 12px;
            cursor: pointer;
            transition: all 0.3s var(--ease-out-quint);
            z-index: 10;
        }
        .lang-switch:hover {
            background: var(--text-main);
            color: var(--card-bg);
            border-color: var(--text-main);
        }
    </style>
</head>
<body>
    <button class="lang-switch" id="lang-btn" onclick="toggleLanguage()">English</button>

    <div class="card">
        <svg class="icon" fill="none" stroke="currentColor" viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z"></path>
        </svg>
        
        <h1 id="card-header">证书尚未生成</h1>
        <p id="card-text">请先通过代理访问任意 HTTPS 网站，触发证书生成后再来此页面下载。</p>
    </div>

    <script>
        // 1. 定义翻译内容数据
        const translations = {
            zh: {
                title: "TestSecScan",
                header: "证书尚未生成",
                text: "请先通过代理访问任意 HTTPS 网站，触发证书生成后再来此页面下载。",
                btn: "English"
            },
            en: {
                title: "TestSecScan",
                header: "Certificate Not Generated",
                text: "Please visit any HTTPS website via the proxy first to trigger certificate generation, then return to this page to download.",
                btn: "中文"
            }
        };

        // 记录当前语言状态
        let currentLang = 'zh';

        // 2. 核心函数：根据语言更新 DOM
        function updateContent(lang) {
            if (!translations[lang]) lang = 'en'; // 兜底机制
            currentLang = lang;
            
            // 更新页面元素
            document.getElementById('page-title').textContent = translations[lang].title;
            document.getElementById('card-header').textContent = translations[lang].header;
            document.getElementById('card-text').textContent = translations[lang].text;
            
            // 更新按钮文本 (显示另一种语言)
            document.getElementById('lang-btn').textContent = translations[lang].btn;
            
            // 可选：更新 <html> 标签的 lang 属性，有利于搜索引擎优化(SEO)
            document.documentElement.lang = lang;
        }

        // 3. 初始化：自动识别系统语言
        function initLanguage() {
            // 获取浏览器首选语言 (例如: "zh-CN", "en-US")
            const navLang = navigator.language || navigator.userLanguage;
            
            // 检查是否包含 "zh" (适配 zh-CN, zh-TW 等)
            if (navLang && navLang.toLowerCase().indexOf('zh') !== -1) {
                updateContent('zh');
            } else {
                updateContent('en');
            }
        }

        // 4. (可选) 手动切换语言函数
        function toggleLanguage() {
            if (currentLang === 'zh') {
                updateContent('en');
            } else {
                updateContent('zh');
            }
        }

        // 页面加载完成后立即执行初始化
        window.addEventListener('DOMContentLoaded', initLanguage);
    </script>
</body>
</html>`
}
