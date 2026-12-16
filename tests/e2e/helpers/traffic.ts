// 抓包造数助手：为「详情窗回退」用例造一条真实会话。
// 走公开 API（POST /api/capturing 开抓包）+ 经内核代理端口发一条真实 HTTP 请求——
// 不碰内部状态，这正是 e2e 的意义：会话列表里出现的行与真实使用完全同源。
//
// 为什么上游不能监听 127.0.0.1：内核对「明文 HTTP 到本地地址」走 BRANCH-5 直连透传、
// 故意不进会话列表（proxy.go handlePlainHTTP：避免界面自身 API 请求污染列表）。
// 所以上游绑定 0.0.0.0，用本机局域网 IPv4 作 Host —— 非本地地址按常规路径记录成会话。
import * as http from 'node:http';
import * as net from 'node:net';
import * as os from 'node:os';
import { apiBase } from './uisrv';

/** 非回环的局域网 IPv4；找不到（纯回环环境）返回 null */
function lanIPv4(): string | null {
  const ifaces = os.networkInterfaces();
  for (const name of Object.keys(ifaces)) {
    for (const it of ifaces[name] || []) {
      if (it.family === 'IPv4' && !it.internal) return it.address;
    }
  }
  return null;
}

/**
 * 开启抓包并经代理产生一条 GET /qing-e2e-flow 会话。
 * 流程：POST /api/capturing {enable:true} → 读 /api/proxy/config 拿代理地址 →
 * 起临时上游 → 以绝对 URI 形式经代理发 GET → 轮询 /api/flows 直到该会话可见。
 */
export async function captureOneFlow(): Promise<{ flowMarker: string }> {
  const base = apiBase();

  const capRes = await fetch(base + '/api/capturing', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enable: true }),
    signal: AbortSignal.timeout(10_000),
  });
  if (!capRes.ok) throw new Error(`开启抓包失败：${capRes.status} ${await capRes.text()}`);
  const capBody = (await capRes.json()) as { ok?: boolean; listen?: string };
  if (!capBody.ok) throw new Error(`开启抓包被拒：${JSON.stringify(capBody)}`);

  // 代理地址：external 模式（.app）与 self 模式统一从配置 API 探测
  const cfgRes = await fetch(base + '/api/proxy/config', { signal: AbortSignal.timeout(10_000) });
  const cfg = (await cfgRes.json()) as { listenIP?: string; port?: number };
  const proxyHost =
    cfg.listenIP && cfg.listenIP !== '0.0.0.0' && net.isIPv4(cfg.listenIP) ? cfg.listenIP : '127.0.0.1';
  const proxyPort = cfg.port || 9000;

  const lan = lanIPv4();
  if (!lan) throw new Error('找不到非回环 IPv4 地址：明文 HTTP 到本地地址会被内核 BRANCH-5 透传、不进会话列表');

  // 临时上游：只服务于这一条会话
  const upstream = http.createServer((_req, res) => {
    res.writeHead(200, { 'content-type': 'text/plain' });
    res.end('qing-e2e-ok');
  });
  const upstreamPort = await new Promise<number>((resolve, reject) => {
    upstream.once('error', reject);
    upstream.listen(0, '0.0.0.0', () => {
      const addr = upstream.address();
      if (addr && typeof addr === 'object') resolve(addr.port);
      else reject(new Error('上游监听失败'));
    });
  });
  // 会话标记：host:port 在列表行里唯一（端口随机），用它定位行
  const flowMarker = `${lan}:${upstreamPort}`;

  try {
    await proxiedGet(proxyHost, proxyPort, `http://${lan}:${upstreamPort}/qing-e2e-flow`);
    // 等会话出现在 /api/flows（内核记录与快照重建是异步的）
    const deadline = Date.now() + 8_000;
    while (Date.now() < deadline) {
      const res = await fetch(base + '/api/flows?limit=50', { signal: AbortSignal.timeout(3_000) });
      if (res.ok) {
        const flows = (await res.json()) as Array<{ url?: string; host?: string }>;
        if (flows.some((f) => (f.url || '').includes('/qing-e2e-flow'))) return { flowMarker };
      }
      await new Promise((r) => setTimeout(r, 300));
    }
    throw new Error('会话未出现在 /api/flows（8s）');
  } finally {
    await new Promise<void>((r) => upstream.close(() => r()));
  }
}

/** 经 HTTP 代理发一条绝对 URI 的 GET（标准代理用法，MITM 内核按首字节识别协议） */
function proxiedGet(proxyHost: string, proxyPort: number, absoluteUrl: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const u = new URL(absoluteUrl);
    const req = http.request({
      host: proxyHost,
      port: proxyPort,
      method: 'GET',
      path: absoluteUrl, // 代理请求：绝对 URI
      headers: { host: u.host },
      timeout: 10_000,
    });
    req.on('response', (res) => {
      res.resume();
      res.on('end', resolve);
      res.on('error', reject);
    });
    req.on('timeout', () => {
      req.destroy(new Error(`代理请求超时：${absoluteUrl} via ${proxyHost}:${proxyPort}`));
    });
    req.on('error', reject);
    req.end();
  });
}
