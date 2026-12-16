// 二维码 oracle（工单 #30；后经产品拍板升级为 UTF-8 编码）：e2e 侧装同一版本的
// qrcode-generator（1.4.4，与旧页面打包副本同版本），在 Node 里对同一内容/级别算
// 「应有输出」，供新前端 spec 与新旧 parity 对比——不重实现算法，也不在页面上另挂
// 全局库（旧页面的 window.qrcode 是脚本标签副作用，新页面保持懒加载、无全局）。
//
// 编码口径：默认 'utf8'（TextEncoder，对应新前端已修复的 UTF-8 字节编码）；传 'legacy'
// 使用库默认 charCodeAt & 0xff 截断（对应冻结不改的旧前端）。
import qrcode from 'qrcode-generator';

export type QrEcc = 'L' | 'M' | 'Q' | 'H';
export type QrEncoding = 'utf8' | 'legacy';

const utf8Encoder = new TextEncoder();
const legacyBytes = qrcode.stringToBytesFuncs['default'];
const utf8Bytes = (s: string): number[] => Array.from(utf8Encoder.encode(s));

function makeQr(text: string, ecc: QrEcc, encoding: QrEncoding = 'utf8') {
  qrcode.stringToBytes = encoding === 'utf8' ? utf8Bytes : legacyBytes;
  const qr = qrcode(0, ecc);
  qr.addData(text);
  qr.make();
  return qr;
}

/** 同参计算：自动版本号 + byte 模式（addData 默认），返回模块数 */
export function moduleCountOf(text: string, ecc: QrEcc, encoding: QrEncoding = 'utf8'): number {
  return makeQr(text, ecc, encoding).getModuleCount();
}

/** SVG width = 模块数 × cellSize + margin × 2（margin 单位是像素，#25 实测口径） */
export function svgWidthOf(
  text: string,
  ecc: QrEcc,
  cellSize = 6,
  margin = 2,
  encoding: QrEncoding = 'utf8',
): number {
  return moduleCountOf(text, ecc, encoding) * cellSize + margin * 2;
}

/** PNG 边长 = (模块数 + margin×2) × cellSize（旧 qrSavePNG：cs=8、m=4） */
export function pngSideOf(
  text: string,
  ecc: QrEcc,
  cs = 8,
  m = 4,
  encoding: QrEncoding = 'utf8',
): number {
  return (moduleCountOf(text, ecc, encoding) + m * 2) * cs;
}

/** 模块矩阵（逐行布尔），供新旧 parity 对比 */
export function moduleMatrix(text: string, ecc: QrEcc, encoding: QrEncoding = 'utf8'): boolean[][] {
  const qr = makeQr(text, ecc, encoding);
  const n = qr.getModuleCount();
  const out: boolean[][] = [];
  for (let r = 0; r < n; r++) {
    const row: boolean[] = [];
    for (let c = 0; c < n; c++) row.push(qr.isDark(r, c));
    out.push(row);
  }
  return out;
}

/** 与页面同参的 SVG 生成（cellSize 6 / margin 2） */
export function createSvgOf(text: string, ecc: QrEcc, encoding: QrEncoding = 'utf8'): string {
  return makeQr(text, ecc, encoding).createSvgTag({ cellSize: 6, margin: 2 });
}

export { qrcode };
