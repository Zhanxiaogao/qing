// ============================================================
// 统一的复制出口（工单 #30；旧前端 flow_context.js copyText 同签名同语义）：
// 空 → toast「没有可复制的内容」；成功 → toast(okMsg || '已复制')；失败 → toast「复制失败」。
// 首个使用方 = 二维码窗口的复制按钮；其余窗口迁移时复用。
// ============================================================
import { toast } from './toast';

export function copyText(text: string, okMsg?: string): void {
  const t = String(text == null ? '' : text);
  if (!t) {
    toast('没有可复制的内容');
    return;
  }
  if (!navigator.clipboard?.writeText) {
    toast('复制失败');
    return;
  }
  navigator.clipboard.writeText(t).then(
    () => toast(okMsg || '已复制'),
    () => toast('复制失败'),
  );
}
