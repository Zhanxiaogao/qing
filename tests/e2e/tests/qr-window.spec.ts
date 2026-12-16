// ============================================================
// 新前端 spec · 二维码窗口 /qr 主体（工单 #30）。
//
// 对照表（旧版特征测试 → 新前端用例；工单验收「对照表」交付物，与
// e2e/tests/legacy/qr.spec.ts 的稳定编号 QR-01…QR-18 一一对应，无拆分/合并）：
//
//   旧编号   旧行为（legacy/qr.spec.ts）              新前端用例（本文件，除注明外）
//   QR-01   标题「二维码 — qing」                    「QR-01 …」
//   QR-02   无信号空舞台；空串信号才有空态文案        「QR-02 …」
//   QR-03   首次加载读 qing.qr.url（纯字符串）       「QR-03 …」
//   QR-04   已开窗时 storage 事件实时刷新            「QR-04 …」
//   QR-05   输入可编辑，maxlength=512                「QR-05 …」
//   QR-06   计数口径 = UTF-16 长度                   「QR-06 …」
//   QR-07   四档 L/M/Q/H，默认 M                     「QR-07 …」
//   QR-08   切档重渲染（= 页面同库同参计算）          「QR-08 …」
//   QR-09   级别不持久化（刷新回 M）                 「QR-09 …」
//   QR-10   复制成功 toast + 剪贴板读回              「QR-10 …」
//   QR-11   空输入复制 toast                         「QR-11 …」
//   QR-12   下载载荷（savefile）+ 无壳 toast         「QR-12 …」
//   QR-13   空输入下载不发 savefile                  「QR-13 …」
//   QR-14   超容量空态（>2331 字节 @ M）             「QR-14 …」
//   QR-15   512 汉字 + H 不溢出（旧 charCodeAt&0xff） 「QR-15 …」（新前端已修复为 UTF-8，有意差异之三：M 档正常、H 档超 1273 字节显超容量）
//   QR-16   无浮层时 Esc 无关窗路径                  「QR-16 …」
//   QR-17   QSEL 弹层开着时 Esc 只关弹层             「QR-17 …」（原语层行为另见 qsel.spec QSEL-04）
//   QR-18   全程交互零 pageerror                     「QR-18 …」
//
//   附加（旧前端没有的断言面，均为工单 #30 验收项）：
//   · 懒加载证明（qrcode-generator 分片不在首屏请求清单）→「LAZY …」
//   · 新旧输出逐模块一致（4 档 × 若干长度）→ tests/qr-parity.spec.ts
//   · 下拉开合动效（QMOTION 原语行为）→ tests/qsel.spec.ts
//   · 悬停提示替代原生 title（有意差异之二）→「TIP …」
//   · 下载成功 toast + 「打开文件夹」动作（假壳边界）→「QR-12b …」
//   · toast .show / 自动隐藏 / 动作按钮（#28 递延）→ tests/toast.spec.ts 追加节
//
// 实测口径与有意差异：
//   · 无 qing.qr.url 键时舞台为空，「没有可生成的内容」只在键为空串或输入被清空后出现；
//   · 有意差异之三（经产品拍板）：新前端启用 UTF-8 字节编码，中文与 emoji 扫码无损还原，
//     512 汉字 = 1536 字节（M 档正常渲染、H 档超 1273 字节上限显超容量空态）；
//   · SVG width = 模块数 × 6 + 4（margin 单位是像素）；
//   · Esc 不关窗；级别不持久化。
// 断言全部走 data-testid（spec #18「什么叫好测试」），引擎差异只许测试侧处理。
// ============================================================
import { test, expect, type Page } from '@playwright/test';
import { gotoBooted, pageErrors, skipIfNativeDialogs, waitToast } from '../helpers/uisrv';
import { moduleCountOf, pngSideOf } from '../helpers/qroracle';

const INPUT = '[data-testid="qr-input"]';
const COUNT = '[data-testid="qr-count"]';
const STAGE = '[data-testid="qr-stage"]';
const COPY = '[data-testid="qr-copy"]';
const DOWNLOAD = '[data-testid="qr-download"]';
const ECC = '[data-testid="qr-ecc"]';
const ECC_TEXT = 'https://example.com/qr-characterization';

/** 经公开信号面（localStorage['qing.qr.url']，纯字符串）预置 URL 后打开 /qr */
async function gotoQrWithSignal(page: Page, url: string): Promise<Error[]> {
  await page.context().addInitScript((v: string) => {
    localStorage.setItem('qing.qr.url', v);
  }, url);
  return gotoBooted(page, '/qr');
}

test.describe('二维码窗口主体（新前端）', () => {
  test('QR-01 标题「二维码 — qing」，窗口本体挂载', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    expect(await page.title(), 'QR-01: 窗口标题 = 「二维码 — qing」').toBe('二维码 — qing');
    await expect(page.locator('[data-testid="qr-root"]')).toBeAttached();
    await expect(page.locator(INPUT), '输入框就位').toBeAttached();
    await expect(page.locator(ECC)).toBeAttached();
  });

  test('QR-02 无信号：输入空、计数 0/512、舞台为空；空串信号才出现「没有可生成的内容」', async ({
    page,
  }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.locator(INPUT), 'QR-02: 无信号时输入为空').toHaveValue('');
    await expect(page.locator(COUNT), 'QR-02: 无信号计数 0/512').toHaveText('0/512');
    await expect(page.locator(STAGE), 'QR-02: 无信号时舞台为空（不画空态文案）').toHaveText('');
    // 信号键存在但值为空串（跨窗口传来空 URL）→ 读取后重画 → 空态文案出现
    await page.evaluate(() => localStorage.setItem('qing.qr.url', ''));
    const errs2 = await gotoBooted(page, '/qr');
    expect(errs2).toEqual([]);
    await expect(page.locator(COUNT), 'QR-02: 空串信号计数仍 0/512').toHaveText('0/512');
    await expect(
      page.locator(STAGE),
      'QR-02: 空串信号时舞台文案「没有可生成的内容」',
    ).toHaveText('没有可生成的内容');
  });

  test('QR-03 首次加载读取 localStorage["qing.qr.url"]（纯字符串，非 JSON），按信号渲染', async ({
    page,
  }) => {
    const url = 'https://example.com/from-signal';
    const errs = await gotoQrWithSignal(page, url);
    expect(errs).toEqual([]);
    await expect(page.locator(INPUT), 'QR-03: 输入 = 信号原文（纯字符串）').toHaveValue(url);
    await expect(page.locator(COUNT), 'QR-03: 计数 = 信号 UTF-16 长度/512').toHaveText(
      `${url.length}/512`,
    );
    await expect(
      page.locator(`${STAGE} svg`),
      'QR-03: 舞台按信号渲染出二维码 SVG',
    ).toBeVisible();
  });

  test('QR-05 输入可编辑，maxlength=512', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.locator(INPUT)).toHaveAttribute('maxlength', '512');
    // fill 走用户输入路径（受 maxlength 约束）：600 字符被钳到 512
    await page.locator(INPUT).fill('a'.repeat(600));
    const len = await page.evaluate(
      (sel) => (document.querySelector(sel) as HTMLTextAreaElement).value.length,
      INPUT,
    );
    expect(len, 'QR-05: 用户输入被 maxlength 钳到 512').toBe(512);
    await expect(page.locator(COUNT), 'QR-05: 计数 512/512').toHaveText('512/512');
    await expect(page.locator(`${STAGE} svg`), 'QR-05: 512 字符（M 档）可正常渲染').toBeVisible();
  });

  test('QR-06 计数口径 = 字符串 UTF-16 长度（中文每字 1、emoji 代理对 2），显示 N/512', async ({
    page,
  }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const text = '中文a😀';
    await page.locator(INPUT).fill(text);
    await expect(page.locator(COUNT), 'QR-06: 「中文a😀」计 5').toHaveText(`${text.length}/512`);
    expect(text.length, '前置自检：该用例文本 UTF-16 长度应为 5').toBe(5);
  });

  test('QR-14 内容超容量：舞台「内容过长，无法生成二维码」（计数可超 512）', async ({ page }) => {
    // 公开信号面造超容量内容：程序赋值不受 maxlength 钳制，2500 字节 > M 档 byte
    // 模式上限 2331 → qrcode() 抛错 → 空态文案。异常被页面自己 catch，无 pageerror。
    const long = 'a'.repeat(2500);
    const errs = await gotoQrWithSignal(page, long);
    expect(errs).toEqual([]);
    await expect(page.locator(INPUT), 'QR-14: 程序赋值不受 maxlength 钳制').toHaveValue(long);
    await expect(page.locator(COUNT), 'QR-14: 计数 2500/512（口径照旧）').toHaveText('2500/512');
    await expect(
      page.locator(STAGE),
      'QR-14: 超容量空态文案「内容过长，无法生成二维码」',
    ).toHaveText('内容过长，无法生成二维码');
    await expect(page.locator(`${STAGE} svg`), 'QR-14: 超容量不渲染二维码').toHaveCount(0);
  });

  /** 经 QSEL 界面切换容错级别（触发器 → 浮层 → 选项；与旧 selectEcc 同路径） */
  async function selectEcc(page: Page, label: 'Low' | 'Medium' | 'Quartile' | 'High'): Promise<void> {
    await page.locator('[data-testid="qsel-btn"]').click();
    await expect(page.locator('[data-testid="qsel-pop"]'), 'QSEL 浮层应打开').toBeVisible();
    await page.locator('[data-testid="qsel-item"]', { hasText: label }).click();
    await expect(page.locator('[data-testid="qsel-pop"]'), '提交后浮层应关闭').toBeHidden();
  }

  /** 舞台二维码的模块数：createSvgTag({cellSize:6, margin:2}) 的 width = 模块数×6 + 4 */
  async function stageModuleCount(page: Page): Promise<number> {
    const w = await page.evaluate(
      (sel) => {
        const svg = document.querySelector(`${sel} svg`);
        return svg ? parseInt(svg.getAttribute('width') || '', 10) : 0;
      },
      STAGE,
    );
    expect(w, '舞台应有渲染出的二维码 SVG').toBeGreaterThan(0);
    return (w - 4) / 6;
  }

  test('QR-07 容错级别 L/M/Q/H 四档（Low/Medium/Quartile/High），默认 M', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    // 原生 <select>（真源，QSEL 隐藏但留 DOM）承载选项与值
    const opts = await page.evaluate(
      (sel) =>
        Array.from((document.querySelector(sel) as HTMLSelectElement).options).map((o) => [
          o.value,
          o.text,
        ]),
      ECC,
    );
    expect(opts, 'QR-07: 四档及文案 L/Low M/Medium Q/Quartile H/High').toEqual([
      ['L', 'Low'],
      ['M', 'Medium'],
      ['Q', 'Quartile'],
      ['H', 'High'],
    ]);
    expect(
      await page.evaluate(
        (sel) => (document.querySelector(sel) as HTMLSelectElement).value,
        ECC,
      ),
      'QR-07: 默认 M',
    ).toBe('M');
    await expect(
      page.locator('[data-testid="qsel-btn"]'),
      'QR-07: 触发器标签显示 Medium',
    ).toHaveText('Medium');
  });

  test('QR-08 切换级别后按新级别重渲染，模块数 = oracle 同参计算', async ({ page }) => {
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    for (const [ecc, label] of [
      ['L', 'Low'],
      ['M', 'Medium'],
      ['Q', 'Quartile'],
      ['H', 'High'],
    ] as const) {
      await selectEcc(page, label);
      const expected = moduleCountOf(ECC_TEXT, ecc);
      const rendered = await stageModuleCount(page);
      expect(
        rendered,
        `QR-08: ${ecc} 档舞台模块数应等于 qrcode(0,'${ecc}') 的 getModuleCount()`,
      ).toBe(expected);
      await expect(
        page.locator('[data-testid="qsel-btn"]'),
        `QR-08: 触发器标签 = ${label}`,
      ).toHaveText(label);
    }
    expect(pageErrors(page), '切档重渲染不得产生未捕获异常').toEqual([]);
  });

  test('QR-09 容错级别不持久化：切 H 后重新加载回默认 M', async ({ page }) => {
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    await selectEcc(page, 'High');
    expect(
      await page.evaluate(
        (sel) => (document.querySelector(sel) as HTMLSelectElement).value,
        ECC,
      ),
      '前置：已切到 H',
    ).toBe('H');
    const errs2 = await gotoBooted(page, '/qr');
    expect(errs2).toEqual([]);
    expect(
      await page.evaluate(
        (sel) => (document.querySelector(sel) as HTMLSelectElement).value,
        ECC,
      ),
      'QR-09: 重新加载后回默认 M（级别不持久化）',
    ).toBe('M');
    await expect(page.locator('[data-testid="qsel-btn"]')).toHaveText('Medium');
  });

  test('QR-15 UTF-8 编码：512 汉字在 M 档按 1536 字节正常渲染，切 H 档超 1273 字节上限显超容量空态', async ({
    page,
  }) => {
    // 经产品拍板修复旧前端有损截断缺陷（有意差异之三）：新前端启用 UTF-8 字节编码，
    // 每个汉字占 3 字节，512 汉字 = 1536 字节：
    // - M 档 byte 容量上限 2331 字节 ⇒ 正常渲染，模块数 = UTF-8 oracle；
    // - H 档 byte 容量上限 1273 字节 ⇒ 超容量，显示「内容过长，无法生成二维码」。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const han512 = '汉'.repeat(512);
    await page.locator(INPUT).fill(han512);
    await expect(page.locator(COUNT), '前置：512/512').toHaveText('512/512');
    const expectedM = moduleCountOf(han512, 'M', 'utf8');
    const renderedM = await stageModuleCount(page);
    expect(renderedM, 'QR-15: M 档模块数 = UTF-8 oracle（1536 字节）').toBe(expectedM);
    expect(
      renderedM,
      'QR-15: UTF-8 编码模块数应大于旧截断编码（512 字节）',
    ).toBeGreaterThan(moduleCountOf(han512, 'M', 'legacy'));

    await selectEcc(page, 'High');
    await expect(
      page.locator(STAGE),
      'QR-15: 512 汉字（1536 字节）+ H 档（上限 1273 字节）触发超容量空态',
    ).toHaveText('内容过长，无法生成二维码');
    await expect(page.locator(`${STAGE} svg`), 'QR-15: 超容量不渲染二维码').toHaveCount(0);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-10 复制：toast「已复制」且剪贴板内容等于输入', async ({ page, browserName }) => {
    // 引擎差异（只许测试侧处理，与旧版特征测试同款）：chromium 无授权时 writeText
    // 被拒 → toast「复制失败」，所以 chromium 显式授权 clipboard-read/write 再断言读回；
    // WebKit 的 Playwright 不支持 grantPermissions/剪贴板读回 → 只断言 toast。
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    if (browserName === 'chromium') {
      await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    }
    await page.locator(COPY).click();
    expect(await waitToast(page, '已复制'), 'QR-10: 复制成功 toast「已复制」').toBe(true);
    if (browserName === 'chromium') {
      const back = await page.evaluate(() => navigator.clipboard.readText());
      expect(back, 'QR-10: 剪贴板内容 = 输入（chromium 授权后读回）').toBe(ECC_TEXT);
    }
    expect(pageErrors(page), '复制不得产生未捕获异常').toEqual([]);
  });

  test('QR-11 空输入复制 toast「没有可复制的内容」', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(COPY).click();
    expect(await waitToast(page, '没有可复制的内容'), 'QR-11: 空输入复制 toast').toBe(true);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-12 下载 PNG：POST /api/savefile（name=qing-qrcode.png，合法 PNG，边长 = (模块数 + 8) × 8，JSON 头）+ 无壳 toast「仅桌面版支持导出」', async ({
    page,
    request,
  }) => {
    await skipIfNativeDialogs(
      request,
      '直连 .app 时 /api/savefile 会拉起真实另存为对话框，无壳 501 回退路径仅 self 模式适用',
    );
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    // 无壳内核 /api/savefile 回 501 → qingDownload 走 'unsupported' → toast「仅桌面版支持导出」；
    // 但页面**先**发出 POST（载荷可从请求体拿到：JSON {name, dir, b64}）。
    const saveReqPromise = page.waitForRequest(
      (r) => r.url().includes('/api/savefile') && r.method() === 'POST',
    );
    await page.locator(DOWNLOAD).click();
    const req = await saveReqPromise;
    expect(
      req.headers()['content-type'],
      'QR-12: 写请求必须带 Content-Type: application/json（csrfGuard 硬契约）',
    ).toMatch(/^application\/json\b/);
    const body = req.postDataJSON() as { name: string; dir: string; b64: string };
    expect(body.name, 'QR-12: 导出文件名 qing-qrcode.png').toBe('qing-qrcode.png');
    // 解码 base64 载荷：合法 PNG（签名 + IHDR），边长 = (模块数 + 8) × 8 像素
    const png = Buffer.from(body.b64, 'base64');
    expect(
      png.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])),
      'QR-12: 载荷是 PNG 文件签名（\\x89PNG\\r\\n\\x1a\\n）',
    ).toBe(true);
    expect(png.subarray(12, 16).toString('ascii'), 'QR-12: 首块为 IHDR').toBe('IHDR');
    const width = png.readUInt32BE(16);
    const height = png.readUInt32BE(20);
    expect(width, 'QR-12: PNG 宽 = (模块数 + 8) × 8').toBe(pngSideOf(ECC_TEXT, 'M'));
    expect(height, 'QR-12: PNG 高 = (模块数 + 8) × 8').toBe(pngSideOf(ECC_TEXT, 'M'));
    expect(await waitToast(page, '仅桌面版支持导出'), 'QR-12: 无壳回 501 → toast').toBe(true);
    expect(pageErrors(page), '下载不得产生未捕获异常').toEqual([]);
  });

  test('QR-12b 保存成功（假壳边界）：toast「已保存到 …」带「打开文件夹」动作，点击发 POST /api/reveal 并记住目录', async ({
    page,
  }) => {
    // /api/savefile 是「桌面壳另存为对话框」的桥：真实壳进程启动时向内核注册实现，
    // 无壳内核恒 501。headless e2e 里桌面壳这一层由本路由替代（与假壳夹具同一边界
    // ——只替代壳能力，不 mock 内核逻辑；内核的参数校验/路由照常作用于请求本体）。
    const SAVED_PATH = 'C:\\Users\\t\\Downloads\\qing-qrcode.png';
    const SAVED_DIR = 'C:\\Users\\t\\Downloads';
    await page.route('**/api/health', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ status: 'ok', uncaptured: 0, nativeDialogs: true }),
      }),
    );
    await page.route('**/api/savefile', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, path: SAVED_PATH, dir: SAVED_DIR }),
      }),
    );
    const revealReqPromise = page.waitForRequest(
      (r) => r.url().includes('/api/reveal') && r.method() === 'POST',
    );
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    await page.locator(DOWNLOAD).click();
    expect(await waitToast(page, `已保存到 ${SAVED_PATH}`), 'QR-12b: 成功 toast 带完整路径').toBe(
      true,
    );
    const action = page.getByTestId('toast-action');
    await expect(action, 'QR-12b: toast 带动作按钮「打开文件夹」').toHaveText('打开文件夹');
    // 保存成功后记住目录（旧 qingSetSavedir：localStorage['qing.savedir']）
    expect(await page.evaluate(() => localStorage.getItem('qing.savedir'))).toBe(SAVED_DIR);
    await action.click();
    const reveal = await revealReqPromise;
    expect(reveal.postDataJSON(), 'QR-12b: 打开文件夹 → POST /api/reveal {path}').toEqual({
      path: SAVED_PATH,
    });
    expect(reveal.headers()['content-type'], 'QR-12b: reveal 也是 JSON 头写请求').toMatch(
      /^application\/json\b/,
    );
    // 无壳内核 /api/reveal 回 501 → 失败路径的 toast（真实内核行为）。直连 .app 时内核带
    // reveal hook，但该路径不存在：hook 在 open -R 之前就 stat 失败回 500 —— 两种内核都
    // 落到同一句失败提示，不打开 Finder。
    expect(await waitToast(page, '打开文件夹失败'), 'QR-12b: reveal 失败 toast').toBe(true);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-13 空输入下载 toast「没有可生成的内容」，且不发 /api/savefile', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    let saveHit = false;
    page.on('request', (r) => {
      if (r.url().includes('/api/savefile')) saveHit = true;
    });
    await page.locator(DOWNLOAD).click();
    expect(await waitToast(page, '没有可生成的内容'), 'QR-13: 空输入下载 toast').toBe(true);
    await page.waitForTimeout(400);
    expect(saveHit, 'QR-13: 空输入不得发出 /api/savefile').toBe(false);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-04 窗口已打开时改写信号键 → storage 事件实时刷新（输入、计数与码图一起变）', async ({
    page,
  }) => {
    // 同一 browser context 开第二页（同源）写键，触发真实 storage 事件——
    // 旧前端只监听 storage('qing.qr.url')，无轮询（实测钉）。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.locator(STAGE), '前置：无信号空舞台').toHaveText('');
    const p2 = await page.context().newPage();
    await gotoBooted(p2, '/qr');
    const url2 = 'https://example.com/changed-session-longer-signal';
    await p2.evaluate((v: string) => localStorage.setItem('qing.qr.url', v), url2);
    // 第一页经 storage 事件 → 输入、计数与二维码实时更新
    await expect(page.locator(INPUT), 'QR-04: storage 事件后输入更新为新信号').toHaveValue(url2);
    await expect(page.locator(COUNT), 'QR-04: 计数随之更新').toHaveText(`${url2.length}/512`);
    await expect(page.locator(`${STAGE} svg`), 'QR-04: 二维码按新信号重渲染').toBeVisible();
    const modules = await stageModuleCount(page);
    expect(modules, 'QR-04: 重渲染模块数 = oracle 对新信号的计算').toBe(
      moduleCountOf(url2, 'M'),
    );
    expect(pageErrors(page), 'storage 刷新不得产生未捕获异常').toEqual([]);
    await p2.close();
  });

  test('QR-16 无浮层时 Esc 无关窗路径（页面存活、界面不变、无 toast）', async ({ page }) => {
    // Esc 实测结论（#25，#30 对齐）：旧二维码窗口没有 Esc 关窗路径；Esc 在 /qr 上
    // 唯一生效处 = QSEL 弹层开着时关弹层（QR-17）与悬停提示开着时关提示。
    // 真机关窗只走标题栏 #ctbClose / 系统菜单，不经键盘。
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    await page.locator(`${STAGE} svg`).waitFor({ state: 'visible' });
    const before = await page.evaluate(
      ([stageSel, countSel, inputSel]) => ({
        stage: document.querySelector(stageSel)?.innerHTML ?? '',
        count: document.querySelector(countSel)?.textContent ?? '',
        value: (document.querySelector(inputSel) as HTMLTextAreaElement).value,
      }),
      [STAGE, COUNT, INPUT],
    );
    await page.keyboard.press('Escape');
    // 焦点在输入框内再按一次（用户打字时按 Esc 同样不应有任何效果）
    await page.locator(INPUT).focus();
    await page.keyboard.press('Escape');
    expect(page.isClosed(), 'QR-16: Esc 不关窗（页面存活）').toBe(false);
    expect(await page.title(), 'QR-16: 标题不变').toBe('二维码 — qing');
    const after = await page.evaluate(
      ([stageSel, countSel, inputSel]) => ({
        stage: document.querySelector(stageSel)?.innerHTML ?? '',
        count: document.querySelector(countSel)?.textContent ?? '',
        value: (document.querySelector(inputSel) as HTMLTextAreaElement).value,
      }),
      [STAGE, COUNT, INPUT],
    );
    expect(after, 'QR-16: Esc 后舞台/计数/输入全部不变').toEqual(before);
    expect(await waitToast(page, ''), 'QR-16: Esc 不出 toast').toBe(false);
    expect(pageErrors(page), 'Esc 不得产生未捕获异常').toEqual([]);
  });

  test('QR-17 QSEL 弹层开着时 Esc 只关弹层、不提交选值', async ({ page }) => {
    // 新前端同口径由原语实现（document 级捕获，qmenu.js Esc 路由同构）：
    // 只关浮层（不提交），页面存活；原语层行为另见 qsel.spec QSEL-04。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator('[data-testid="qsel-btn"]').click();
    await expect(page.locator('[data-testid="qsel-pop"]')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('[data-testid="qsel-pop"]'), 'QR-17: Esc 关闭 QSEL 浮层').toBeHidden();
    expect(
      await page.evaluate(
        (sel) => (document.querySelector(sel) as HTMLSelectElement).value,
        ECC,
      ),
      'QR-17: Esc 只关弹层不提交，级别仍 M',
    ).toBe('M');
    expect(page.isClosed(), 'QR-17: 页面存活').toBe(false);
    expect(pageErrors(page)).toEqual([]);
  });

  test('TIP-01 图标按钮提示走共享悬停提示（有意差异之二），不落原生 title', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    // 铁律：不用 title 承载提示（#27 lint 同源）
    expect(await page.locator(COPY).getAttribute('title'), '复制钮无原生 title').toBeNull();
    expect(await page.locator(DOWNLOAD).getAttribute('title'), '下载钮无原生 title').toBeNull();
    // 悬停复制钮 300ms 延迟后出现共享提示（#rcTip 单例，data-testid=hover-tip）
    await page.locator(COPY).hover();
    await expect(page.getByTestId('hover-tip'), '复制钮提示').toHaveText('复制', { timeout: 2_000 });
    // 指针移到下载钮 → 提示替换
    await page.locator(DOWNLOAD).hover();
    await expect(page.getByTestId('hover-tip'), '下载钮提示').toHaveText('保存二维码', {
      timeout: 2_000,
    });
    // Esc 只关提示
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('hover-tip')).toBeHidden();
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-18 全程交互（加载/输入/切档/复制/下载/信号刷新/Esc）无未捕获异常', async ({
    page,
    browserName,
    request,
  }) => {
    // 全程含一次真实下载（POST /api/savefile 不路由），同 QR-12：内核带原生对话框 hook 时跳过
    await skipIfNativeDialogs(
      request,
      '全程交互含真实下载（/api/savefile 不路由），直连 .app 会拉起真实另存为对话框',
    );
    // 穿一遍全部交互面后统一断言零 pageerror（各用例另有各自断言）。
    if (browserName === 'chromium') {
      await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    }
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    await page.locator(INPUT).fill('https://example.com/tour');
    await selectEcc(page, 'Quartile');
    await expect(page.locator(`${STAGE} svg`)).toBeVisible();
    await page.locator(COPY).click();
    expect(await waitToast(page, '已复制'), '复制 toast').toBe(true);
    const saveReqPromise = page.waitForRequest(
      (r) => r.url().includes('/api/savefile') && r.method() === 'POST',
    );
    await page.locator(DOWNLOAD).click();
    (await saveReqPromise).postDataJSON();
    expect(await waitToast(page, '仅桌面版支持导出'), '下载 toast').toBe(true);
    // 同 context 第二页改信号 → storage 刷新
    const p2 = await page.context().newPage();
    await gotoBooted(p2, '/qr');
    await p2.evaluate(() => localStorage.setItem('qing.qr.url', 'https://example.com/tour-2'));
    await expect(page.locator(INPUT)).toHaveValue('https://example.com/tour-2');
    await p2.close();
    // Esc 两次（浮层关着）
    await page.keyboard.press('Escape');
    await page.locator(STAGE).click();
    await page.keyboard.press('Escape');
    expect(pageErrors(page), 'QR-18: 全程无未捕获异常').toEqual([]);
    expect(await page.title()).toBe('二维码 — qing');
  });

  test('LAZY-01 输入为空时，二维码库分片不在首屏请求清单里；输入内容后才加载', async ({ page }) => {
    // 首屏集合 = 入口 HTML（脚本/预载/样式）引用的 /assets/*；观察到的分片请求 ⊆ 集合
    // ⇒ 懒加载成立（空内容不拉 qrcode-generator）。正例：输入内容后出现集合之外的分片。
    const seen: string[] = [];
    page.on('request', (r) => {
      const u = new URL(r.url());
      if (u.pathname.startsWith('/assets/')) seen.push(u.pathname);
    });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const html = await page.content();
    const firstScreen = [...html.matchAll(/\/assets\/[A-Za-z0-9._-]+/g)].map(
      (m) => m[0],
    );
    expect(firstScreen.length, '入口 HTML 至少引用一个资源').toBeGreaterThan(0);
    const outside = seen.filter((p) => !firstScreen.includes(p));
    expect(outside, '空内容首屏不得请求任何首屏集合之外的分片（qrcode-generator 懒加载）').toEqual(
      [],
    );
    // 正例：输入内容 → 二维码库分片按需加载
    await page.locator(INPUT).fill('https://example.com/lazy');
    await expect(page.locator(`${STAGE} svg`)).toBeVisible();
    const outsideAfter = seen.filter((p) => !firstScreen.includes(p));
    expect(outsideAfter.length, '输入内容后懒加载分片出现（且仅此一处进入）').toBeGreaterThan(0);
    expect(pageErrors(page)).toEqual([]);
  });
});
