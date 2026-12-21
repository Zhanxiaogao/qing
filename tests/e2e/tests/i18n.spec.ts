import { expect, test } from '@playwright/test';
import { legacyApiBase, newUiApiBase } from '../helpers/uisrv';

test.describe('多语言（i18n）端到端回归', () => {
  let originalNewMode = 'system';
  let originalLegacyMode = 'system';

  test.beforeAll(async ({ request }) => {
    const newRes = await request.get(`${newUiApiBase()}/api/locale`);
    expect(newRes.ok()).toBeTruthy();
    const newBody = (await newRes.json()) as { mode?: string };
    if (newBody.mode) originalNewMode = newBody.mode;

    if (legacyApiBase() !== newUiApiBase()) {
      const legRes = await request.get(`${legacyApiBase()}/api/locale`);
      expect(legRes.ok()).toBeTruthy();
      const legBody = (await legRes.json()) as { mode?: string };
      if (legBody.mode) originalLegacyMode = legBody.mode;
    } else {
      originalLegacyMode = originalNewMode;
    }
  });

  test.afterAll(async ({ request }) => {
    await request.post(`${newUiApiBase()}/api/locale`, {
      data: { mode: originalNewMode },
    });
    if (legacyApiBase() !== newUiApiBase()) {
      await request.post(`${legacyApiBase()}/api/locale`, {
        data: { mode: originalLegacyMode },
      });
    }
  });

  test('GET/POST /api/locale 契约与非法值多语种双轨错误', async ({ request }) => {
    const base = legacyApiBase();
    const setEn = await request.post(`${base}/api/locale`, { data: { mode: 'en' } });
    expect(setEn.ok()).toBeTruthy();
    const enData = (await setEn.json()) as { mode: string; locale: string; supported: string[] };
    expect(enData.mode).toBe('en');
    expect(enData.locale).toBe('en');
    expect(enData.supported).toContain('zh-CN');

    const badEn = await request.post(`${base}/api/locale`, {
      data: { mode: 'xx-YY' },
      headers: { 'Accept-Language': 'en' },
    });
    expect(badEn.status()).toBe(400);
    const badEnBody = (await badEn.json()) as { code: string; error: string };
    expect(badEnBody.code).toBe('INVALID_LOCALE');
    expect(badEnBody.error).toContain('Unsupported locale');

    // 显式 mode='en' 优先于 Accept-Language；切回 system 后再验证 Accept-Language 协商
    const setSys = await request.post(`${base}/api/locale`, { data: { mode: 'system' } });
    expect(setSys.ok()).toBeTruthy();

    const badJa = await request.post(`${base}/api/locale`, {
      data: { mode: 'xx-YY' },
      headers: { 'Accept-Language': 'ja' },
    });
    expect(badJa.status()).toBe(400);
    const badJaBody = (await badJa.json()) as { code: string; error: string };
    expect(badJaBody.code).toBe('INVALID_LOCALE');
    expect(badJaBody.error).toContain('サポートされていない言語モード');
  });

  test('旧设置页切换语言后原地更新 DOM 且同步到新前端 /qr', async ({ browser, request }) => {
    // 跨窗口同步依赖同源 storage 事件：旧设置页 /settings 与新前端 /qr 必须同打新前端内核
    const base = newUiApiBase();
    await request.post(`${base}/api/locale`, { data: { mode: 'zh-CN' } });
    const ctx = await browser.newContext({ locale: 'zh-CN' });
    try {
      const settingsPage = await ctx.newPage();
      const qrPage = await ctx.newPage();
      const errs: string[] = [];
      settingsPage.on('pageerror', (e) => errs.push(e.message));
      qrPage.on('pageerror', (e) => errs.push(e.message));

      await settingsPage.goto(`${base}/settings`, { waitUntil: 'load' });
      await settingsPage.waitForFunction(() => !document.body.classList.contains('booting'), undefined, {
        timeout: 20_000,
      });
      await qrPage.goto(`${base}/qr`, { waitUntil: 'load' });
      await qrPage.waitForFunction(() => !document.body.classList.contains('booting'), undefined, {
        timeout: 20_000,
      });

      await settingsPage.locator('#setLocale').selectOption('en', { force: true });
      await expect(settingsPage.locator('html')).toHaveAttribute('lang', 'en');
      await expect(qrPage.locator('html')).toHaveAttribute('lang', 'en');

      await settingsPage.locator('#setLocale').selectOption('ja', { force: true });
      await expect(settingsPage.locator('html')).toHaveAttribute('lang', 'ja');
      await expect(qrPage.locator('html')).toHaveAttribute('lang', 'ja');

      expect(errs).toEqual([]);
    } finally {
      await request.post(`${base}/api/locale`, { data: { mode: originalNewMode } });
      await ctx.close();
    }
  });

  test('en-XA 伪本地化冒烟无异常', async ({ page }) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push(e.message));
    await page.route('**/api/locale', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          ok: true,
          mode: 'en-XA',
          locale: 'en-XA',
          supported: ['zh-CN', 'zh-TW', 'en', 'ja', 'ko'],
        }),
      });
    });
    await page.addInitScript(() => {
      try {
        localStorage.setItem('qing.locale', 'en-XA');
        localStorage.setItem('qing.locale.effective', 'en-XA');
      } catch {
        /* ignore */
      }
    });
    await page.goto(`${legacyApiBase()}/`, { waitUntil: 'load' });
    await expect(page.locator('html')).toHaveAttribute('lang', 'en-XA');
    const bodyText = await page.locator('body').innerText();
    expect(bodyText).toContain('[');
    expect(errs).toEqual([]);
  });

  test('/cert 手机证书引导页多语种响应且无占位符残留', async ({ request }) => {
    const base = legacyApiBase();
    const enRes = await request.get(`${base}/cert`, { headers: { 'Accept-Language': 'en' } });
    expect(enRes.ok()).toBeTruthy();
    const enHtml = await enRes.text();
    expect(enHtml).toContain('lang="en"');
    expect(enHtml).toContain('Certificate Setup');
    expect(enHtml).not.toContain('__I18N_');

    const jaRes = await request.get(`${base}/cert?lang=ja`);
    expect(jaRes.ok()).toBeTruthy();
    const jaHtml = await jaRes.text();
    expect(jaHtml).toContain('lang="ja"');
    expect(jaHtml).toContain('ルート証明書インストール');
    expect(jaHtml).not.toContain('__I18N_');
  });
});
