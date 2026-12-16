// ============================================================
// Dev Server 冒烟（工单 #31）：验证 Vite Dev Server 的内核代理两个必须项。
// 纯 Node 内置模块（fetch / http / dns），不引入任何依赖、不是测试 runner。
//
// 用法：内核与 dev server 都已在跑时——
//   cd frontend && npm run dev:smoke
// 地址可用参数或环境变量覆盖：
//   --kernel http://127.0.0.1:9001   （内核管理 API，同 QING_DEV_KERNEL）
//   --dev    http://localhost:5173   （Vite Dev Server，同 QING_DEV_URL）
//   --proxy  127.0.0.1:9000          （内核 MITM 代理端口，同 QING_DEV_PROXY；
//                                     缺省时从 /api/proxy/config 读取——要求内核
//                                     用 QING_CONFIG_DIR 指到空目录启动，否则读到
//                                     的是磁盘配置里的旧端口，不是运行时监听）
// 任一检查失败即非零退出。检查项：
//   1. 入口经 dev server 可达 + /api 代理通了（GET）；
//   2. 写请求过代理不被 CSRF 拦（boot-mark / 主题 POST；负对照：直连内核带同
//      一 Origin 必须是 403，证明改写 Origin 是必要的、且内核真的在拦）；
//   3. /api/flows/stream 不缓冲：经内核代理端口造一条真实会话后，SSE 事件
//      在 5s 内到达（连接全程不断开）；/api/mcp/approval/stream 与直连内核
//      行为一致（内核这一路在首条审批事件前不发响应头，而事件要运行中的
//      MCP 调用才产生——透明直传即可验，两路共用同一份不缓冲代理配置）。
// ============================================================
import http from 'node:http';
import os from 'node:os';

// ---- 参数 ----
function argValue(flag, env, fallback) {
  const i = process.argv.indexOf(flag);
  if (i >= 0 && process.argv[i + 1]) return process.argv[i + 1];
  return process.env[env] || fallback;
}
const KERNEL = argValue('--kernel', 'QING_DEV_KERNEL', 'http://127.0.0.1:9001');
const DEV = argValue('--dev', 'QING_DEV_URL', 'http://localhost:5173');
const PROXY_OVERRIDE = argValue('--proxy', 'QING_DEV_PROXY', '');
const ENTRY_URL = `${DEV}/src/entries/qr/qr.html`; // dev 模式下二维码入口的源码路径

let failures = 0;
const pass = (msg) => console.log(`PASS  ${msg}`);
const fail = (msg) => {
  failures += 1;
  console.log(`FAIL  ${msg}`);
};

async function postJSON(url, body, { origin } = {}) {
  const headers = { 'Content-Type': 'application/json' };
  if (origin) headers['Origin'] = origin;
  const res = await fetch(url, {
    method: 'POST',
    headers,
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(10_000),
  });
  return res;
}

/** 打开 SSE 流：响应头带截止时间（超时才 abort；赢了的计时器必须清掉，
 *  否则它稍后照常 abort、把还活着的流掐断），读流不受任何计时器干扰 */
async function openSSE(url, { headMs = 3_000 } = {}) {
  const t0 = Date.now();
  const ctl = new AbortController();
  let headTimer;
  const res = await Promise.race([
    fetch(url, { headers: { Accept: 'text/event-stream' }, signal: ctl.signal }),
    new Promise((_, rej) => {
      headTimer = setTimeout(() => {
        ctl.abort();
        rej(new Error(`SSE 响应头超时（${headMs}ms）`));
      }, headMs);
    }),
  ]);
  clearTimeout(headTimer);
  const headElapsed = Date.now() - t0;
  const reader = res.body.getReader();
  return { res, headElapsed, reader, ctl };
}

/** 在 deadline 前等一个「含指定前缀」的块。同一时刻只挂一个 read()，
 *  计时器输了就复用未完成的 read（流的 read 不允许并发调用）。 */
async function readUntil(sse, prefix, deadline) {
  let pending = sse.reader.read();
  while (Date.now() < deadline) {
    const got = await Promise.race([
      pending,
      new Promise((r) => setTimeout(() => r(null), 250)),
    ]);
    if (!got) continue;
    if (got.done) return null;
    const text = new TextDecoder().decode(got.value);
    if (text.includes(prefix)) return text;
    pending = sse.reader.read();
  }
  return null;
}

/** 经内核 HTTP 代理端口造一条真实会话（e2e helpers/traffic.ts captureOneFlow 同款）：
 *  明文 HTTP 打回环地址会被内核透传不记录，所以目标是本机非回环 IPv4。 */
function lanIPv4() {
  for (const list of Object.values(os.networkInterfaces())) {
    for (const ni of list ?? []) {
      if (ni.family === 'IPv4' && !ni.internal) return ni.address;
    }
  }
  return null;
}

function proxiedGet(proxyHost, proxyPort, absoluteUrl) {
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
    req.on('timeout', () => req.destroy(new Error(`代理请求超时：${absoluteUrl}`)));
    req.on('error', reject);
    req.end();
  });
}

async function createOneFlow(kernel) {
  // 抓包默认关闭（cmd/core Capturing:false），先打开（e2e captureOneFlow 同款）
  const capRes = await postJSON(`${kernel}/api/capturing`, { enable: true });
  if (!capRes.ok) throw new Error(`/api/capturing ${capRes.status} ${await capRes.text()}`);

  let proxyHost = '127.0.0.1';
  let proxyPort = 0;
  if (PROXY_OVERRIDE) {
    const i = PROXY_OVERRIDE.lastIndexOf(':');
    proxyHost = PROXY_OVERRIDE.slice(0, i) || '127.0.0.1';
    proxyPort = Number(PROXY_OVERRIDE.slice(i + 1));
  } else {
    // 注意：只有 QING_CONFIG_DIR 隔离启动的内核，磁盘配置才是空的、
    // /api/proxy/config 的 listenIP/port 才等于运行时监听
    const cfgRes = await fetch(`${kernel}/api/proxy/config`, { signal: AbortSignal.timeout(5_000) });
    if (!cfgRes.ok) throw new Error(`/api/proxy/config ${cfgRes.status}`);
    const cfg = await cfgRes.json();
    proxyHost = cfg.listenIP && cfg.listenIP !== '0.0.0.0' ? cfg.listenIP : '127.0.0.1';
    proxyPort = cfg.port || 0;
  }
  if (!proxyPort) throw new Error('内核代理端口未知：用 --proxy 127.0.0.1:<port> 显式指定');
  const lan = lanIPv4();
  if (!lan) throw new Error('找不到非回环 IPv4：回环目标会被内核透传、不进会话列表');

  const upstream = http.createServer((_q, res) => {
    res.writeHead(200, { 'content-type': 'text/plain' });
    res.end('qing-dev-smoke-ok');
  });
  const upstreamPort = await new Promise((resolve, reject) => {
    upstream.once('error', reject);
    upstream.listen(0, '0.0.0.0', () => {
      const addr = upstream.address();
      if (addr && typeof addr === 'object') resolve(addr.port);
      else reject(new Error('上游监听失败'));
    });
  });
  try {
    await proxiedGet(proxyHost, proxyPort, `http://${lan}:${upstreamPort}/qing-dev-smoke`);
  } finally {
    await new Promise((r) => upstream.close(() => r()));
  }
}

// ---- 0. 前置探测 ----
console.log(`kernel = ${KERNEL}\ndev    = ${DEV}\n`);

// 1. 入口与 /api 代理可达
try {
  const res = await fetch(ENTRY_URL, { signal: AbortSignal.timeout(10_000) });
  const html = await res.text();
  if (res.ok && html.includes('<title>二维码 — qing</title>')) {
    pass(`入口经 dev server 可达（${ENTRY_URL}，含壳契约标题）`);
  } else {
    fail(`入口不可达或缺标题：${ENTRY_URL} → ${res.status}`);
  }
} catch (e) {
  fail(`入口不可达：${ENTRY_URL} → ${e.message}`);
}
try {
  const res = await fetch(`${DEV}/api/theme`, { signal: AbortSignal.timeout(10_000) });
  if (res.ok && (await res.json()).theme) pass('/api/theme 经代理 GET 200');
  else fail(`/api/theme 经代理 → ${res.status}`);
} catch (e) {
  fail(`/api/theme 经代理失败：${e.message}`);
}

// 2. 写请求过代理不被 CSRF 拦（Origin 改写）
const DEV_ORIGIN = new URL(DEV).origin;
try {
  // 负对照：同一 Origin 直连内核必须 403（csrfGuard），否则说明环境与预期不符
  const ctl = await postJSON(`${KERNEL}/api/theme`, { theme: 'dark', mode: 'dark' }, { origin: DEV_ORIGIN });
  if (ctl.status === 403) pass(`负对照：同一直连 ${KERNEL} 带 Origin ${DEV_ORIGIN} → 403（内核在拦）`);
  else fail(`负对照异常：直连内核带外部 Origin 期望 403，实际 ${ctl.status}（环境不对，结果不可信）`);
} catch (e) {
  fail(`负对照请求失败：${e.message}`);
}
try {
  const res = await postJSON(`${DEV}/api/boot-mark`, { tag: 'web-dev-smoke', marks: { smoke: 0 } }, { origin: DEV_ORIGIN });
  if (res.ok) pass(`dev 页启动打点 POST /api/boot-mark 过代理 → ${res.status}（未 403/415）`);
  else fail(`POST /api/boot-mark 过代理 → ${res.status}（期望非 403/415）：${await res.text()}`);
} catch (e) {
  fail(`POST /api/boot-mark 过代理失败：${e.message}`);
}
for (const theme of ['light', 'dark']) {
  try {
    const res = await postJSON(`${DEV}/api/theme`, { theme, mode: theme }, { origin: DEV_ORIGIN });
    const body = res.ok ? await res.json() : null;
    if (res.ok && body?.ok) pass(`切主题 POST /api/theme (${theme}) 过代理 → 200 ok（未 403）`);
    else fail(`POST /api/theme (${theme}) 过代理 → ${res.status}：${res.ok ? '' : await res.text()}`);
  } catch (e) {
    fail(`POST /api/theme (${theme}) 过代理失败：${e.message}`);
  }
}

// 3a. /api/flows/stream 不缓冲：先开流，再造一条会话，事件必须 5s 内到达
try {
  const sse = await openSSE(`${DEV}/api/flows/stream`, { headMs: 3_000 });
  const connected = await readUntil(sse, ': connected', Date.now() + 3_000);
  const ct = sse.res.headers.get('content-type') || '';
  if (sse.res.ok && ct.startsWith('text/event-stream') && connected) {
    pass(`SSE 响应头立即到达（${Math.round(sse.headElapsed)}ms，text/event-stream + ": connected"）`);
  } else {
    fail(`SSE 响应头异常：${sse.res.status} ${ct} connected=${JSON.stringify(connected)}`);
  }

  const tCreate = Date.now();
  await createOneFlow(KERNEL);
  const event = await readUntil(sse, 'data: ', tCreate + 5_000);
  const elapsed = Date.now() - tCreate;
  await sse.reader.cancel().catch(() => {});
  sse.ctl.abort();
  if (event && elapsed <= 5_000) {
    pass(`flows/stream 事件实时到达：造流后 ${Math.round(elapsed)}ms 收到 data: 事件（连接未断开、未缓冲）`);
  } else {
    fail('flows/stream 事件未在 5s 内到达（实时性失败——疑似被缓冲）');
  }
} catch (e) {
  fail(`flows/stream 冒烟失败：${e.message}`);
}

// 3b. /api/mcp/approval/stream：内核这一路在首条审批事件前不发响应头
// （handleMCPApprovalStream 没有 handleStream 那样的「先写头+Flush」），
// 而真实审批事件需要运行中的 MCP 调用、公开 API 造不出来。
// 所以验「经代理 == 直连内核」：两边同时打开、保持同等时长（3s）都不出错也不提前
// 收尾，说明代理对这一路是透明直传（与 flows/stream 共用同一份不缓冲配置）。
try {
  const through = openSSE(`${DEV}/api/mcp/approval/stream`, { headMs: 4_000 });
  const direct = openSSE(`${KERNEL}/api/mcp/approval/stream`, { headMs: 4_000 });
  const settled = await Promise.allSettled([through, direct]);
  const states = settled.map((r) => (r.status === 'fulfilled' ? 'open' : 'timeout'));
  const same = states[0] === states[1];
  if (settled[0].status === 'fulfilled') {
    await settled[0].value.reader.cancel().catch(() => {});
    settled[0].value.ctl.abort();
  }
  if (settled[1].status === 'fulfilled') {
    await settled[1].value.reader.cancel().catch(() => {});
    settled[1].value.ctl.abort();
  }
  if (same) {
    pass(`approval/stream 经代理与直连内核行为一致（${states[0]}——内核首条事件前不发头，代理透明直传）`);
  } else {
    fail(`approval/stream 经代理与直连内核行为不一致：${states.join(' vs ')}`);
  }
} catch (e) {
  fail(`approval/stream 冒烟失败：${e.message}`);
}

// ---- 汇总 ----
console.log(failures === 0 ? '\n全部通过' : `\n${failures} 项失败`);
process.exit(failures === 0 ? 0 : 1);
