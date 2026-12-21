// gRPC 调试窗 (/grpc)、Protobuf 工具窗 (/protobuf) 与主窗历史 gRPC 解码契约 E2E（供云端沙箱/CI 回归执行）。
import { test, expect } from '@playwright/test';
import { gotoBooted, pageErrors } from '../helpers/uisrv';

test.describe('gRPC 与 Protobuf 历史及编解码契约', () => {
  test('/grpc 历史摘要列表、按需详情回填不串状态、DELETE 携带 Content-Type', async ({ page }) => {
    const deleteHeaders: string[] = [];
    let historyItems = [
      {
        id: 'gh-1',
        timestamp: Date.now(),
        target: 'hist.example.test:443',
        fullPath: '/demo.Svc/NoAuthCall',
        callType: 'unary',
        protocol: 'grpc',
        payloadMode: 'json',
        payloadSize: 18,
        status: 'completed',
        elapsedMs: 12,
        msgCount: 2,
      },
      {
        id: 'gh-2',
        timestamp: Date.now() - 1000,
        target: 'err.example.test:443',
        fullPath: '/demo.Svc/ErrCall',
        callType: 'unary',
        protocol: 'grpc',
        payloadMode: 'json',
        payloadSize: 12,
        status: 'error',
        elapsedMs: 30,
        msgCount: 0,
      },
    ];

    await page.route('**/api/health**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: '{}' }));
    await page.route('**/api/proto/tree**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, tree: { services: [], messages: [] } }) }));
    await page.route('**/api/proto/config**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ config: { importPaths: [], sources: [], inline: [], descriptors: [] } }) }));
    await page.route('**/api/proto/reflection**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, items: [] }) }));
    await page.route('**/api/grpc/presets**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, items: [] }) }));
    await page.route('**/api/rest/environments**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ activatedId: '', environments: [] }) }));

    await page.route(/\/api\/grpc\/history(?:\?.*)?$/, async (route) => {
      const req = route.request();
      const url = new URL(req.url());
      if (req.method() === 'DELETE') {
        deleteHeaders.push(req.headers()['content-type'] || '');
        const id = url.searchParams.get('id') || '';
        historyItems = id === '*' ? [] : historyItems.filter((x) => x.id !== id);
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, items: historyItems }) });
        return;
      }
      const id = url.searchParams.get('id');
      if (id === 'gh-1') {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            ok: true,
            item: {
              ...historyItems[0],
              payload: '{"hello":"world"}',
              transport: { target: 'hist.example.test:443', protocol: 'grpc' },
            },
          }),
        });
        return;
      }
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, items: historyItems }) });
    });

    await gotoBooted(page, '/grpc');
    await page.locator('[data-gs-tab="history"]').click();
    await expect(page.locator('#gSideList')).toContainText('/demo.Svc/NoAuthCall');
    // 缺失 grpcStatus 时不得渲染为空白徽标，应回退展示 status
    await expect(page.locator('[data-gh-id="gh-1"] .gp-badge')).toContainText('completed');
    await expect(page.locator('[data-gh-id="gh-2"] .gp-badge')).toContainText('error');

    await page.locator('[data-gh-id="gh-1"]').click();
    await expect(page.locator('#gTargetIn')).toHaveValue('hist.example.test:443');
    await expect(page.locator('#gMethodIn')).toHaveValue('/demo.Svc/NoAuthCall');

    await page.locator('[data-gh-del="gh-2"]').click({ force: true });
    await expect(page.locator('[data-gh-id="gh-2"]')).toHaveCount(0);
    expect(deleteHeaders.some((h) => h.includes('application/json'))).toBe(true);

    expect(pageErrors(page)).toEqual([]);
  });

  test('/protobuf 编解码实验室单帧报错不被吞掉且弹窗关闭后 LAYER 解锁', async ({ page }) => {
    await page.route('**/api/health**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: '{}' }));
    await page.route('**/api/proto/config**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ config: { importPaths: [], sources: [], inline: [], descriptors: [], rules: [] }, status: { fileCount: 0, messages: [], methods: [], errors: [] } }) }));
    await page.route('**/api/proto/tree**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, tree: { services: [], messages: [] }, status: { fileCount: 0, messages: [], methods: [] } }) }));
    await page.route('**/api/proto/reflection**', (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, items: [] }) }));
    await page.route('**/api/proto/decode**', (r) => r.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        ok: true,
        isGrpc: true,
        matchedBy: 'explicit',
        frames: [{ index: 0, rawSize: 4, decodedSize: 4, wire: { '1': 'ok' }, error: 'schema mismatch' }],
      }),
    }));

    await gotoBooted(page, '/protobuf');
    await page.locator('[data-pb-nav="rules"]').click();
    await page.locator('#pbAddRuleBtn').click();
    await expect(page.locator('#pbRuleDlg')).toBeVisible();
    await page.locator('#prCancel').click();
    await expect(page.locator('#pbRuleDlg')).toHaveCount(0);

    await page.locator('[data-pb-nav="lab"]').click();
    await page.locator('#pbLabRunBtn').click();
    await expect(page.locator('#protoPage')).toContainText('schema mismatch');

    expect(pageErrors(page)).toEqual([]);
  });
});
