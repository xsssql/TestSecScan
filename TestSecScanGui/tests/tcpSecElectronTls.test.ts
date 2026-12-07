/**
 * tests/tcpSecElectronTls.test.ts —— 在 **Electron 的 BoringSSL** 下验证 v2 握手（2026-09-19 新增）
 *
 * ============================================================================
 * 为什么必须单独有这一个用例
 * ============================================================================
 * 其余 GUI 用例（含 tcpSecE2E.test.ts）都是 `node --experimental-strip-types` 跑的，走的是
 * **Node 自带的 OpenSSL**；而生产环境的 GUI 跑在 **Electron** 里，TLS 栈是 **BoringSSL**。
 * 两者的签名算法支持并不一致——Electron 22 的 BoringSSL 在 ClientHello 里**只广告 9 个算法**
 * （ECDSA P-256/P-384、RSA-PSS、RSA-PKCS1），**不含 Ed25519**。
 *
 * 真实事故：控制器曾用 Ed25519 签 CA 与服务端证书。Go 的 TLS 1.3 服务端会用客户端广告的算法
 * 匹配**自己服务端证书**的签名算法，匹配不上就直接中断，GUI 侧只看到
 * `SSLV3_ALERT_HANDSHAKE_FAILURE`（alert 40）——**连 /enroll 都进不去**（它也走同一个握手），
 * 表现为"GUI 永远连不上控制器、节点列表全空"。
 * 而这个 bug 在 Go 测试和 Node 测试里**都看不出来**：两边都认 Ed25519。
 *
 * 所以本用例把**真实的客户端代码**（转译后的 TcpSecClient.ts）交给 **Electron 的运行时**去跑，
 * 完成注册 + 建控制流 + 回环一帧。只要 CA/服务端证书退回 Ed25519，或用到了 Electron 不支持的
 * 算法，这里立刻红。
 *
 * 依赖：需要本机有 `go` 与 `node_modules/electron`（缺省则跳过）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawn, spawnSync, type ChildProcessWithoutNullStreams } from 'node:child_process';
import { mkdtempSync, writeFileSync, readFileSync, existsSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import pathMod from 'node:path';
import { createRequire } from 'node:module';

const require_ = createRequire(import.meta.url);
const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

function hasGo(): boolean {
    try {
        return spawnSync('go', ['version'], { stdio: 'ignore' }).status === 0;
    } catch {
        return false;
    }
}

/** Electron 可执行文件路径（跨平台）；找不到返回 null 以便跳过用例。 */
function electronBinary(): string | null {
    const dist: string = p('../node_modules/electron/dist');
    const candidates: string[] = process.platform === 'win32'
        ? [pathMod.join(dist, 'electron.exe')]
        : process.platform === 'darwin'
            ? [pathMod.join(dist, 'Electron.app', 'Contents', 'MacOS', 'Electron')]
            : [pathMod.join(dist, 'electron')];
    for (const c of candidates) {
        if (existsSync(c)) return c;
    }
    return null;
}

/** 与 tcpSecE2E.test.ts 同一套转译方式：跑的是与生产同一份源码，不是它的副本。 */
function loadTranspiled(tsPath: string, workDir: string): string {
    const ts = require_('typescript');
    const src: string = readFileSync(tsPath, 'utf8');
    const js: string = ts.transpileModule(src, {
        compilerOptions: {
            module: ts.ModuleKind.CommonJS,
            target: ts.ScriptTarget.ES2022,
            esModuleInterop: true,
        },
        fileName: pathMod.basename(tsPath),
    }).outputText;
    const out: string = pathMod.join(workDir, pathMod.basename(tsPath).replace(/\.ts$/, '.js'));
    writeFileSync(out, js, 'utf8');
    return out;
}

function startTestServer(workDir: string): Promise<{ addr: string; token: string; proc: ChildProcessWithoutNullStreams }> {
    return new Promise((resolve, reject) => {
        const root: string = p('../..');
        const exe: string = pathMod.join(workDir, process.platform === 'win32' ? 'testsrv.exe' : 'testsrv');
        const build = spawnSync('go', ['build', '-o', exe, './testsrv'], {
            cwd: pathMod.join(root, 'TestSecTcpSec'),
            env: { ...process.env, GOWORK: 'off' },
            encoding: 'utf8',
        });
        if (build.status !== 0) {
            reject(new Error('构建 testsrv 失败: ' + (build.stderr || build.stdout)));
            return;
        }
        // 先 build 再 spawn（不要 go run）：Windows 下 go run 多一层包装进程，kill 不干净
        const proc = spawn(exe, [], { cwd: workDir }) as ChildProcessWithoutNullStreams;
        let buf: string = '';
        const timer = setTimeout(() => {
            proc.kill();
            reject(new Error('等待 Go 测试服务端超时；stderr=' + buf));
        }, 90_000);
        proc.stdout.on('data', (chunk: Buffer) => {
            buf += chunk.toString('utf8');
            const line: string = buf.split('\n')[0];
            if (!line.includes('"addr"')) return;
            clearTimeout(timer);
            try {
                const info = JSON.parse(line);
                resolve({ addr: info.addr, token: info.token, proc });
            } catch (e: any) {
                reject(new Error('解析服务端输出失败: ' + e?.message));
            }
        });
        proc.stderr.on('data', (chunk: Buffer) => { buf += chunk.toString('utf8'); });
        proc.on('exit', (code) => {
            clearTimeout(timer);
            reject(new Error(`Go 测试服务端提前退出（code=${code}）: ${buf}`));
        });
    });
}

function killServer(proc: ChildProcessWithoutNullStreams | null): void {
    if (!proc || proc.exitCode !== null) return;
    if (process.platform === 'win32' && proc.pid) {
        spawnSync('taskkill', ['/PID', String(proc.pid), '/T', '/F'], { stdio: 'ignore' });
    } else {
        proc.kill('SIGKILL');
    }
    try { proc.stdout.destroy(); } catch { /* ignore */ }
    try { proc.stderr.destroy(); } catch { /* ignore */ }
    try { proc.stdin.destroy(); } catch { /* ignore */ }
}

/**
 * 探针：在 Electron 运行时里 require 真实的 TcpSecClient.js，完成
 * **注册 → 建控制流 → 大载荷压缩帧往返**。结果以单行 JSON 打到 stdout（`__RESULT__ {...}`）。
 *
 * 为什么必须往返一个**压缩**帧（而不只是连上）：曾经出现过的真实缺陷是
 * 「控制器压缩下行帧、GUI 侧没有解压器」—— 连接与注册全部成功，只有数据永远进不来，
 * 表现为「引擎节点管理看不到节点」。只断言"握手成功"照不出这种问题。
 *
 * 为什么是独立 JS 文件而不是内联：Electron 22 的 Node 是 16.x，**不支持
 * `--experimental-strip-types`**，所以探针必须是纯 JS；TS 源码由宿主编译后 require。
 */
const PROBE_JS = `
'use strict';
const { TcpSecManager } = require('./TcpSecClient.js');
const { buildTcpSecFrame, parseTcpSecFrames } = require('./tcpSecFrame.js');

const SEP = '<!|!>';
function seg(t) { return Buffer.from(t + SEP); }
function emit(obj) { process.stdout.write('__RESULT__ ' + JSON.stringify(obj) + '\\n'); }

async function main() {
    const mgr = new TcpSecManager({
        enable: true,
        addr: process.env.TSS_ADDR,
        enrollToken: process.env.TSS_TOKEN,
        certDir: process.env.TSS_CERTDIR,
        serverName: '',
        uuid: process.env.TSS_UUID,
    }, () => { /* 静默 */ });

    // ① 注册：走 /enroll（首次没有 CA，服务端证书不校验，但**握手本身**仍会被算法不匹配掐断）
    await mgr.ensureCertificate();
    // ② mTLS 常驻控制流：这一步要求客户端完整校验服务端证书链
    const sock = await mgr.connect();

    // ③ 大载荷（> 压缩阈值）逼出**双向**压缩：
    //    上行 TS 压缩 / Go 解压；回程 Go 压缩 / TS 解压 —— 后者正是曾经坏掉的方向。
    const bigData = JSON.stringify({
        marker: 'ELECTRON-COMPRESS-ROUNDTRIP',
        rows: Array.from({ length: 3000 }, (_, i) => ({
            i, name: '漏洞标题', url: 'http://a.example/' + i, body: 'B'.repeat(50),
        })),
    });
    const payload = Buffer.concat([
        seg(process.env.TSS_UUID), seg('MainGui'), seg('GetDefConfig'),
        seg(''), seg(''), seg('0'), Buffer.from(bigData + SEP),
    ]);
    const frame = buildTcpSecFrame(payload);
    const uplinkCompressed = (frame[8] & 1) === 1;
    const ratio = frame.length / payload.length;

    const reply = await new Promise((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error(
            '等不到可解开的控制器回帧（下行压缩帧解不开时就会卡在这里）')), 20000);
        let buf = Buffer.alloc(0);
        let flags = -1;
        // 必须**累积**：HTTP/2 的 data 事件会分片，第一片往往不是完整帧（半包）
        sock.on('data', (chunk) => {
            buf = Buffer.concat([buf, chunk]);
            if (flags < 0 && buf.length >= 9) flags = buf[8];
            const frames = [];
            try { buf = parseTcpSecFrames(buf, (f) => frames.push(f)); } catch (e) {
                clearTimeout(timer); reject(e); return;
            }
            if (frames.length) {
                clearTimeout(timer);
                resolve({ downlinkCompressed: (flags & 1) === 1, text: frames[0].toString('utf8') });
            }
        });
        sock.write(frame);
    });

    const echoed = reply.text.split(SEP)[6];
    emit({
        ok: true, stage: 'roundtrip', isTcpSec: !!sock.isTcpSec,
        uplinkCompressed, downlinkCompressed: reply.downlinkCompressed,
        ratio: Number(ratio.toFixed(3)), dataIntact: echoed === bigData,
    });
    sock.destroy();
}

main().then(() => process.exit(0)).catch((e) => {
    emit({ ok: false, stage: 'failed', error: String((e && e.message) || e), code: e && e.code });
    process.exit(1);
});
`;

test('Electron(BoringSSL) × 真实控制器：注册 + mTLS + 压缩帧往返（生产 TLS/编解码栈）',
    { skip: (!hasGo() || !electronBinary()) && '本机没有 go 或 node_modules/electron，跳过' },
    async () => {
        const workDir: string = mkdtempSync(pathMod.join(tmpdir(), 'tss-gui-electron-'));
        let proc: ChildProcessWithoutNullStreams | null = null;
        try {
            // ① 转译真实客户端（依赖 tcpSecFrame 也要在同一目录，供 require('./tcpSecFrame')）
            loadTranspiled(p('../electron/eleMain/tcpSecFrame.ts'), workDir);
            loadTranspiled(p('../electron/eleMain/TcpSecClient.ts'), workDir);
            writeFileSync(pathMod.join(workDir, 'probe.js'), PROBE_JS, 'utf8');

            // ② 起真实控制器（Go）
            const srv = await startTestServer(workDir);
            proc = srv.proc;

            // ③ 用 **Electron 的 TLS 栈**跑真实客户端
            const electron: string = electronBinary() as string;
            const certDir: string = pathMod.join(workDir, 'certs');
            const probe = spawn(electron, [pathMod.join(workDir, 'probe.js')], {
                cwd: workDir,
                env: {
                    ...process.env,
                    ELECTRON_RUN_AS_NODE: '1', // 以 Node 模式启动：没有 Chromium，但仍是 BoringSSL
                    TSS_ADDR: srv.addr,
                    TSS_TOKEN: srv.token,
                    TSS_CERTDIR: certDir,
                    TSS_UUID: 'GUI-electrontls1',
                },
            });

            let out: string = '';
            let err: string = '';
            probe.stdout.on('data', (c: Buffer) => { out += c.toString('utf8'); });
            probe.stderr.on('data', (c: Buffer) => { err += c.toString('utf8'); });

            const code: number = await new Promise((resolve) => {
                const timer = setTimeout(() => {
                    try { probe.kill(); } catch { /* ignore */ }
                    resolve(-1);
                }, 60_000);
                probe.on('exit', (c) => { clearTimeout(timer); resolve(c === null ? -1 : c); });
            });

            // ④ 断言：握手成功，并且控制器确实签发了证书
            const line: string = out.split('\n').find((l) => l.startsWith('__RESULT__')) || '';
            const result: any = line ? JSON.parse(line.slice('__RESULT__'.length).trim()) : null;

            assert.ok(result, `探针没有输出结果（exit=${code}）\nstdout=${out}\nstderr=${err}`);
            assert.equal(result.ok, true,
                'Electron(BoringSSL) 下握手/往返失败 —— 若错误含 SSLV3_ALERT_HANDSHAKE_FAILURE，' +
                '极可能是 CA/服务端证书用了 BoringSSL 不支持的签名算法（Ed25519 不在其 signature_algorithms 里）；' +
                '若错误是「解帧失败 / 一帧都没解出来」，则是帧压缩算法在 Electron 的 Node 里不可用' +
                `（如 Node 16 没有 zstd）。error=${result.error}\nstderr=${err}`);
            assert.equal(result.isTcpSec, true, '应返回 v2 连接对象');
            assert.ok(existsSync(pathMod.join(certDir, 'node.crt')), '注册后应有节点证书');
            assert.ok(existsSync(pathMod.join(certDir, 'ca.crt')), '注册后应保存控制器 CA');

            // 压缩帧往返：这一段才是"引擎节点管理看不到节点"那类缺陷的护栏
            assert.equal(result.uplinkCompressed, true, '上行大载荷必须真的被压缩（否则没测到压缩路径）');
            assert.ok(result.ratio < 0.5, `上行压缩应显著变小，实际比例 ${result.ratio}`);
            assert.equal(result.downlinkCompressed, true, '控制器回的大帧必须是压缩帧（否则没测到下行解压）');
            assert.equal(result.dataIntact, true,
                '控制器回帧的 Data 段必须与发送内容逐字节一致（压缩往返无损）');
        } finally {
            killServer(proc);
            try { rmSync(workDir, { recursive: true, force: true }); } catch { /* ignore */ }
        }
    });
