import { latin1Text, latin1Bytes, fixReuseConnectionClose, fixReuseContentLength } from '../src/components/js/utils/packetByteView.ts'
const USER = [
  'POST / HTTP/1.1','Host: bas.cninfo.com.cn','User-Agent: Mozilla/5.0','Accept: */*',
  'Content-Type: application/x-www-form-urlencoded','Content-Length: 88',
  'Transfer-Encoding: chunked','Connection: keep-alive','','0','',
  'GET /api/base/zzsmug123456 HTTP/1.1','Host: bas.cninfo.com.cn','Connection: close',
].join('\r\n')
const t1 = USER + '\r\n\r\n'
console.log('ensure len', latin1Bytes(t1).length)
const c = fixReuseConnectionClose(latin1Bytes(t1))
console.log('connClose changed', c.changed, 'len', c.bytes.length)
const l = fixReuseContentLength(c.bytes)
console.log('clFix changed', l.changed, 'len', l.bytes.length)
const s = latin1Text(l.bytes)
console.log('CL line:', s.match(/Content-Length: \d+/i)?.[0])
const sep = s.indexOf('\r\n\r\n')
console.log('sepIdx', sep, 'body len', s.length - sep - 4)
console.log('body:', JSON.stringify(s.slice(sep + 4)))
