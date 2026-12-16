// 二维码窗口业务域（工单 #30）。旧的搬运口径：
// - 跨窗口信号（工单 #29 Phase 0 封装，#30 直接复用）：qing.qr.url——主窗口写 →
//   /qr 窗口读的 URL 信号（纯字符串，非 JSON）。旧前端写方 flow_context.js
//   openFlowQR（localStorage.setItem），读方 rules_gateway_qr.js qrLoadFromSignal +
//   storage 监听——键名与语义原样保留，不改写。
//   其余 qing.* 键随各自窗口迁移时照此模式封装：defineSignal(<键名>, <codec>)，
//   纯字符串用 stringCodec()，JSON 结构用 jsonCodec(<fallback>)。
// - 容错级别四档与文案（rules_gateway_qr.js QR_ECC_LABEL 同口径），默认 M、不持久化。
// - 二维码生成：qrcode-generator@1.4.4（与旧页打包副本 core/internal/uisrv/qrcode.min.js
//   同版本，jsDelivr `qrcode-generator@1.4.4`），同一算法同一参数：自动版本号
//   qrcode(0, ecc)；SVG cellSize 6 / margin 2（旧 qrPaint）；PNG cs=8、margin=4
//   （见 saveQrPng）。仅二维码窗口使用，只经动态 import() 懒加载（spec #18
//   「技术栈」；输入为空时该分片不在首屏请求清单）。
// - 编码口径：启用 UTF-8 字节编码（替代库默认按 charCodeAt & 0xff 截断）——
//   ASCII 与旧页面输出逐模块一致；中文、emoji 等非 Latin-1 内容扫码可无损还原
//   （经产品确认修复旧前端既有截断缺陷，作为新旧前端有意差异之三）。
import { defineSignal, stringCodec } from '../lib/xwin';

export const qrUrlSignal = defineSignal<string | null>('qing.qr.url', stringCodec());

/** 容错级别（旧 QR_ECC_LABEL：值 L/M/Q/H，option 文案 Low/Medium/Quartile/High） */
export type QrEcc = 'L' | 'M' | 'Q' | 'H';

export const QR_ECC_OPTIONS: { value: QrEcc; text: string }[] = [
  { value: 'L', text: 'Low' },
  { value: 'M', text: 'Medium' },
  { value: 'Q', text: 'Quartile' },
  { value: 'H', text: 'High' },
];

export const QR_MAX_LEN = 512;

type QrLib = typeof import('qrcode-generator');

const utf8Encoder = new TextEncoder();
let lib: QrLib | null = null;
async function loadLib(): Promise<QrLib> {
  if (!lib) {
    const mod = (await import('qrcode-generator')).default;
    // 启用 UTF-8 字节编码（标准 WHATWG TextEncoder，无 BOM，安全处理中文与 4 字节 emoji）
    mod.stringToBytes = (s: string) => Array.from(utf8Encoder.encode(s));
    lib = mod;
  }
  return lib;
}

export interface QrPaint {
  /** SVG 标记（cellSize 6 / margin 2，旧 qrPaint 同参数），直接进舞台 */
  svg: string;
  /** 模块数（n = (svg 宽 - 4) / 6 同口径） */
  modules: number;
}

/**
 * 生成二维码 SVG（自动版本号 + byte 模式，与旧页逐模块一致）。
 * 内容超出该级别容量时库会抛错——调用方据此画「内容过长，无法生成二维码」。
 */
export async function renderQrSvg(content: string, ecc: QrEcc): Promise<QrPaint> {
  const qrcode = await loadLib();
  const qr = qrcode(0, ecc);
  qr.addData(content);
  qr.make();
  return { svg: qr.createSvgTag({ cellSize: 6, margin: 2 }), modules: qr.getModuleCount() };
}

/**
 * 生成 PNG Blob（旧 qrSavePNG 同参：canvas cs=8、margin=4、白底 #fff 黑模块 #000，
 * 边长 = (模块数 + 8) × 8 px；「SVG 直接下载在部分环境打不开」才走 canvas）。
 * 内容超容量抛错；toBlob 失败 reject（调用方提示「导出失败」）。
 */
export async function qrPngBlob(content: string, ecc: QrEcc): Promise<Blob> {
  const qrcode = await loadLib();
  const qr = qrcode(0, ecc);
  qr.addData(content);
  qr.make();
  const n = qr.getModuleCount();
  const cs = 8;
  const m = 4;
  const px = (n + m * 2) * cs;
  const cv = document.createElement('canvas');
  cv.width = cv.height = px;
  const g = cv.getContext('2d');
  if (!g) throw new Error('canvas 2d context unavailable');
  g.fillStyle = '#fff';
  g.fillRect(0, 0, px, px);
  g.fillStyle = '#000';
  for (let r = 0; r < n; r++) {
    for (let c = 0; c < n; c++) {
      if (qr.isDark(r, c)) g.fillRect((c + m) * cs, (r + m) * cs, cs, cs);
    }
  }
  return new Promise<Blob>((resolve, reject) => {
    cv.toBlob(
      (b) => {
        if (b) resolve(b);
        else reject(new Error('toBlob returned null'));
      },
      'image/png',
    );
  });
}
