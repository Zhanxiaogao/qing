// 全协议会话详情渲染与历史回读契约 E2E（供云端沙箱/CI 回归执行）。
import { test, expect } from '@playwright/test';
import { gotoBooted, pageErrors } from '../helpers/uisrv';

test.describe('全协议会话详情显示', () => {
  test('TCP/UDP/未解密隧道不被连接已断开遮罩盖死，且 TCP 页签与 204/WS 提示正常', async ({ page }) => {
    const flows = [
      {
        id: 'e2e-tcp-1',
        method: 'CONNECT',
        scheme: 'tcp',
        host: 'tcp.example.test',
        path: '/',
        url: 'tcp://tcp.example.test:6379',
        protocol: 'TCP',
        statusCode: 0,
        tunnel: true,
        tcpChunkCount: 2,
        appProto: 'RESP',
        reqSize: 6,
        respSize: 7,
        reqBodySize: 6,
        respBodySize: 7,
        reqBodyBase64: 'UElORw0K',
        respBodyBase64: 'K1BPTkcNCg==',
      },
      {
        id: 'e2e-204-1',
        method: 'DELETE',
        scheme: 'http',
        host: 'api.example.test',
        path: '/item/1',
        url: 'http://api.example.test/item/1',
        protocol: 'HTTP/1.1',
        statusCode: 204,
      },
      {
        id: 'e2e-ws-1',
        method: 'GET',
        scheme: 'http',
        host: 'ws.example.test',
        path: '/chat',
        url: 'http://ws.example.test/chat',
        protocol: 'HTTP/1.1',
        statusCode: 101,
        isWebSocket: true,
      },
    ];

    // 仅拦截列表接口 /api/flows[?...]，避免误拦 EventSource 的 /api/flows/stream 导致 WebKit 抛 MIME pageerror
    await page.route(/\/api\/flows(?:\?.*)?$/, async (route) => {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(flows) });
    });
    await page.route(/\/api\/flow\/e2e-tcp-1(?:\?.*)?$/, async (route) => {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(flows[0]) });
    });
    await page.route('**/api/flow/e2e-tcp-1/tcp**', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          chunks: [
            { seq: 0, dir: 'up', size: 6, text: 'PING\r\n', timeMs: Date.now() },
            { seq: 1, dir: 'down', size: 7, text: '+PONG\r\n', timeMs: Date.now() },
          ],
          open: false,
          total: 2,
          dropped: 0,
          appProto: 'RESP',
        }),
      });
    });
    await page.route(/\/api\/flow\/e2e-204-1(?:\?.*)?$/, async (route) => {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(flows[1]) });
    });
    await page.route(/\/api\/flow\/e2e-ws-1(?:\?.*)?$/, async (route) => {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(flows[2]) });
    });

    await gotoBooted(page, '/');
    await expect(page.locator('#flowBody')).toContainText('tcp://tcp.example.test:6379');

    // 1. TCP 会话：主列表单击仅选中、双击展开详情；右侧遮罩应隐藏，TCP 页签可见并渲染分块数据
    await page.locator('#flowBody tr[data-id="e2e-tcp-1"]').getByText('tcp://tcp.example.test:6379').dblclick();
    await expect(page.locator('#respTabs')).toBeVisible();
    await expect(page.locator('#respOverlay')).toBeHidden();
    const tcpTab = page.locator('#respTabs [data-stab="tcp"]');
    await expect(tcpTab).toBeVisible();
    await tcpTab.click();
    await expect(page.locator('#tcpContent')).toContainText('+PONG');

    // 2. 204 会话：详情已展开时单击行即联动切换；响应体给出明确语义提示
    await page.locator('#flowBody tr[data-id="e2e-204-1"]').getByText('http://api.example.test/item/1').click();
    await expect(page.locator('#respStatus')).toHaveText('204');
    await page.locator('#respTabs [data-stab="body"]').click();
    await expect(page.locator('#respBody')).toContainText('204 No Content');

    // 3. WebSocket 会话：停在响应体页签时给出切换引导
    await page.locator('#flowBody tr[data-id="e2e-ws-1"]').getByText('http://ws.example.test/chat').click();
    await expect(page.locator('#respStatus')).toHaveText('101');
    await page.locator('#respTabs [data-stab="body"]').click();
    await expect(page.locator('#respBody')).toContainText('WebSocket');

    expect(pageErrors(page)).toEqual([]);
  });
});
