import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { buildFingerChain, groupFingerResultsByDomain } from '../src/components/js/fingerprint/fingerprintChain.ts';

// ── 指纹链路构建单测（2026-10-23 指纹识别功能） ──

describe('buildFingerChain', () => {
  it('典型链路：WordPress › PHP › Nginx + WAF/CDN 徽章', () => {
    const chain = buildFingerChain([
      { Tech: 'nginx', Dim: 'server', Score: 90, Confirmed: true },
      { Tech: 'php', Dim: 'lang', Score: 90, Confirmed: true },
      { Tech: 'wordpress', Dim: 'app', Score: 95, Confirmed: true },
      { Tech: 'safedog', Dim: 'waf', Score: 90, Confirmed: true },
      { Tech: 'cloudflare', Dim: 'cdn', Score: 90, Confirmed: false },
    ], [
      { id: 'wordpress', nameCn: 'WordPress' },
      { id: 'php', nameCn: 'PHP' },
      { id: 'nginx', nameCn: 'Nginx' },
      { id: 'safedog', nameCn: '安全狗' },
      { id: 'cloudflare', nameCn: 'Cloudflare' },
    ]);
    assert.equal(chain.mainText, 'WordPress › PHP › Nginx');
    assert.equal(chain.main.length, 3);
    assert.deepEqual(chain.main.map((s) => s.dim), ['app', 'lang', 'server']);
    // 未确认的 CDN 不进徽章
    assert.equal(chain.badges.length, 1);
    assert.equal(chain.badges[0].dim, 'waf');
    assert.deepEqual(chain.badges[0].names, ['安全狗']);
  });

  it('全部未确认时回退展示最高分项（避免整条空白）', () => {
    const chain = buildFingerChain([
      { Tech: 'typecho', Dim: 'app', Score: 60, Confirmed: false },
    ]);
    assert.equal(chain.mainText, 'typecho');
  });

  it('未知技术 ID 原样展示；同维度多技术按出现序去重', () => {
    const chain = buildFingerChain([
      { Tech: 'zz-oa', Dim: 'app', Score: 80, Confirmed: true },
      { Tech: 'zz-oa', Dim: 'app', Score: 70, Confirmed: true },
    ]);
    assert.deepEqual(chain.main[0].names, ['zz-oa']);
  });

  it('空命中返回空链', () => {
    const chain = buildFingerChain([]);
    assert.equal(chain.mainText, '');
    assert.equal(chain.main.length, 0);
  });
});

describe('groupFingerResultsByDomain', () => {
  it('按域名分组且域名升序', () => {
    const rows = [
      { Domain: 'http://b.com', Tech: 'php', Dim: 'lang', Score: 90, Confirmed: true },
      { Domain: 'http://a.com', Tech: 'wordpress', Dim: 'app', Score: 95, Confirmed: true },
      { Domain: 'http://b.com', Tech: 'nginx', Dim: 'server', Score: 90, Confirmed: true },
    ];
    const groups = groupFingerResultsByDomain(rows);
    const keys = [...groups.keys()];
    assert.deepEqual(keys, ['http://a.com', 'http://b.com']);
    assert.equal(groups.get('http://b.com')!.length, 2);
  });
});

// ── 版本提取与展示（2026-10-28 用户需求：识别结果要显示具体版本） ──
import { extractTechVersion } from '../src/components/js/fingerprint/fingerprintChain.ts';

describe('extractTechVersion', () => {
  it('响应头原文：Apache / PHP / nginx / Tomcat / IIS / OpenSSL 的版本', () => {
    const ev = (s: string) => [{ Matched: s }];
    assert.equal(extractTechVersion('apache', ev('Server: Apache/2.4.39 (Win64) OpenSSL/1.1.1b')), '2.4.39');
    assert.equal(extractTechVersion('php', ev('X-Powered-By: PHP/8.0.2')), '8.0.2');
    assert.equal(extractTechVersion('nginx', ev('server: nginx/1.18.0')), '1.18.0');
    assert.equal(extractTechVersion('tomcat', ev('<h3>Apache Tomcat/7.0.109</h3>')), '7.0.109');
    assert.equal(extractTechVersion('microsoft-iis', ev('Server: Microsoft-IIS/10.0')), '10.0');
    assert.equal(extractTechVersion('openssl', ev('Server: Apache/2.4.39 (Win64) OpenSSL/1.1.1b')), '1.1.1b');
  });

  it('操作系统：中间夹字母的写法（Windows NT 10.0）取带点版本号', () => {
    assert.equal(extractTechVersion('windows', [{ Matched: 'User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64)' }]), '10.0');
  });

  it('抠不出版本 / 技术名不在原文时返回空（保守不显示）', () => {
    assert.equal(extractTechVersion('apache', [{ Matched: 'Server: Apache (Win64)' }]), '');
    assert.equal(extractTechVersion('tomcat', [{ Matched: 'Server: Apache/2.4.39' }]), '');
    assert.equal(extractTechVersion('', [{ Matched: 'Server: Apache/2.4.39' }]), '');
    assert.equal(extractTechVersion('apache', []), '');
  });

  it('链路展示：版本拼进名称（apache/2.4.39），无版本保持纯名称', () => {
    const chain = buildFingerChain([
      { Tech: 'apache', Dim: 'server', Score: 85, Confirmed: true, Version: '2.4.39' },
      { Tech: 'php', Dim: 'lang', Score: 90, Confirmed: true, Version: '8.0.2' },
      { Tech: 'windows', Dim: 'os', Score: 60, Confirmed: true, Version: '10.0' },
      { Tech: 'apache-web-server', Dim: 'app', Score: 85, Confirmed: true },
    ]);
    assert.equal(chain.mainText, 'apache-web-server › php/8.0.2 › apache/2.4.39');
    assert.deepEqual(chain.badges[0], { dim: 'os', names: ['windows/10.0'] });
  });
});
