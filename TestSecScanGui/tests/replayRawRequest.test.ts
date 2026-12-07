/**
 * replayRawRequest.test.ts —— 本地直发（主进程原始报文重放）回归护栏（2026-09-22 新增）
 *
 * ============================================================================
 * 背景（用户 2026-09-22 反馈）
 * ============================================================================
 * 「数据包重放」在**不选扫描节点**时走主进程直发（`sendRawHttpRequest`），当时表现为**一直超时**。
 * 根因是两条叠加：
 *   1. 编辑器里的请求末尾空行被吃掉 → 报文里没有头部终止符 `\r\n\r\n` → **服务端认为"请求头还没
 *      发完"，一直等，客户端只能等到超时**；
 *   2. 而"强制 `Connection: close`"的逻辑原本只在**找得到** `\r\n\r\n` 时才执行 —— 于是恰好在这种
 *      报文上失效。响应若既无 `Content-Length` 也不是 chunked（PHP/Apache 常见），"读完了"就只能
 *      靠服务端关连接判定；请求没说 close、服务端就保持 keep-alive ⇒ 永远等不到结束。
 *
 * 本用例用一个"响应无 Content-Length、无 chunked、且按请求的 Connection 决定是否关连接"的假服务端，
 * 精确复现该场景，断言：
 *   - 发出的报文**必须以 `\r\n\r\n` 结尾**（自动补终止符）；
 *   - 发出的报文**必须带 `Connection: close`**（哪怕原报文没找到分界点）；
 *   - 于是能正常拿到响应（不再超时）。
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import net from 'node:net'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { register } from 'node:module'

// 主进程源码之间用无扩展名相对导入（`./guiLog`，rollup 内联打包没问题），
// 而 Node 的 ESM 解析器要求写全扩展名 —— 装一个只给测试用的解析钩子（见该文件注释）。
register('./esmTsResolveHook.mjs', import.meta.url)

// Httprequest.ts 用 `module.exports` 导出（供 Electron 主进程 CJS require）；
// 这里在 ESM 下补一个 module 壳，从而能直接 import 到真实实现（而不是复制一份逻辑来测）。
;(globalThis as any).module = { exports: {} }
await import('../electron/eleMain/Httprequest.ts')
const { sendRawHttpRequest } = (globalThis as any).module.exports

/** 起一个假服务端：响应无 Content-Length / 无 chunked；请求说 close 才关连接（模拟真实 keep-alive 服务端） */
function startFakeServer(opts: { respondWhen?: (received: string) => boolean } = {}):
  Promise<{ port: number; received: () => string; close: () => void }> {
  const respondWhen = opts.respondWhen || ((r: string) => r.includes('\r\n\r\n'))
  return new Promise((resolve) => {
    let received = ''
    const srv = net.createServer((sock) => {
      sock.on('data', (d: Buffer) => {
        received += d.toString('latin1')
        if (!respondWhen(received)) return // 条件未满足：继续等（模拟"服务端认为请求还没发完"）
        sock.write(
          'HTTP/1.1 200 OK\r\n' +
          'Server: repro/1.0\r\n' +
          'Content-Type: text/html; charset=UTF-8\r\n' +
          '\r\n' +
          '<html>BODY-MARK</html>'
        )
        // 关键：只有请求声明了 close 才关连接 —— 否则一直挂着（这正是用户遇到的"超时"）
        if (/connection:\s*close/i.test(received)) sock.end()
      })
      sock.on('error', () => { /* 忽略 */ })
    })
    srv.listen(0, '127.0.0.1', () => {
      resolve({
        port: (srv.address() as any).port,
        received: () => received,
        close: () => srv.close(),
      })
    })
  })
}

/** 轮询等待服务端收到的内容满足条件（用于"报文发完但服务端不应答"的场景） */
async function waitFor(pred: () => boolean, ms = 2000): Promise<void> {
  const t0: number = Date.now()
  while (Date.now() - t0 < ms) {
    if (pred()) return
    await new Promise((r) => setTimeout(r, 25))
  }
}

const root = (): string => new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')

test('报文缺头部终止符时自动补上，并强制 Connection: close（否则本地直发必然超时）', async () => {
  const srv = await startFakeServer()
  try {
    // 模拟"编辑器末尾空行被吃掉"的报文：**没有** \r\n\r\n，也没有 Connection 头
    const raw = Buffer.from(
      'GET /index.php HTTP/1.1\r\n' +
      'Host: 127.0.0.1:' + srv.port + '\r\n' +
      'User-Agent: repro\r\n' +
      'Accept: */*',
      'latin1'
    )

    const out = await sendRawHttpRequest({
      rawBytes: raw,
      hostname: '127.0.0.1',
      port: srv.port,
      isHttps: false,
      proxyUrl: '',
      ignoreCertErrors: true,
      timeoutMs: 5000,
    })

    const sent = srv.received()
    assert.ok(sent.endsWith('\r\n\r\n'),
      '发出的报文必须以空行结束（缺了服务端会一直等请求头 ⇒ 超时）。实际结尾: ' + JSON.stringify(sent.slice(-20)))
    assert.match(sent, /connection:\s*close/i,
      '必须强制 Connection: close（响应无 Content-Length 时只能靠服务端关连接判定读完）')
    assert.ok(sent.includes('Host: 127.0.0.1'), '原有请求头必须保留')

    const text = out.toString('latin1')
    assert.ok(text.includes('<html>BODY-MARK</html>'), '应正常拿到响应体，而不是超时')
    assert.ok(text.includes('Server: repro/1.0'), '应正常拿到响应头')
  } finally {
    srv.close()
  }
})

test('报文已带终止符时：保留原头部，只把 Connection 改成 close（不重复添加）', async () => {
  const srv = await startFakeServer()
  try {
    const raw = Buffer.from(
      'GET /a HTTP/1.1\r\n' +
      'Host: 127.0.0.1:' + srv.port + '\r\n' +
      'Connection: keep-alive\r\n' +
      '\r\n',
      'latin1'
    )
    await sendRawHttpRequest({
      rawBytes: raw, hostname: '127.0.0.1', port: srv.port, isHttps: false,
      proxyUrl: '', ignoreCertErrors: true, timeoutMs: 5000,
    })
    const sent = srv.received()
    const connHeaders = sent.match(/^connection:.*$/gim) || []
    assert.equal(connHeaders.length, 1, 'Connection 头必须只有一个（原 keep-alive 被替换掉），实际: ' + JSON.stringify(connHeaders))
    assert.match(connHeaders[0], /close/i, '必须改成 close')
  } finally {
    srv.close()
  }
})

test('远端节点重放：响应头与正文之间必须有空行（HTTP 报文规范）', () => {
  // 2026-09-22 用户反馈：走扫描节点重放时，「响应头 + 响应体」粘在一起（最后一行头紧跟正文）。
  // 根因：拼报文时把分隔行注释掉了（`//fullBytes.set(sepBytes, off)`）。
  // 这里做源码级断言：拼装处必须补上 CRLFCRLF 分隔（并把上游可能带的结尾换行归一化掉）。
  const src = readFileSync(join(root(), 'src/components/subcomponent/Replay/ReplayHTTP.vue'), 'utf8')
  // 注意：源码里写的是**转义文本**（反斜杠 + r，共 8 个字符），不是真实 CRLF。
  // 用字符码拼出这 8 个字符，避免"到底是换行还是反斜杠"的转义歧义。
  const bs = String.fromCharCode(92)
  const sep = bs + 'r' + bs + 'n' + bs + 'r' + bs + 'n'
  assert.ok(
    src.includes('headersNorm') && src.includes(sep),
    '远端响应拼装必须补 CRLFCRLF 空行（否则头与正文粘在一起，报文不规范）',
  )
  assert.ok(
    !src.includes('//fullBytes.set(sepBytes'),
    '分隔行不能被注释掉',
  )
  // 状态行**自带结尾 CRLF**（Go 侧 tools 库：`fmt.Sprintf("%s %s\r\n", Proto, Status)`），
  // 而 ResponseRawHeaders 末尾没有空行 —— 两侧约定不同，所以必须先各自归一化再补，
  // 否则 `${statusLine}\r\n${headers}` 会**多出一个空行**（用户 2026-09-22 二次反馈）。
  assert.ok(
    src.includes('statusNorm') && src.includes('headersNorm'),
    '状态行与头部块都必须先归一化（去掉自带/多余的换行）再拼装',
  )
})

test('连接目标必须带端口：报文 Host 是 811 就不能连到 80（本地直发连错地方 = 零响应）', async () => {
  // 2026-09-22 用户实测定位：报文是 `Host: 10.10.10.192:811`，日志里却在连 `10.10.10.192:80`，
  // 于是"已连接但服务端零响应"、白等 30 秒。根因在渲染进程只传了 `req.host`（主机名，无端口），
  // 主进程拿不到端口就按 isHttps 默认 80/443。
  //
  // 这里分两段锁死：
  //   ① 解析契约：`parseRawHttpPacket` 必须从 Host 头里取出端口（811）；
  //   ② 传参契约：`ReplayHTTP.vue` 必须把 `host:port` 一起传给主进程（源码级断言）。
  const vue: string = readFileSync(join(root(), 'src/components/subcomponent/Replay/ReplayHTTP.vue'), 'utf8')
  assert.ok(
    !/targetHost:\s*req\.host\s*,/.test(vue),
    '不能只传 req.host（丢了端口）——必须传 host:port',
  )
  assert.ok(
    vue.includes('req.port') && vue.includes('connectHost'),
    '必须用 req.port 拼出带端口的连接目标（connectHost）',
  )

  // ① 解析契约：直接用真实解析函数，断言端口不丢
  //    注意 `parseRawHttpPacket` 的**字符串入参是 base64**（不是报文原文），所以传字节数组。
  const { parseRawHttpPacket } = await import('../src/components/js/httpUtils.ts')
  const pktBytes: Uint8Array = new TextEncoder().encode(
    'GET /index.php HTTP/1.1\r\nHost: 10.10.10.192:811\r\n\r\n')
  const req: any = parseRawHttpPacket(pktBytes, false)
  assert.equal(req.host, '10.10.10.192', 'Host 头里的主机名')
  assert.equal(req.port, 811, 'Host 头里的端口必须被解析出来（丢了就会连到 80）')
  const target: string = `${req.host}:${req.port}`
  assert.equal(target, '10.10.10.192:811', '拼给主进程的连接目标必须带 811')
})

test('LF 结尾的报文带正文：正文必须原样送达（此前按规范化后的头部长度取偏移会切歪）', async () => {
  // 报文若用 `\n` 结尾（很多工具复制出来就是），旧实现先把头部规范化成 `\r\n`，
  // 再用"规范化后的头部长度"去**原始字节**里切正文 —— 每多一行就多偏一个字节，
  // 正文被削掉开头若干字节（二进制正文尤其致命）。这里用 `\n` 结尾 + 正文精确复现。
  const BODY: string = 'hello world'
  const srv = await startFakeServer({
    respondWhen: (r: string) => r.includes('\r\n\r\n') && r.includes(BODY),
  })
  try {
    const raw: Buffer = Buffer.from(
      'POST /x HTTP/1.1\n' +
      'Host: 127.0.0.1:' + srv.port + '\n' +
      'Content-Length: ' + BODY.length + '\n' +
      '\n' +
      BODY,
      'latin1')

    await sendRawHttpRequest({
      rawBytes: raw, hostname: '127.0.0.1', port: srv.port, isHttps: false,
      proxyUrl: '', ignoreCertErrors: true, timeoutMs: 5000,
    })
    await waitFor(() => srv.received().includes(BODY))

    const sent: string = srv.received()
    assert.ok(sent.endsWith(BODY), '正文必须完整送达，实际结尾: ' + JSON.stringify(sent.slice(-20)))
    assert.ok(sent.includes('Content-Length: ' + BODY.length),
      'Content-Length 必须与实际正文长度一致')
    assert.ok(sent.includes('Host: 127.0.0.1:' + srv.port), 'Host 头必须保留（含端口）')
  } finally {
    srv.close()
  }
})

test('连错端口的表现是"零响应"：超时文案必须说清是"服务端没有任何响应"', async () => {
  // 用户实测场景的复刻：连到一个**接受 TCP 但从不回应**的服务端（等价于"连错了端口/
  // 目标端口上不是 HTTP"）。此时不能笼统说"响应未在限定时间内结束"——那会把排查方向
  // 带偏到"响应读不完"上去。必须明确"0 字节、服务端没有响应"。
  const srv = net.createServer(() => { /* 收下连接，什么都不做 */ })
  const port: number = await new Promise((resolve) => {
    srv.listen(0, '127.0.0.1', () => resolve((srv.address() as any).port))
  })
  try {
    await assert.rejects(
      () => sendRawHttpRequest({
        rawBytes: Buffer.from('GET / HTTP/1.1\r\nHost: 127.0.0.1:' + port + '\r\n\r\n', 'latin1'),
        hostname: '127.0.0.1', port, isHttps: false,
        proxyUrl: '', ignoreCertErrors: true, timeoutMs: 1500,
      }),
      (e: any) => {
        assert.match(e.message, /没有任何响应/, '必须点明"服务端没有任何响应（0 字节）"，实际: ' + e.message)
        assert.match(e.message, /127\.0\.0\.1:\d+/, '必须带上连接目标，便于发现连错端口')
        return true
      },
    )
  } finally {
    srv.close()
  }
})
