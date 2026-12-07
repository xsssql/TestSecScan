/**
 * tests/tcpSecE2E.test.ts —— GUI v2 客户端 × 真实控制器的端到端验证（2026-09-19 新增）
 *
 * 为什么必须有它：GUI 的 v2 客户端是 TypeScript，而控制器/节点是 Go。此前只有
 * "跨语言加密一致性 + 分帧行为 + 源码静态断言"，**无法回答 Node 的 http2、TLS 1.3、
 * 证书链校验、servername 匹配在真实控制器上是否真的跑得通**。
 *
 * 做法：起一个真实的 Go v2 服务端（`TestSecTcpSec/testsrv`），用**真实的 TS 客户端代码**
 * （转译后加载，不做任何 mock）完成：注册 → 建立常驻控制流 → 上行帧 → 收下行帧，
 * 并断言控制器看到的身份是**证书身份**（帧里自报的假 UUID 必须被戳记覆盖）。
 *
 * 依赖：需要本机有 `go`（缺省则跳过，保证纯前端环境仍能跑 GUI 测试套件）。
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
        const r = spawnSync('go', ['version'], { stdio: 'ignore' });
        return r.status === 0;
    } catch {
        return false;
    }
}

/**
 * 用 TypeScript 编译器 API 把 TS 源码转译成 CommonJS 后加载（不引入构建依赖、不走 tsconfig）。
 * 这样测试跑的是**与生产同一份源码**，而不是它的副本。
 */
function loadTranspiled(tsPath: string, workDir: string): any {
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
    return require_(out);
}

/**
 * 起 Go 测试服务端，返回 {addr, token, proc}。
 *
 * 注意：**先 go build 成二进制再 spawn，不要用 `go run`**。Windows 下 `go run` 会多一层
 * 包装进程，`proc.kill()` 只杀掉包装进程、真正的服务端还在跑；而它继承的 stdio 管道会让
 * Node 的事件循环一直不空 → 测试跑完了进程也退不出去（本用例第一版就踩了这个坑）。
 */
function startTestServer(workDir: string): Promise<{ addr: string; token: string; proc: ChildProcessWithoutNullStreams }> {
    return new Promise((resolve, reject) => {
        const root: string = p('../..'); // 仓库根（含 go.work）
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

/**
 * 结束测试服务端：Windows 上按进程树杀（`taskkill /T /F`），并显式销毁 stdio 管道。
 * 少了任何一步，Node 都可能因为"子进程还在 + 管道未关"而永不退出。
 */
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

test('GUI v2 客户端 × 真实控制器：注册 → 双向流 → 身份戳记 → 主动下发', { skip: !hasGo() && '本机没有 go，跳过端到端用例' }, async () => {
    const workDir: string = mkdtempSync(pathMod.join(tmpdir(), 'tss-gui-e2e-'));
    let proc: ChildProcessWithoutNullStreams | null = null;
    let client: any = null;
    const seen: any[] = [];

    try {
        // ① 加载**真实的** TS 客户端（转译后），并把它的 require 依赖也一并转译
        const frameJs: any = loadTranspiled(p('../electron/eleMain/tcpSecFrame.ts'), workDir);
        const clientJs: any = loadTranspiled(p('../electron/eleMain/TcpSecClient.ts'), workDir);
        assert.ok(clientJs.TcpSecManager, '未导出 TcpSecManager');
        assert.ok(frameJs.parseTcpSecFrames, '未导出 parseTcpSecFrames');

        // ② 起真实控制器
        const srv = await startTestServer(workDir);
        proc = srv.proc;
        proc.stdout.on('data', (chunk: Buffer) => {
            for (const line of chunk.toString('utf8').split('\n')) {
                if (!line.trim()) continue;
                try { seen.push(JSON.parse(line)); } catch { /* 非 JSON 行忽略 */ }
            }
        });

        // ③ 用真实客户端注册 + 连接（证书目录用临时目录，不污染仓库）
        const certDir: string = pathMod.join(workDir, 'certs');
        client = new clientJs.TcpSecManager({
            enable: true,
            addr: srv.addr,
            enrollToken: srv.token,
            certDir,
            serverName: '',
            uuid: 'GUI-e2etest1',
        }, () => { /* 静默 */ });

        await client.ensureCertificate();
        assert.ok(existsSync(pathMod.join(certDir, 'node.crt')), '注册后应有节点证书');
        assert.ok(existsSync(pathMod.join(certDir, 'node.key')), '注册后应有本机私钥');
        assert.ok(existsSync(pathMod.join(certDir, 'ca.crt')), '注册后应保存控制器 CA');

        const sock: any = await client.connect();
        assert.equal(sock.isTcpSec, true, '应返回 v2 连接对象');

        // ④ 上行一帧，**故意自报成别人的 UUID**：控制器必须用证书身份覆盖它
        // 载荷刻意做大（> 压缩阈值）：这样 TS 侧会 zlib/deflate 压缩、Go 侧必须能解开，
        // 回程 Go 压缩、TS 解压 —— 一次跑完**跨语言压缩的互通性**。
        const bigData: string = JSON.stringify({
            hello: 'world',
            marker: 'CROSS-LANG-COMPRESS-CHECK',
            rows: Array.from({ length: 3000 }, (_, i) => ({ i, name: '漏洞标题', url: `http://a.example/${i}`, body: 'B'.repeat(50) })),
        });
        const payload: Buffer = Buffer.concat([
            Buffer.from('GUI-VICTIM'), Buffer.from('<!|!>'),
            Buffer.from('MainGui'), Buffer.from('<!|!>'),
            Buffer.from('GetDefConfig'), Buffer.from('<!|!>'),
            Buffer.from(''), Buffer.from('<!|!>'),
            Buffer.from(''), Buffer.from('<!|!>'),
            Buffer.from('0'), Buffer.from('<!|!>'),
            Buffer.from(bigData), Buffer.from('<!|!>'),
        ]);
        const sent: Buffer = frameJs.buildTcpSecFrame(payload);
        assert.ok(sent.length < payload.length / 3,
            `大载荷应被压缩：原始=${payload.length} 帧=${sent.length}`);
        sock.write(sent);

        // ⑤ 等控制器回帧（= 控制器在节点建的流上主动下发）
        //
        // **必须累积到能解出一帧为止**：HTTP/2 的 data 事件会分片，回包稍大一点就会分多次到达。
        // 此前这里只 `once('data')` 然后直接解帧，靠"回包刚好塞进一个分片"侥幸通过；
        // 换压缩算法后回包变大就立刻暴露成"控制器应回至少一帧"失败。
        const frames: Buffer[] = [];
        await new Promise<void>((resolve, reject) => {
            const timer = setTimeout(() => reject(new Error('等不到控制器回帧')), 20_000);
            let buf: Buffer = Buffer.alloc(0);
            sock.on('data', (chunk: Buffer) => {
                buf = Buffer.concat([buf, chunk]);
                try { buf = frameJs.parseTcpSecFrames(buf, (f: Buffer) => frames.push(f)); } catch (e) {
                    clearTimeout(timer); reject(e); return;
                }
                if (frames.length > 0) { clearTimeout(timer); resolve(); }
            });
        });
        assert.ok(frames.length >= 1, '控制器应回至少一帧');
        const text: string = frames[0].toString('utf8');
        assert.ok(text.includes('Echo'), `回帧应含 Echo，实际: ${text.slice(0, 200)}`);
        assert.ok(text.includes('CROSS-LANG-COMPRESS-CHECK'),
            '回帧应携带原 Data（跨语言压缩往返失败会在这里暴露）');
        // 逐字节比对 **Data 段**：回帧的其它段被控制器改写（uuid 换成证书身份、cmd2 换成 Echo），
        // 只有 Data 段应当与发送时完全一致 —— 这是跨语言压缩往返无损的判据。
        const echoedData: string = text.split('<!|!>')[6];
        assert.equal(echoedData, bigData, '跨语言压缩往返必须逐字节无损');

        // ⑥ 断言控制器侧看到的身份 = 证书身份（而不是帧里自报的 GUI-VICTIM）
        const recv = seen.find((x) => x.recv);
        assert.ok(recv, '控制器应记录收到的帧，实际: ' + JSON.stringify(seen));
        assert.equal(recv.recv, 'GUI-e2etest1', '控制器必须以证书身份覆盖自报 UUID');
        assert.equal(recv.c2, 'GetDefConfig', '二级指令应原样透传');

        sock.destroy();
    } finally {
        try { client = null; } catch { /* ignore */ }
        killServer(proc);
        try { rmSync(workDir, { recursive: true, force: true }); } catch { /* ignore */ }
    }
});

test('GUI v2 客户端 × 真实控制器：停泊下行流能收到控制器主动推的大负载', { skip: !hasGo() && '本机没有 go，跳过端到端用例' }, async () => {
    const workDir: string = mkdtempSync(pathMod.join(tmpdir(), 'tss-gui-dl-'));
    let proc: ChildProcessWithoutNullStreams | null = null;
    try {
        const frameJs: any = loadTranspiled(p('../electron/eleMain/tcpSecFrame.ts'), workDir);
        const clientJs: any = loadTranspiled(p('../electron/eleMain/TcpSecClient.ts'), workDir);
        const srv = await startTestServer(workDir);
        proc = srv.proc;

        const certDir: string = pathMod.join(workDir, 'certs');
        const client = new clientJs.TcpSecManager({
            enable: true, addr: srv.addr, enrollToken: srv.token,
            certDir, serverName: '', uuid: 'GUI-dltest1',
        }, () => {});
        await client.ensureCertificate();
        const sock: any = await client.connect();

        // 预开停泊下行流，等控制器推大负载
        const got: Buffer[] = [];
        const dl: any = await client.openDownlink((payload: Buffer) => got.push(payload));
        assert.ok(dl, '应返回下行流句柄');

        // 让控制器往该节点的停泊下行流推一个 2MB 的大帧
        const seg = (t: string) => Buffer.from(t + '<!|!>');
        sock.write(frameJs.buildTcpSecFrame(Buffer.concat([
            seg('GUI-dltest1'), seg('MainGui'), seg('PushBulk'), seg(''), seg(''), seg('0'), Buffer.from('<!|!>'),
        ])));

        // 等下行流把大负载送达
        const deadline = Date.now() + 20_000;
        while (got.length === 0 && Date.now() < deadline) {
            await new Promise((r) => setTimeout(r, 100));
        }
        assert.ok(got.length > 0, '停泊下行流应收到控制器推的大负载');
        const text: string = got[0].toString('utf8');
        assert.ok(text.includes('BulkPayload'), `下行帧应含 BulkPayload，实际: ${text.slice(0, 120)}`);
        assert.ok(text.length > 2 * 1024 * 1024, `下行帧应为大负载，实际 ${text.length} 字节`);
        assert.ok(text.includes('"bulk"'), '大负载内容应完整（跨流压缩往返无损）');

        sock.destroy();
        dl.close();
    } finally {
        killServer(proc);
        try { rmSync(workDir, { recursive: true, force: true }); } catch { /* ignore */ }
    }
});

test('GUI v2 客户端：令牌错误时不得注册成功（端到端拒绝路径）', { skip: !hasGo() && '本机没有 go，跳过端到端用例' }, async () => {
    const workDir: string = mkdtempSync(pathMod.join(tmpdir(), 'tss-gui-e2e-bad-'));
    let proc: ChildProcessWithoutNullStreams | null = null;
    try {
        // TcpSecClient.js 会 require('./tcpSecFrame')，依赖也要一并转译到同一目录
        loadTranspiled(p('../electron/eleMain/tcpSecFrame.ts'), workDir);
        const clientJs: any = loadTranspiled(p('../electron/eleMain/TcpSecClient.ts'), workDir);
        const srv = await startTestServer(workDir);
        proc = srv.proc;

        const certDir: string = pathMod.join(workDir, 'certs');
        const client = new clientJs.TcpSecManager({
            enable: true,
            addr: srv.addr,
            enrollToken: 'tss1_WRONGTOKEN_WRONGTOKEN_WRONGTOKEN_WRONG',
            certDir,
            serverName: '',
            uuid: 'GUI-badtoken1',
        }, () => { /* 静默 */ });

        await assert.rejects(() => client.ensureCertificate(), /HTTP 403|invalid token|令牌/,
            '错误令牌必须被控制器拒绝');
        assert.equal(existsSync(pathMod.join(certDir, 'node.crt')), false, '注册失败不得留下证书');
    } finally {
        killServer(proc);
        try { rmSync(workDir, { recursive: true, force: true }); } catch { /* ignore */ }
    }
});
