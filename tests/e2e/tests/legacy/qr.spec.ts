// 旧版特征测试 · 二维码窗口 /qr（工单 #25，P0-07）。
//
// 只读断言：绑定旧前端**现有**选择器（#qwInput / #qwCount / #qwEcc / #qwCopy / #qwDown /
// #qwStage / #toast / #qselPop），不改旧前端任何文件，不加 data-testid。跑在旧前端内核
// （tests/legacy/ 目录默认 QING_NEW_UI=0 实例）；external 模式每条用例 skipIfExternal()。
//
// 每条断言带稳定编号 QR-01…QR-18（标题与/注释），供工单 #30 新前端 spec 逐条映射：
//   QR-01 标题「二维码 — qing」
//   QR-02 无信号空态：输入空、计数 0/512、舞台为空（实测：无信号不画「没有可生成的内容」，
//         键存在但为空串才画；工单走查与实测不符处，按实测钉）
//   QR-03 首次加载读取 localStorage['qing.qr.url']（纯字符串，非 JSON）
//   QR-04 窗口已打开时改写该键 → storage 事件实时刷新
//   QR-05 输入可编辑，maxlength=512
//   QR-06 计数口径 = 字符串 UTF-16 长度，显示 N/512
//   QR-07 容错级别 L/M/Q/H 四档（Low/Medium/Quartile/High），默认 M
//   QR-08 切换级别后按新级别重渲染（模块数与页面内同一库比对）
//   QR-09 级别不持久化：刷新后回 M
//   QR-10 复制成功 toast「已复制」且剪贴板内容等于输入
//   QR-11 空输入复制 toast「没有可复制的内容」
//   QR-12 下载 PNG：发 POST /api/savefile（name=qing-qrcode.png，合法 PNG，
//         边长 = (模块数 + 8) × 8）+ toast「仅桌面版支持导出」（无壳 501）
//   QR-13 空输入下载 toast「没有可生成的内容」且不发 savefile
//   QR-14 内容超容量：舞台「内容过长，无法生成二维码」
//   QR-15 实测 512 汉字 + H **不**溢出（库按 charCodeAt&0xff 截断编码；工单走查偏差）
//   QR-16 无浮层时 Esc 无关窗路径（实测结论：/qr 没有 Esc 关窗处理）
//   QR-17 QSEL 弹层开着时 Esc 只关弹层、不提交
//   QR-18 全程交互无未捕获异常
//
// 旧实现锚点（基线 762bcfb）：
//   模板 core/internal/uisrv/index.html:2935-2965（#qwPage）；逻辑
//   core/internal/uisrv/web/js/rules_gateway_qr.js:1013-1091（qrPaint / qrLoadFromSignal /
//   qrSavePNG / initQRWindow）。QR_URL_KEY 常量定义在 rules_breakpoint.js:33，
//   qr 窗口经同页共享作用域引用。容错级别下拉是 QSEL：原生 <select id="qwEcc" data-qsel>
//   留 DOM 当真源（qsel-hidden 隐藏），触发器按钮 #qwEcc-qsel + 浮层 #qselPop。
//
// 引擎差异（只许测试侧处理，注明在用例里）：剪贴板授权见 QR-10 用例内注释。
import { test, expect, type Page } from '@playwright/test';
import { gotoBooted, pageErrors, waitToast, apiBase } from '../../helpers/uisrv';
import { skipIfExternal } from '../../helpers/kernels';

/** 经公开信号面（localStorage['qing.qr.url']，纯字符串）预置 URL 后打开 /qr */
async function gotoQrWithSignal(page: Page, url: string): Promise<Error[]> {
  await page.context().addInitScript((v: string) => {
    localStorage.setItem('qing.qr.url', v);
  }, url);
  return gotoBooted(page, '/qr');
}

test.describe('旧版特征 · 二维码窗口 /qr', () => {
  test('QR-01 标题「二维码 — qing」', async ({ page }) => {
    skipIfExternal();
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    expect(await page.title(), 'QR-01: 窗口标题 = 「二维码 — qing」').toBe('二维码 — qing');
  });

  test('QR-02 无信号空态：输入空、计数 0/512、舞台为空；信号为空串才出现「没有可生成的内容」', async ({
    page,
  }) => {
    skipIfExternal();
    // 实测（与工单走查不符，按实测钉）：initQRWindow 只调 qrLoadFromSignal()，
    // 它在 localStorage 键不存在时提前 return、不调 qrPaint —— 所以全新无信号加载时
    // #qwStage 保持模板初值（空）；「没有可生成的内容」只在键存在且值为空串（或输入
    // 被清空后经 input 事件重画）时出现。计数 0/512 与输入为空是模板自带初值。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.locator('#qwInput'), 'QR-02: 无信号时输入为空').toHaveValue('');
    await expect(page.locator('#qwCount'), 'QR-02: 无信号计数（模板初值）0/512').toHaveText('0/512');
    await expect(page.locator('#qwStage'), 'QR-02: 无信号时舞台为空（不画空态文案）').toHaveText('');
    // 信号键存在但值为空串（跨窗口传来空 URL）→ 首次加载读取后重画 → 空态文案出现
    await page.evaluate(() => localStorage.setItem('qing.qr.url', ''));
    const errs2 = await gotoBooted(page, '/qr');
    expect(errs2).toEqual([]);
    await expect(page.locator('#qwCount'), 'QR-02: 空串信号计数仍 0/512').toHaveText('0/512');
    await expect(
      page.locator('#qwStage'),
      'QR-02: 空串信号时舞台文案「没有可生成的内容」',
    ).toHaveText('没有可生成的内容');
  });

  test('QR-03 首次加载读取 localStorage["qing.qr.url"]（纯字符串，非 JSON）', async ({ page }) => {
    skipIfExternal();
    // 信号是纯字符串（rules_breakpoint.js 写入方就是字符串，不是 JSON）：
    // 存 URL 原文，加载后 #qwInput 应原样等于它 —— 若按 JSON 解析会变成带引号的值。
    const url = 'https://example.com/from-signal';
    const errs = await gotoQrWithSignal(page, url);
    expect(errs).toEqual([]);
    await expect(page.locator('#qwInput'), 'QR-03: 输入 = 信号原文（纯字符串）').toHaveValue(url);
    await expect(page.locator('#qwCount'), 'QR-03: 计数 = 信号 UTF-16 长度/512').toHaveText(
      `${url.length}/512`,
    );
    await expect(
      page.locator('#qwStage svg'),
      'QR-03: 舞台按信号渲染出二维码 SVG',
    ).toBeVisible();
  });

  test('QR-04 窗口已打开时改写信号键 → storage 事件实时刷新（换一条会话二维码跟着变）', async ({
    page,
  }) => {
    skipIfExternal();
    // 同一 browser context 开第二页（同源）写键，触发真实 storage 事件——
    // 旧前端只监听 storage('qing.qr.url')，无轮询无 visibilitychange 重读（实测钉）。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.locator('#qwStage'), '前置：无信号空舞台').toHaveText('');
    const p2 = await page.context().newPage();
    await gotoBooted(p2, '/qr');
    const url2 = 'https://example.com/changed-session-longer-signal';
    await p2.evaluate((v: string) => localStorage.setItem('qing.qr.url', v), url2);
    // 第一页经 storage 事件 → qrLoadFromSignal → 输入与二维码实时更新
    await expect(page.locator('#qwInput'), 'QR-04: storage 事件后输入更新为新信号').toHaveValue(
      url2,
    );
    await expect(page.locator('#qwCount'), 'QR-04: 计数随之更新').toHaveText(`${url2.length}/512`);
    await expect(page.locator('#qwStage svg'), 'QR-04: 二维码按新信号重渲染').toBeVisible();
    expect(pageErrors(page), 'storage 刷新不得产生未捕获异常').toEqual([]);
    await p2.close();
  });

  test('QR-05 输入可编辑，maxlength=512', async ({ page }) => {
    skipIfExternal();
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.locator('#qwInput')).toHaveAttribute('maxlength', '512');
    // fill 走用户输入路径（受 maxlength 约束）：600 字符被钳到 512
    await page.locator('#qwInput').fill('a'.repeat(600));
    const len = await page.evaluate(() => (document.getElementById('qwInput') as HTMLTextAreaElement).value.length);
    expect(len, 'QR-05: 用户输入被 maxlength 钳到 512').toBe(512);
    await expect(page.locator('#qwCount'), 'QR-05: 计数 512/512').toHaveText('512/512');
    await expect(page.locator('#qwStage svg'), 'QR-05: 512 字符（M 档）可正常渲染').toBeVisible();
  });

  test('QR-06 计数口径 = 字符串 UTF-16 长度（中文每字 1、emoji 代理对 2），显示 N/512', async ({
    page,
  }) => {
    skipIfExternal();
    // qrPaint 用 ta.value.length（UTF-16 code units）：中文 BMP 每字 1，
    // 星面 emoji（U+1F600 代理对）算 2 —— 用含中文与 emoji 的用例把口径钉住。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const text = '中文a😀';
    await page.locator('#qwInput').fill(text);
    await expect(page.locator('#qwCount'), 'QR-06: 「中文a😀」计 5（中/文/a 各 1 + emoji 代理对 2）').toHaveText(
      `${text.length}/512`,
    );
    expect(text.length, '前置自检：该用例文本 UTF-16 长度应为 5').toBe(5);
  });

  /** 经 QSEL 界面切换容错级别（触发器 #qwEcc-qsel → 浮层 #qselPop → 选项 .qsel-item） */
  async function selectEcc(page: Page, label: 'Low' | 'Medium' | 'Quartile' | 'High'): Promise<void> {
    await page.locator('#qwEcc-qsel').click();
    await expect(page.locator('#qselPop'), 'QSEL 浮层应打开').toBeVisible();
    await page.locator('#qselPop .qsel-item', { hasText: label }).click();
    await expect(page.locator('#qselPop'), '提交后浮层应关闭').toBeHidden();
  }

  /** 舞台二维码的模块数：createSvgTag({cellSize:6, margin:2}) 的 width = 模块数×6 + 4（margin 单位是像素） */
  async function stageModuleCount(page: Page): Promise<number> {
    const w = await page.evaluate(() => {
      const svg = document.querySelector('#qwStage svg');
      return svg ? parseInt(svg.getAttribute('width') || '', 10) : 0;
    });
    expect(w, '舞台应有渲染出的二维码 SVG').toBeGreaterThan(0);
    return (w - 4) / 6;
  }

  /** 页面内同一份 qrcode-generator 库的同参计算结果（不重实现算法） */
  async function libraryModuleCount(page: Page, text: string, ecc: string): Promise<number> {
    return page.evaluate(([t, e]) => {
      const qr = (window as unknown as { qrcode: (t: number, e: string) => { addData: (s: string) => void; make: () => void; getModuleCount: () => number } }).qrcode(
        0,
        e,
      );
      qr.addData(t);
      qr.make();
      return qr.getModuleCount();
    }, [text, ecc]);
  }

  const ECC_TEXT = 'https://example.com/qr-characterization';

  test('QR-07 容错级别 L/M/Q/H 四档（Low/Medium/Quartile/High），默认 M', async ({ page }) => {
    skipIfExternal();
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    // 原生 <select id="qwEcc" data-qsel> 是真源（QSEL 隐藏但留 DOM）
    const opts = await page.evaluate(() =>
      Array.from((document.getElementById('qwEcc') as HTMLSelectElement).options).map((o) => [
        o.value,
        o.text,
      ]),
    );
    expect(opts, 'QR-07: 四档及文案 L/Low M/Medium Q/Quartile H/High').toEqual([
      ['L', 'Low'],
      ['M', 'Medium'],
      ['Q', 'Quartile'],
      ['H', 'High'],
    ]);
    expect(
      await page.evaluate(() => (document.getElementById('qwEcc') as HTMLSelectElement).value),
      'QR-07: 默认 M',
    ).toBe('M');
    await expect(
      page.locator('#qwEcc-qsel .qsel-lbl'),
      'QR-07: QSEL 触发器标签显示 Medium',
    ).toHaveText('Medium');
  });

  test('QR-08 切换级别后按新级别重渲染，模块数 = 页面内同一库同参计算', async ({ page }) => {
    skipIfExternal();
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    for (const [ecc, label] of [
      ['L', 'Low'],
      ['M', 'Medium'],
      ['Q', 'Quartile'],
      ['H', 'High'],
    ] as const) {
      await selectEcc(page, label);
      const expected = await libraryModuleCount(page, ECC_TEXT, ecc);
      const rendered = await stageModuleCount(page);
      expect(
        rendered,
        `QR-08: ${ecc} 档舞台模块数应等于页面库 qrcode(0,'${ecc}') 的 getModuleCount()`,
      ).toBe(expected);
      await expect(page.locator('#qwEcc-qsel .qsel-lbl'), `QR-08: 触发器标签 = ${label}`).toHaveText(
        label,
      );
    }
    expect(pageErrors(page), '切档重渲染不得产生未捕获异常').toEqual([]);
  });

  test('QR-09 容错级别不持久化：切 H 后重新加载回默认 M', async ({ page }) => {
    skipIfExternal();
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    await selectEcc(page, 'High');
    expect(
      await page.evaluate(() => (document.getElementById('qwEcc') as HTMLSelectElement).value),
      '前置：已切到 H',
    ).toBe('H');
    const errs2 = await gotoBooted(page, '/qr');
    expect(errs2).toEqual([]);
    expect(
      await page.evaluate(() => (document.getElementById('qwEcc') as HTMLSelectElement).value),
      'QR-09: 重新加载后回默认 M（级别不持久化）',
    ).toBe('M');
    await expect(page.locator('#qwEcc-qsel .qsel-lbl')).toHaveText('Medium');
  });

  test('QR-10 复制：toast「已复制」且剪贴板内容等于输入', async ({ page, browserName }) => {
    skipIfExternal();
    // 引擎差异（只许测试侧处理）：复制走 navigator.clipboard.writeText（flow_context.js
    // copyText）。Chromium 无授权时 writeText 被拒 → toast「复制失败」，所以 chromium
    // 显式授权 clipboard-read/write 再断言读回；WebKit（Playwright）不支持 grantPermissions，
    // 按实测行为分支（写被拒时旧前端 toast「复制失败」也属旧实现真实行为，一并钉住）。
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    if (browserName === 'chromium') {
      await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    }
    await page.locator('#qwCopy').click();
    expect(await waitToast(page, '已复制'), 'QR-10: 复制成功 toast「已复制」').toBe(true);
    if (browserName === 'chromium') {
      const back = await page.evaluate(() => navigator.clipboard.readText());
      expect(back, 'QR-10: 剪贴板内容 = 输入（chromium 授权后读回）').toBe(ECC_TEXT);
    } else {
      // WebKit 实测：writeText 在无头 WebKit 下同样成功（toast「已复制」），
      // 但 Playwright 的 WebKit 不支持 grantPermissions/剪贴板读回 → 只断言 toast，不读回。
      const toastText = await page
        .locator('#toast.show')
        .textContent()
        .catch(() => null);
      expect(toastText, 'QR-10: WebKit 实测 toast「已复制」（剪贴板读回不可用，只断言 toast）').toBe(
        '已复制',
      );
    }
    expect(pageErrors(page), '复制不得产生未捕获异常').toEqual([]);
  });

  test('QR-11 空输入复制 toast「没有可复制的内容」', async ({ page }) => {
    skipIfExternal();
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator('#qwCopy').click();
    expect(await waitToast(page, '没有可复制的内容'), 'QR-11: 空输入复制 toast').toBe(true);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-12 下载 PNG：POST /api/savefile（name=qing-qrcode.png，合法 PNG，边长 = (模块数 + 8) × 8）+ 无壳 toast「仅桌面版支持导出」', async ({
    page,
  }) => {
    skipIfExternal();
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    // 无壳内核 /api/savefile 回 501 → qingDownload 走 'unsupported' → toast「仅桌面版支持导出」；
    // 但页面**先**发出 POST（qingSaveFile），载荷可从请求体拿到：JSON {name, dir, b64}。
    const saveReqPromise = page.waitForRequest(
      (r) => r.url().includes('/api/savefile') && r.method() === 'POST',
    );
    await page.locator('#qwDown').click();
    const req = await saveReqPromise;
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
    const modules = await libraryModuleCount(page, ECC_TEXT, 'M');
    expect(width, 'QR-12: PNG 宽 = (模块数 + 8) × 8').toBe((modules + 8) * 8);
    expect(height, 'QR-12: PNG 高 = (模块数 + 8) × 8').toBe((modules + 8) * 8);
    expect(await waitToast(page, '仅桌面版支持导出'), 'QR-12: 无壳回 501 → toast').toBe(true);
    expect(pageErrors(page), '下载不得产生未捕获异常').toEqual([]);
  });

  test('QR-13 空输入下载 toast「没有可生成的内容」，且不发 /api/savefile', async ({ page }) => {
    skipIfExternal();
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    let saveHit = false;
    page.on('request', (r) => {
      if (r.url().includes('/api/savefile')) saveHit = true;
    });
    await page.locator('#qwDown').click();
    expect(await waitToast(page, '没有可生成的内容'), 'QR-13: 空输入下载 toast').toBe(true);
    await page.waitForTimeout(400);
    expect(saveHit, 'QR-13: 空输入不得发出 /api/savefile').toBe(false);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-14 内容超容量：舞台「内容过长，无法生成二维码」（计数可超 512）', async ({ page }) => {
    skipIfExternal();
    // 公开信号面只此一条路能造出超容量内容：qrLoadFromSignal 走 ta.value = v（程序赋值
    // 不受 maxlength 钳制），2500 字节 > M 档 byte 模式上限 2331 → qrcode() 抛错 →
    // catch 分支画「内容过长，无法生成二维码」。异常被页面自己 catch，无 pageerror。
    const long = 'a'.repeat(2500);
    const errs = await gotoQrWithSignal(page, long);
    expect(errs).toEqual([]);
    await expect(page.locator('#qwInput'), 'QR-14: 程序赋值不受 maxlength 钳制').toHaveValue(long);
    await expect(page.locator('#qwCount'), 'QR-14: 计数 2500/512（口径照旧）').toHaveText('2500/512');
    await expect(
      page.locator('#qwStage'),
      'QR-14: 超容量空态文案「内容过长，无法生成二维码」',
    ).toHaveText('内容过长，无法生成二维码');
    await expect(page.locator('#qwStage svg'), 'QR-14: 超容量不渲染二维码').toHaveCount(0);
  });

  test('QR-15 实测：512 汉字 + H 不溢出，渲染二维码（库按 charCodeAt&0xff 截断编码；工单走查偏差）', async ({
    page,
  }) => {
    skipIfExternal();
    // 实测与工单走查不符、按实测钉：页内 qrcode-generator 的 stringToBytes 是默认
    // charCodeAt&0xff 截断（UTF-8 funcs 存在但未被启用），每个汉字只贡献 1 字节，
    // 512 字节 < H 档上限 1273 → 正常渲染，**不**出「内容过长」。#30 新前端沿用同一库
    // 时应保持同一行为。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator('#qwInput').fill('汉'.repeat(512));
    await expect(page.locator('#qwCount'), '前置：512/512').toHaveText('512/512');
    await selectEcc(page, 'High');
    await expect(page.locator('#qwStage'), 'QR-15: 512 汉字 + H 不出超容量空态').not.toHaveText(
      '内容过长，无法生成二维码',
    );
    const expected = await libraryModuleCount(page, '汉'.repeat(512), 'H');
    const rendered = await stageModuleCount(page);
    expect(rendered, 'QR-15: 实际渲染模块数 = 页面库同参计算（截断编码）').toBe(expected);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-16 实测：无浮层时 Esc 无关窗路径（页面存活、界面不变）', async ({ page }) => {
    skipIfExternal();
    // Esc 实测结论（供 #30 对齐）：旧二维码窗口**没有** Esc 关窗路径——initQRWindow 只绑
    // input/copy/ecc/download/storage，init() 在 QR_WIN 分支前只多绑 Ctrl+A 守卫与菜单快捷键
    // （均不含 Esc）；Esc 在 /qr 上唯一生效处是 QSEL 浮层开着时关浮层（QR-17）。真机关窗
    // 只走标题栏 #ctbClose / 系统菜单，不经键盘。
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    await page.locator('#qwStage svg').waitFor({ state: 'visible' });
    const before = await page.evaluate(() => ({
      stage: document.getElementById('qwStage')?.innerHTML ?? '',
      count: document.getElementById('qwCount')?.textContent ?? '',
      value: (document.getElementById('qwInput') as HTMLTextAreaElement).value,
    }));
    await page.keyboard.press('Escape');
    // 焦点在输入框内再按一次（用户打字时按 Esc 同样不应有任何效果）
    await page.locator('#qwInput').focus();
    await page.keyboard.press('Escape');
    expect(page.isClosed(), 'QR-16: Esc 不关窗（页面存活）').toBe(false);
    expect(await page.title(), 'QR-16: 标题不变').toBe('二维码 — qing');
    const after = await page.evaluate(() => ({
      stage: document.getElementById('qwStage')?.innerHTML ?? '',
      count: document.getElementById('qwCount')?.textContent ?? '',
      value: (document.getElementById('qwInput') as HTMLTextAreaElement).value,
    }));
    expect(after, 'QR-16: Esc 后舞台/计数/输入全部不变').toEqual(before);
    expect(await waitToast(page, ''), 'QR-16: Esc 不出 toast').toBe(false);
    expect(pageErrors(page), 'Esc 不得产生未捕获异常').toEqual([]);
  });

  test('QR-17 QSEL 弹层开着时 Esc 只关弹层、不提交选值', async ({ page }) => {
    skipIfExternal();
    // qsel.js:246 —— Esc 在 QSEL 开着时 preventDefault+stopPropagation 后 qsDismiss()：
    // 只关浮层，不提交（select 值不变）。这是 Esc 在 /qr 上唯一生效的路径（QR-16 注）。
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator('#qwEcc-qsel').click();
    await expect(page.locator('#qselPop')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('#qselPop'), 'QR-17: Esc 关闭 QSEL 浮层').toBeHidden();
    expect(
      await page.evaluate(() => (document.getElementById('qwEcc') as HTMLSelectElement).value),
      'QR-17: Esc 只关弹层不提交，级别仍 M',
    ).toBe('M');
    expect(page.isClosed(), 'QR-17: 页面存活').toBe(false);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QR-18 全程交互（加载/输入/切档/复制/下载/信号刷新/Esc）无未捕获异常', async ({
    page,
    browserName,
  }) => {
    skipIfExternal();
    // 穿一遍全部交互面后统一断言零 pageerror（各用例另有各自断言）。
    if (browserName === 'chromium') {
      await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    }
    const errs = await gotoQrWithSignal(page, ECC_TEXT);
    expect(errs).toEqual([]);
    await page.locator('#qwInput').fill('https://example.com/tour');
    await selectEcc(page, 'Quartile');
    await expect(page.locator('#qwStage svg')).toBeVisible();
    await page.locator('#qwCopy').click();
    expect(await waitToast(page, '已复制'), '复制 toast').toBe(true);
    const saveReqPromise = page.waitForRequest(
      (r) => r.url().includes('/api/savefile') && r.method() === 'POST',
    );
    await page.locator('#qwDown').click();
    (await saveReqPromise).postDataJSON();
    expect(await waitToast(page, '仅桌面版支持导出'), '下载 toast').toBe(true);
    // 同 context 第二页改信号 → storage 刷新
    const p2 = await page.context().newPage();
    await gotoBooted(p2, '/qr');
    await p2.evaluate(() => localStorage.setItem('qing.qr.url', 'https://example.com/tour-2'));
    await expect(page.locator('#qwInput')).toHaveValue('https://example.com/tour-2');
    await p2.close();
    // Esc 两次（浮层关着）
    await page.keyboard.press('Escape');
    await page.locator('#qwStage').click();
    await page.keyboard.press('Escape');
    expect(pageErrors(page), 'QR-18: 全程无未捕获异常').toEqual([]);
    expect(await page.title()).toBe('二维码 — qing');
  });
});
