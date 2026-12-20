// global-setup：为整套用例自举被测 uisrv。
//
// 两种模式：
//  1) self（默认）：`go build -tags http2legacy ./cmd/core` 出无壳内核（cmd/core 没有任何
//     壳 hook 注册 ⇒ 前端所有 window.* 探测都落空 ⇒ 走页内回退路径），并启动**两个实例**
//     （#23 双内核底座）：
//       · 「新前端内核」：QING_NEW_UI=all —— 已迁移路由走新前端、其余旧前端（其余用例默认打它）；
//       · 「旧前端内核」：QING_NEW_UI=0 —— 全部旧前端（旧版特征测试 tests/legacy/ 默认打它）。
//     两者各自随机空闲端口、独立临时沙箱（QING_CONFIG_DIR + -certdir）与独立日志，互不串扰，
//     绝不碰用户真实的 ~/.qing。
//     迁移期说明：内核读取 QING_NEW_UI 自 #21 生效，其合入前两个实例都服务旧前端——
//     这正是双内核底座先行的预期状态。
//  2) external：环境变量 QING_E2E_URL 指向已运行的 uisrv（macos.yml 冒烟：先起 .app 再跑本套件）。
//     只有**一个**实例，不自举、不设置本变量以外的环境；旧版特征测试由
//     helpers/kernels.ts#skipIfExternal() 显式跳过。
//     注意：self 模式绝不把内核地址写进 process.env.QING_E2E_URL——workers 会继承环境，
//     这会把 self 误判成 external 单实例模式；连接信息一律走 .state/server.json。
import { spawn, execFileSync } from 'node:child_process';
import * as fs from 'node:fs';
import * as net from 'node:net';
import * as os from 'node:os';
import * as path from 'node:path';
import {
  CORE_BIN,
  E2E_DIR,
  externalUrl,
  readState,
  writeState,
  STATE_DIR,
  type KernelState,
  type ServerState,
} from './helpers/server-state';

const REPO_ROOT = path.resolve(E2E_DIR, '..', '..');
const CORE_DIR = path.join(REPO_ROOT, 'src', 'core');
const FRONTEND_DIR = path.join(REPO_ROOT, 'frontend');
/** 新前端产物入口（内核 go:embed 在 go build 时打包 dist/，必须先建前端再编内核） */
const DIST_APP_ENTRY = path.join(CORE_DIR, 'internal', 'uisrv', 'dist', 'app', 'qr.html');

const KERNEL_LABEL = { new: '新前端内核', old: '旧前端内核' } as const;

/**
 * 构建新前端（工单 #26 e2e 自举）：内核经 //go:embed all:dist 在 go build 时携带产物，
 * 顺序必须「先建前端、后编内核」。QING_SKIP_FRONTEND_BUILD=1 显式复用已有产物
 * （产物缺失直接报错——静默跳过会让 /qr 回退旧前端，用例会以错误的方式「通过」）。
 */
function buildFrontend(): void {
  if (process.env.QING_SKIP_FRONTEND_BUILD === '1') {
    if (!fs.existsSync(DIST_APP_ENTRY)) {
      throw new Error(
        'QING_SKIP_FRONTEND_BUILD=1 但产物缺失（src/core/internal/uisrv/dist/app/qr.html）——先 cd frontend && npm ci && npm run build',
      );
    }
    console.log('[e2e] 跳过前端构建，复用已有产物 dist/app/');
    return;
  }
  if (!fs.existsSync(path.join(FRONTEND_DIR, 'node_modules'))) {
    throw new Error('frontend/node_modules 不存在——先 cd frontend && npm ci');
  }
  try {
    execFileSync('npm', ['run', 'build'], {
      cwd: FRONTEND_DIR,
      stdio: ['ignore', 'pipe', 'inherit'],
    });
  } catch (err) {
    throw new Error(`前端构建失败（cd frontend && npm run build）：\n${String(err)}`);
  }
  if (!fs.existsSync(DIST_APP_ENTRY)) {
    throw new Error('前端构建完成但 dist/app/qr.html 不存在——检查 frontend/vite.config.ts 的 outDir');
  }
}

async function main(): Promise<void> {
  fs.mkdirSync(STATE_DIR, { recursive: true });
  // 上一次异常残留的旧状态清理掉，避免误杀无关进程（兼容 #23 之前的单内核旧格式）
  killStaleKernels();

  const external = externalUrl();
  if (external) {
    writeState({ mode: 'external', apiBase: external });
    console.log(`[e2e] external 模式：直连外部 uisrv ${external}（单实例，不自举内核）`);
    return;
  }

  console.log(`[e2e] 构建前端（frontend/ → src/core/internal/uisrv/dist/app/）...`);
  buildFrontend();

  console.log(`[e2e] 构建 headless 内核（-tags http2legacy）...`);
  try {
    execFileSync('go', ['build', '-tags', 'http2legacy', '-o', CORE_BIN, './cmd/core'], {
      cwd: CORE_DIR,
      stdio: ['ignore', 'pipe', 'inherit'],
    });
  } catch (err) {
    throw new Error(
      `go build 失败（需要本机可用 go 1.26+，且必须带 -tags http2legacy）：\n${String(err)}`,
    );
  }

  const newFrontend = await startKernel('all', 'new');
  let oldFrontend: KernelState;
  try {
    oldFrontend = await startKernel('0', 'old');
  } catch (err) {
    // 第二个起不来：把第一个也收掉，不留残留进程与沙箱
    await stopKernel(newFrontend);
    throw err;
  }

  writeState({
    mode: 'self',
    apiBase: newFrontend.apiBase, // 默认入口 = 新前端内核
    newFrontend,
    oldFrontend,
  });
  console.log(
    `[e2e] 双内核就绪：新前端 ${newFrontend.apiBase}（pid=${newFrontend.pid}）｜` +
      `旧前端 ${oldFrontend.apiBase}（pid=${oldFrontend.pid}）`,
  );
}

/** 启动一个内核实例并等 /api/health 就绪；失败时自行收尸（杀进程 + 删沙箱不在此做，交给调用方/teardown） */
async function startKernel(qingNewUi: 'all' | '0', tag: 'new' | 'old'): Promise<KernelState> {
  const label = KERNEL_LABEL[tag];
  const apiPort = await freePort();
  const proxyPort = await freePort();
  const apiBase = `http://127.0.0.1:${apiPort}`;

  // 临时沙箱：配置（QING_CONFIG_DIR）与 CA 证书（-certdir）全部隔离，不污染 ~/.qing；
  // 两个内核各用各的（前缀 qing-e2e-new- / qing-e2e-old-，便于识别残留）
  const sandbox = fs.mkdtempSync(path.join(os.tmpdir(), `qing-e2e-${tag}-`));
  const configDir = path.join(sandbox, 'config');
  const certDir = path.join(sandbox, 'certs');
  fs.mkdirSync(configDir, { recursive: true });

  const logFile = path.join(STATE_DIR, `core-${tag}.log`);
  const logStream = fs.openSync(logFile, 'w');
  console.log(
    `[e2e] 启动${label}（QING_NEW_UI=${qingNewUi}）：api=${apiBase} proxy=127.0.0.1:${proxyPort} sandbox=${sandbox}`,
  );
  const child = spawn(
    CORE_BIN,
    ['-addr', `127.0.0.1:${proxyPort}`, '-api', `127.0.0.1:${apiPort}`, '-certdir', certDir],
    {
      cwd: CORE_DIR,
      env: {
        ...process.env,
        QING_CONFIG_DIR: configDir,
        QING_NEW_UI: qingNewUi,
        QING_LOCALE: process.env.QING_LOCALE || 'zh-CN',
        LANG: 'zh_CN.UTF-8',
      },
      stdio: ['ignore', logStream, logStream],
    },
  );

  let exitInfo: string | null = null;
  child.on('exit', (code, signal) => {
    exitInfo = `code=${code} signal=${signal}`;
  });

  const deadline = Date.now() + 60_000;
  let lastErr: unknown = null;
  while (Date.now() < deadline) {
    if (exitInfo !== null) {
      throw new Error(`${label}提前退出（${exitInfo}），日志见 ${logFile}`);
    }
    try {
      const res = await fetch(`${apiBase}/api/health`, { signal: AbortSignal.timeout(1500) });
      if (res.ok) {
        const body = (await res.json()) as { status?: string };
        if (body.status === 'ok') {
          child.removeAllListeners('exit');
          return {
            apiBase,
            proxyBase: `http://127.0.0.1:${proxyPort}`,
            pid: child.pid,
            sandbox,
            log: logFile,
          };
        }
      }
    } catch (e) {
      lastErr = e;
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  try {
    child.kill('SIGKILL');
  } catch {
    /* ignore */
  }
  throw new Error(`等待${label} /api/health 超时（60s）：${String(lastErr)}，日志见 ${logFile}`);
}

/** 停一个内核进程（SIGTERM → 5s 宽限 → SIGKILL）并删除其沙箱 */
async function stopKernel(k: KernelState): Promise<void> {
  if (k.pid) {
    try {
      process.kill(k.pid, 'SIGTERM');
    } catch {
      /* 已退出 */
    }
    const deadline = Date.now() + 5_000;
    while (Date.now() < deadline) {
      try {
        process.kill(k.pid, 0);
        await new Promise((r) => setTimeout(r, 100));
      } catch {
        break;
      }
    }
    try {
      process.kill(k.pid, 'SIGKILL');
    } catch {
      /* ignore */
    }
  }
  if (k.sandbox) {
    try {
      fs.rmSync(k.sandbox, { recursive: true, force: true });
    } catch {
      /* ignore */
    }
  }
}

/** 清理上一次异常残留的自举内核（兼容单内核旧格式与 #23 起的双内核格式） */
function killStaleKernels(): void {
  const stale = readState();
  if (!stale || stale.mode !== 'self') return;
  const legacyShape = stale as ServerState & { pid?: number };
  const pids = [legacyShape.pid, stale.newFrontend?.pid, stale.oldFrontend?.pid].filter(
    (p): p is number => typeof p === 'number',
  );
  for (const pid of pids) {
    try {
      process.kill(pid, 0);
      process.kill(pid, 'SIGKILL');
    } catch {
      /* 已退出 */
    }
  }
}

function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address();
      if (addr && typeof addr === 'object') {
        const port = addr.port;
        srv.close(() => resolve(port));
      } else {
        srv.close(() => reject(new Error('无法分配空闲端口')));
      }
    });
    srv.on('error', reject);
  });
}

export default main;
