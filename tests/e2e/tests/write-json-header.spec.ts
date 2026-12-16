// 新前端页面发出的写请求全部带 JSON 头（工单 #26 请求封装层契约）。
// 内核 csrfGuard：非 GET/HEAD/OPTIONS 缺 Content-Type: application/json 一律 415——
// 包括没有 body 的写请求（浏览器不会自动带头）。fetch 只允许出现在请求封装层
// （frontend/src/lib/api/http.ts），所以「监听页面发出的全部写请求逐个验头」
// 就是对封装层契约的端到端验证。/qr 入口本阶段的写请求 = boot-mark 上报（POST，带 body）。
import { test, expect } from '@playwright/test';
import { gotoBooted } from '../helpers/uisrv';

interface CapturedWrite {
  method: string;
  url: string;
  contentType: string | null;
  hasBody: boolean;
}

test.describe('写请求统一 JSON 头（新前端）', () => {
  test('/qr 发出的每个非 GET/HEAD/OPTIONS 请求都带 Content-Type: application/json', async ({ page }) => {
    const writes: CapturedWrite[] = [];
    page.on('request', (req) => {
      const m = req.method().toUpperCase();
      if (m === 'GET' || m === 'HEAD' || m === 'OPTIONS') return;
      writes.push({
        method: m,
        url: req.url(),
        // headers() 返回全小写键（headerValue() 按原名匹配，取不到小写形式）
        contentType: req.headers()['content-type'] ?? null,
        hasBody: (req.postDataBuffer()?.length ?? 0) > 0,
      });
    });
    await gotoBooted(page, '/qr');
    // 启动完成 ⇒ 首帧已画 ⇒ boot-mark（本阶段唯一写请求）必然已发出
    await expect(page.locator('[data-testid="qr-root"]')).toBeAttached();
    expect(writes.length, '至少应捕获到 boot-mark 一个写请求').toBeGreaterThanOrEqual(1);
    for (const w of writes) {
      expect(
        w.contentType,
        `${w.method} ${w.url} 必须带 Content-Type: application/json（缺头内核回 415）`,
      ).toMatch(/^application\/json\b/);
    }
  });
});
