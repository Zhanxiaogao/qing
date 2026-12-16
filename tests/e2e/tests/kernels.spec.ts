// 双内核底座冒烟（#23）：self 模式自举两个无壳内核——
//   · 「新前端内核」QING_NEW_UI=all：其余用例默认打它（迁移期开关自 #21 生效，此前两者都服务旧前端，属预期）；
//   · 「旧前端内核」QING_NEW_UI=0：旧版特征测试（tests/legacy/）默认打它。
// 各自随机端口 + 独立临时沙箱（配置/CA 证书）+ 独立日志，互不串扰；teardown 全部清理。
// 本 spec 只走公开 API 与状态文件，不依赖引擎差异（两个引擎下各跑一遍，顺带验证引擎串行共享同一对内核）。
import * as fs from 'node:fs';
import { test, expect } from '@playwright/test';
import { readState } from '../helpers/server-state';
import { legacyApiBase, newUiApiBase, kernelMode } from '../helpers/kernels';

test.describe('双内核底座（self 模式）', () => {
  test('两个内核实例就绪：/api/health 均 ok', async ({ request }) => {
    test.skip(kernelMode() !== 'self', 'external 模式只有单个外部实例，不自举内核');
    for (const [name, base] of [
      ['新前端内核', newUiApiBase()],
      ['旧前端内核', legacyApiBase()],
    ] as const) {
      const res = await request.get(base + '/api/health');
      expect(res.ok(), `${name} health → ${res.status()}`).toBeTruthy();
      expect(((await res.json()) as { status?: string }).status, `${name} status`).toBe('ok');
    }
  });

  test('互不串扰：入口、沙箱、进程两两独立', () => {
    test.skip(kernelMode() !== 'self', 'external 模式只有单个外部实例，不自举内核');
    const st = readState();
    expect(st?.mode).toBe('self');
    expect(st?.newFrontend, '状态文件应记录新前端内核').toBeTruthy();
    expect(st?.oldFrontend, '状态文件应记录旧前端内核').toBeTruthy();
    const n = st!.newFrontend!;
    const o = st!.oldFrontend!;
    expect(n.apiBase, '两内核 API 端口应不同').not.toBe(o.apiBase);
    expect(n.proxyBase, '新前端内核代理地址应记录').toBeTruthy();
    expect(o.proxyBase, '旧前端内核代理地址应记录').toBeTruthy();
    expect(n.proxyBase, '两内核代理端口应不同').not.toBe(o.proxyBase);
    expect(n.sandbox, '配置/证书沙箱应独立').not.toBe(o.sandbox);
    for (const [name, k] of [
      ['新前端内核', n],
      ['旧前端内核', o],
    ] as const) {
      expect(fs.existsSync(k.sandbox!), `${name} 沙箱目录应存在`).toBe(true);
      let alive = true;
      try {
        process.kill(k.pid!, 0);
      } catch {
        alive = false;
      }
      expect(alive, `${name} 进程（pid=${k.pid}）应存活`).toBe(true);
    }
  });
});
