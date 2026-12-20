// ============================================================
// 统一的复制出口（工单 #30；旧前端 flow_context.js copyText 同签名同语义）：
// 空 → toast「没有可复制的内容」；成功 → toast(okMsg || '已复制')；失败 → toast「复制失败」。
// 首个使用方 = 二维码窗口的复制按钮；其余窗口迁移时复用。
// ============================================================
import { t as tr } from '../i18n.svelte';
import { toast } from './toast';

export function copyText(text: string, okMsg?: string): void {
  const txt = String(text == null ? '' : text);
  if (!txt) {
    toast(tr('common.nothing_to_copy'));
    return;
  }
  if (!navigator.clipboard?.writeText) {
    toast(tr('common.copy_failed'));
    return;
  }
  navigator.clipboard.writeText(txt).then(
    () => toast(okMsg || tr('common.copied')),
    () => toast(tr('common.copy_failed')),
  );
}
