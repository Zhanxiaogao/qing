// Vite 配置（工单 #26）：
// - 多入口 MPA：entries/ 下每个窗口群组一个 HTML 入口（方案 §4.1）；Phase 0 只有 /qr。
// - 产物输出到 src/core/internal/uisrv/dist/app/（内核 //go:embed all:dist 嵌入，#21 契约）。
//   emptyOutDir 只清空 app/ 子目录本身，不碰入库的占位文件 dist/.gitkeep。
// - 入口 HTML 平铺：源码按分层放 src/entries/<name>/qr.html，产物必须正好是 app/qr.html
//   （内核路由登记表 entry = "app/qr.html"，ui_newui.go）。flattenEntryHtml 在产物清单里
//   把 src/entries/ 下的相对路径拍平成文件名——只动 bundle 里的文件名，不碰任何引用
//   （分片引用都是根绝对路径 /assets/...，与内核 /assets/* 映射一致）。
// - 字体策略：全站默认采用系统无衬线字体栈，不打包或依赖内置字体文件。
// - Dev Server 代理：/api、/favicon.ico 转发到运行中的内核
//   （地址：环境变量 QING_DEV_KERNEL，默认 http://127.0.0.1:9001 = cmd/core -api 的默认值）。
//   两个必须项：① onProxyReq 改写 Origin —— csrfGuard 要求带 Origin 的写请求与 Host
//   同源（middleware.go originIsSelfUI），changeOrigin 只改 Host 不改 Origin，不改写必 403；
//   ② SSE 两路（/api/flows/stream、/api/mcp/approval/stream）不缓冲、不设代理超时——
//   内核两路都是纯 SSE（GET + Flush，非 WebSocket，见 flows_api.go handleStream /
//   mcp_bridge.go handleMCPApprovalStream），所以 ws:false。
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { fileURLToPath } from 'node:url';
import { defineConfig, type Plugin, type ProxyOptions, type UserConfig } from 'vite';

const DIST_APP = fileURLToPath(new URL('../src/core/internal/uisrv/dist/app/', import.meta.url));

/** 内核地址（cmd/core -api）：QING_DEV_KERNEL 覆盖，默认 = 内核默认管理端口 */
const KERNEL_ORIGIN = process.env.QING_DEV_KERNEL || 'http://127.0.0.1:9001';

/**
 * 代理到内核。changeOrigin 把 Host 改成内核地址，但浏览器发出的 Origin
 * （fetch 对一切非 GET/HEAD 请求都会带，同源也不例外）仍是 Dev Server 的源——
 * csrfGuard 比对 Origin 与请求 Host，不一致直接 403。所以这里在 proxyReq 上把
 * Origin 同步改写为即将发出的 Host（changeOrigin 之后 proxyReq 的 Host 已是内核地址；
 * 内核侧 originIsSelfUI 只认回环主机，故本代理只适合指向本机内核）。
 */
function proxyToKernel(sse: boolean): ProxyOptions {
  return {
    target: KERNEL_ORIGIN,
    changeOrigin: true,
    ws: false, // 内核两路 SSE 都是纯 HTTP 流，不是 WebSocket
    // 长连接（SSE 无事件时可能长期静默）：不设代理层超时
    timeout: sse ? 0 : undefined,
    proxyTimeout: sse ? 0 : undefined,
    // http-proxy 默认即透传流式响应；这里不设 buffer，保证 SSE 逐条到达
    configure: (proxy) => {
      proxy.on('proxyReq', (proxyReq) => {
        const host = proxyReq.getHeader('Host');
        if (typeof host === 'string' && host) {
          proxyReq.setHeader('Origin', new URL(KERNEL_ORIGIN).protocol + '//' + host);
        }
      });
    },
  };
}

/** 拍平 src/entries/ 下的入口 HTML 文件名（见文件头说明） */
function flattenEntryHtml(): Plugin {
  const PREFIX = 'src/entries/';
  return {
    name: 'flatten-entry-html',
    // enforce post：排在 vite:build-html 的 generateBundle 之后，重命名才不会被覆盖
    enforce: 'post',
    generateBundle(_options, bundle) {
      for (const fileName of Object.keys(bundle)) {
        if (!fileName.startsWith(PREFIX)) continue;
        // 拍平到文件名本身：src/entries/qr/qr.html → qr.html（内核登记 entry = "app/qr.html"）
        const flat = fileName.slice(PREFIX.length).replace(/^.+\//, '');
        const item = bundle[fileName];
        if (!item) continue;
        item.fileName = flat;
        bundle[flat] = item;
        delete bundle[fileName];
      }
    },
  };
}

export default defineConfig({
  plugins: [svelte(), flattenEntryHtml()],
  server: {
    fs: {
      allow: ['..'],
    },
    proxy: {
      // SSE 两路必须排在 '/api' 之前（前缀匹配先到先得），拿到不缓冲、零超时的专用配置
      '/api/flows/stream': proxyToKernel(true),
      '/api/mcp/approval/stream': proxyToKernel(true),
      '/api': proxyToKernel(false),
      // Dev 页面（无壳自验）需要的其余内核资源：字体单一来源 + 图标 + 多语言词典
      '/fonts': proxyToKernel(false),
      '/web/icons': proxyToKernel(false),
      '/web/i18n': proxyToKernel(false),
      '/favicon.ico': proxyToKernel(false),
    },
  },
  build: {
    outDir: DIST_APP,
    // outDir 在工程根之外，必须显式确认清空；清理范围 = app/ 子目录，.gitkeep 在其上一级。
    emptyOutDir: true,
    rollupOptions: {
      input: {
        qr: fileURLToPath(new URL('./src/entries/qr/qr.html', import.meta.url)),
      },
    },
  },
} satisfies UserConfig);
