const I18N = {
  zh: {
    "nav.features": "核心场景",
    "nav.demo": "视频演示",
    "nav.caps": "能力矩阵",
    "nav.download": "下载",
    "hero.badge": "Go MITM 内核 · Windows / macOS / Android · MIT 开源",
    "hero.title": "看得清每一帧流量的<br>跨平台抓包调试台",
    "hero.sub": "基于 Go 原生 MITM 引擎，开箱即用支持 HTTP/2 (RFC 8441)、WebSocket、SSE、Android Flutter 抓包与局域网多端协同，兼具澎湃轻玻璃质感与专业效率。",
    "hero.download": "下载最新版本",
    "hero.watch": "观看演示视频",
    "video.eyebrow": "INTERACTIVE DEMO",
    "video.title": "56 秒看懂 qing 的日常效率",
    "video.sub": "从实时 HTTPS 抓包分析、多端扫码协同到深浅双主题与流量统计报表，一气呵成。",
    "video.previewTip": "下方切换核心场景动态演示，或挂载 Releases MP4 直链",
    "video.tabPoster": "视频封面",
    "video.tab1": "实时抓包与检视",
    "video.tab2": "证书与多端协同",
    "video.tab3": "主题切换与统计",
    "sc.eyebrow": "CORE WORKFLOWS",
    "sc.title": "三大核心场景，处处顺手",
    "sc.viewGif": "切换动态演示",
    "sc.viewStatic": "返回高清静图",
    "sc1.pill": "01 · 实时抓包",
    "sc1.title": "毫秒级 HTTPS 解密与结构化检视",
    "sc1.desc": "动态签发本机根 CA 与站点证书，自动解压 gzip / deflate / brotli。支持 JSON 折叠高亮、Hex、Protobuf 解码、颜色高亮与备注归档，多条件组合搜索即输即筛。",
    "sc1.li1": "HTTP/1.1、HTTP/2 (RFC 8441)、WebSocket 与 SSE 原生解析",
    "sc1.li2": "Certificate Pinning 站点自动降级直连，避免断网",
    "sc1.li3": "异常状态码（429 / 502）与自定义备注一目了然",
    "sc2.pill": "02 · 多端协同",
    "sc2.title": "扫码即配对，Android Flutter 无痕解密",
    "sc2.desc": "桌面端内置一键装 CA 与局域网扫码配对与证书二维码弹窗；内置 Android Root 系统证书模块 qing-cert-magisk，采用 Android 14–17 槽位错位双路径设计，兼顾 WebView/Chrome 与新老版 Flutter。",
    "sc2.li1": "兼容 Magisk、KernelSU、SukiSU、APatch，零后台常驻",
    "sc2.li2": "Android 客户端内置 VPNService + 桌面协同规则同步",
    "sc2.li3": "支持与 Clash / Mihomo / CMFA 共存及应用信息同步",
    "sc3.pill": "03 · 质感与效率",
    "sc3.title": "深浅双主题、16 色强调色与流量统计",
    "sc3.desc": "从深炭黑到清爽冷白，实时同步多窗口强调色与 15 套代码配色方案。内置流量统计报表按域名、状态码与类型多维聚合，定位性能瓶颈快人一步。",
    "sc3.li1": "深色 / 浅色 / 跟随系统，澎湃流体动效丝滑不卡顿",
    "sc3.li2": "自定义列宽、排序、水平/垂直布局与本机字体选择",
    "sc3.li3": "历史批次自动归档、星标收藏与 HAR 导入导出",
    "caps.eyebrow": "FULL CAPABILITIES",
    "caps.title": "不止抓包，更是完整调试工作台",
    "caps.c1.t": "流量干预引擎",
    "caps.c1.d": "重写、断点、网关、镜像域名映射、Python 脚本、弱网限速与反向代理，规则持久化存储，实时热生效。",
    "caps.c2.t": "内置 REST 测试台",
    "caps.c2.d": "环境变量、Cookie Jar、集合管理，支持 cURL / Postman / OpenAPI / HAR 互导。",
    "caps.c3.t": "AI 助手 & MCP Server",
    "caps.c3.d": "可选独立 AI 调试窗口（自备 API）与本地 MCP 服务，按授权查询会话与操作规则。",
    "caps.c4.t": "Windows 透明代理",
    "caps.c4.d": "内置 TUN 模式接管不走系统 HTTP 代理的桌面应用与命令行进程。",
    "caps.c5.t": "纯原生轻量架构",
    "caps.c5.d": "Windows 单文件 WebView2，macOS purego Wails v3 零 CGO 交叉构建，Android 原生内核库。",
    "dl.eyebrow": "GET QING",
    "dl.title": "立即下载，开箱即用",
    "dl.sub": "预构建包随 GitHub Releases 发布，附带 SHA256SUMS.txt 完整性校验。",
    "dl.win.desc": "Windows 10/11 (x64)，WebView2 单文件版 qing.exe，支持 TUN 透明代理。",
    "dl.win.btn": "下载 Windows 版",
    "dl.mac.desc": "Apple Silicon / Intel，Wails v3 .app 包（未签名，首次打开请放行 Gatekeeper）。",
    "dl.mac.btn": "下载 macOS 版",
    "dl.and.desc": "Android 8.0–17，内置 VPNService 抓包、桌面协同与 qing-cert-magisk 系统证书模块。",
    "dl.and.btn": "下载 Android APK",
    "dl.cnBtn": "国内加速下载",
    "dl.ghBtn": "GitHub 原链",
    "dl.copy": "复制",
    "dl.copied": "已复制",
  },
  en: {
    "nav.features": "Features",
    "nav.demo": "Demo",
    "nav.caps": "Capabilities",
    "nav.download": "Download",
    "hero.badge": "Go MITM Core · Windows / macOS / Android · MIT License",
    "hero.title": "Cross-Platform Traffic<br>Inspection, Refined",
    "hero.sub": "Powered by a native Go MITM engine with out-of-the-box HTTP/2 (RFC 8441), WebSocket, SSE, Android Flutter decryption, and LAN multi-device collaboration.",
    "hero.download": "Download Latest",
    "hero.watch": "Watch Demo",
    "video.eyebrow": "INTERACTIVE DEMO",
    "video.title": "56 Seconds of Everyday Flow",
    "video.sub": "From real-time HTTPS inspection and QR pairing to dual themes and traffic statistics.",
    "video.previewTip": "Switch animated clips below, or attach your Releases MP4 URL",
    "video.tabPoster": "Cover",
    "video.tab1": "Capture & Inspect",
    "video.tab2": "Cert & Mobile Collab",
    "video.tab3": "Themes & Stats",
    "sc.eyebrow": "CORE WORKFLOWS",
    "sc.title": "Three Workflows, Effortlessly Fast",
    "sc.viewGif": "Play GIF preview",
    "sc.viewStatic": "Back to crisp still",
    "sc1.pill": "01 · Real-Time Capture",
    "sc1.title": "Sub-Millisecond HTTPS Decryption & Inspection",
    "sc1.desc": "Dynamic per-machine Root CA and leaf certs with automatic gzip, deflate, and brotli decoding. JSON folding, Hex, Protobuf, color highlights, and instant multi-criteria filtering.",
    "sc1.li1": "Native HTTP/1.1, HTTP/2 (RFC 8441), WebSocket, and SSE support",
    "sc1.li2": "Automatic blind-tunnel fallback for certificate-pinned hosts",
    "sc1.li3": "Spot 429 / 502 anomalies and inline remarks at a glance",
    "sc2.pill": "02 · Multi-Device Collab",
    "sc2.title": "Scan to Pair & Decipher Android Flutter Traffic",
    "sc2.desc": "One-click CA trust and LAN QR pairing & cert modal on desktop, paired with the mountless qing-cert-magisk module using Android 14–17 slot-offset dual paths for WebView and Flutter.",
    "sc2.li1": "Compatible with Magisk, KernelSU, SukiSU & APatch — zero daemon",
    "sc2.li2": "Built-in Android VPNService with desktop rule sync",
    "sc2.li3": "Coexists cleanly with Clash / Mihomo / CMFA metadata sync",
    "sc3.pill": "03 · Craft & Efficiency",
    "sc3.title": "Dual Themes, 16 Accents & Traffic Statistics",
    "sc3.desc": "Switch smoothly between deep charcoal and crisp light mode with live multi-window accents and 15 syntax themes. Aggregate traffic by host, status, and content type.",
    "sc3.li1": "Dark, Light, or System theme with fluid spring transitions",
    "sc3.li2": "Custom columns, sorting, split orientation & local fonts",
    "sc3.li3": "Auto-archived batches, starred sessions & HAR import/export",
    "caps.eyebrow": "FULL CAPABILITIES",
    "caps.title": "More Than a Proxy — A Complete Workbench",
    "caps.c1.t": "Traffic Interception Engine",
    "caps.c1.d": "Persistent Rewrite, Breakpoints, Gateway, Mirror mapping, Python scripting, throttling, and reverse proxy.",
    "caps.c2.t": "Built-in REST Client",
    "caps.c2.d": "Environments, Cookie Jar, collections, and cURL / Postman / OpenAPI / HAR import & export.",
    "caps.c3.t": "AI Assistant & MCP Server",
    "caps.c3.d": "Optional BYO-API debugging assistant and local MCP server for authorized inspection.",
    "caps.c4.t": "Windows Transparent TUN",
    "caps.c4.d": "Capture proxy-unaware desktop apps and CLI processes directly via TUN mode.",
    "caps.c5.t": "Lean Native Footprint",
    "caps.c5.d": "Single-file WebView2 on Windows, purego Wails v3 on macOS, and native Go core on Android.",
    "dl.eyebrow": "GET QING",
    "dl.title": "Ready Out of the Box",
    "dl.sub": "Prebuilt binaries ship on GitHub Releases with SHA256SUMS.txt verification.",
    "dl.win.desc": "Windows 10/11 (x64) single-file WebView2 qing.exe with TUN support.",
    "dl.win.btn": "Download Windows",
    "dl.mac.desc": "Apple Silicon / Intel Wails v3 .app bundle (unsigned; clear Gatekeeper on first run).",
    "dl.mac.btn": "Download macOS",
    "dl.and.desc": "Android 8.0–17 with built-in VPNService, LAN collab & qing-cert-magisk.",
    "dl.and.btn": "Download Android APK",
    "dl.cnBtn": "CN Mirror",
    "dl.ghBtn": "GitHub Direct",
    "dl.copy": "Copy",
    "dl.copied": "Copied",
  },
};

const IS_LOCAL_SITE_DIR = /(^|\/)site(\/|$)/.test(window.location.pathname);

const ASSET_ROOTS = {
  showcase: IS_LOCAL_SITE_DIR ? "../assets/showcase/" : "./assets/showcase/",
  icon: IS_LOCAL_SITE_DIR ? "../src/assets/icon_master_1024.png" : "./assets/icon.png",
};

function shotUrl(file) {
  return `${ASSET_ROOTS.showcase}${file}`;
}

function applyResolvedAssets() {
  document.querySelectorAll("[data-asset-icon]").forEach((img) => {
    img.src = ASSET_ROOTS.icon;
  });
  document.querySelectorAll("[data-asset-shot]").forEach((img) => {
    const file = img.getAttribute("data-asset-shot");
    if (file) img.src = shotUrl(file);
  });
  updateHeroShot();
}

let currentLang = localStorage.getItem("qing.site.lang") || (navigator.language.startsWith("zh") ? "zh" : "en");
let currentTheme =
  localStorage.getItem("qing.site.theme") ||
  (window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark");

function updateHeroShot() {
  const hero = document.getElementById("heroShot");
  if (!hero) return;
  const file = currentTheme === "light" ? "hero-light.png" : "hero-dark.png";
  hero.src = shotUrl(file);
  hero.setAttribute("data-asset-shot", file);
}

function applyTheme(theme) {
  currentTheme = theme === "light" ? "light" : "dark";
  document.documentElement.setAttribute("data-theme", currentTheme);
  localStorage.setItem("qing.site.theme", currentTheme);
  updateHeroShot();
}

function applyLang(lang) {
  currentLang = lang === "en" ? "en" : "zh";
  document.documentElement.setAttribute("lang", currentLang === "zh" ? "zh-CN" : "en");
  localStorage.setItem("qing.site.lang", currentLang);
  const dict = I18N[currentLang];
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (key && dict[key]) {
      if (key === "hero.title") el.innerHTML = dict[key];
      else el.textContent = dict[key];
    }
  });
  document.querySelectorAll(".toggle-motion").forEach((btn) => {
    btn.textContent = btn.classList.contains("is-gif") ? dict["sc.viewStatic"] : dict["sc.viewGif"];
  });
  const langBtn = document.getElementById("langToggle");
  if (langBtn) langBtn.textContent = currentLang === "zh" ? "EN" : "中";
}

function initVideoAndClips() {
  const shell = document.getElementById("videoShell");
  const video = document.getElementById("showcaseVideo");
  const poster = document.getElementById("videoPosterImg");
  const overlay = document.getElementById("videoOverlay");
  const src = shell?.getAttribute("data-video-src")?.trim();
  if (src && video && poster) {
    video.src = src;
    video.poster = shotUrl("video-poster.png");
    video.hidden = false;
    poster.hidden = true;
    if (overlay) overlay.hidden = true;
  }
  document.querySelectorAll(".clip-tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      document.querySelectorAll(".clip-tab").forEach((t) => t.classList.remove("active"));
      tab.classList.add("active");
      const file = tab.getAttribute("data-clip");
      if (video && poster && file) {
        video.hidden = true;
        video.pause();
        poster.hidden = false;
        poster.src = shotUrl(file);
        if (overlay) overlay.hidden = file !== "video-poster.png";
      }
    });
  });
}

function initMotionToggles() {
  document.querySelectorAll(".toggle-motion").forEach((btn) => {
    btn.addEventListener("click", () => {
      const targetId = btn.getAttribute("data-target");
      const img = targetId ? document.getElementById(targetId) : null;
      if (!img) return;
      const isGif = btn.classList.toggle("is-gif");
      const file = isGif ? btn.getAttribute("data-gif") : btn.getAttribute("data-static");
      if (file) {
        img.src = shotUrl(file);
        img.setAttribute("data-asset-shot", file);
      }
      const dict = I18N[currentLang];
      btn.textContent = isGif ? dict["sc.viewStatic"] : dict["sc.viewGif"];
    });
  });
}

function initLightbox() {
  const box = document.getElementById("lightbox");
  const img = document.getElementById("lightboxImg");
  const close = document.getElementById("lightboxClose");
  if (!box || !img) return;

  const open = (src) => {
    img.src = src;
    box.hidden = false;
  };
  const hide = () => {
    box.hidden = true;
    img.src = "";
  };

  document.querySelectorAll("[data-lightbox-target]").forEach((el) => {
    el.addEventListener("click", () => {
      const target = document.getElementById(el.getAttribute("data-lightbox-target"));
      if (target) open(target.currentSrc || target.src);
    });
  });
  document.querySelectorAll("[data-lightbox-theme]").forEach((el) => {
    el.addEventListener("click", () => {
      const hero = document.getElementById("heroShot");
      if (hero) open(hero.currentSrc || hero.src);
    });
  });
  close?.addEventListener("click", hide);
  box.addEventListener("click", (e) => {
    if (e.target === box) hide();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !box.hidden) hide();
  });
}

function initCopyButtons() {
  document.querySelectorAll(".copy-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const text = btn.getAttribute("data-copy") || "";
      try {
        await navigator.clipboard.writeText(text);
        const dict = I18N[currentLang];
        btn.textContent = dict["dl.copied"];
        setTimeout(() => {
          btn.textContent = dict["dl.copy"];
        }, 1400);
      } catch (_) {}
    });
  });
}

const DEFAULT_SITE_MIRROR = "https://ghfast.top/";

function normalizeSiteRelease(raw) {
  if (!raw || typeof raw !== "object") return null;
  if (raw.schemaVersion >= 1 && raw.tag) {
    const mirrors = Array.isArray(raw.mirrors) && raw.mirrors.length ? raw.mirrors : [DEFAULT_SITE_MIRROR];
    const assets = (Array.isArray(raw.assets) ? raw.assets : []).map((a) => ({
      name: String(a.name || ""),
      githubUrl: String(a.githubUrl || ""),
      cnUrl: (Array.isArray(a.cnUrls) && a.cnUrls[0]) || (a.githubUrl ? `${mirrors[0]}${a.githubUrl}` : ""),
    }));
    return { tag: String(raw.tag), assets };
  }
  if (raw.tag_name) {
    const assets = (Array.isArray(raw.assets) ? raw.assets : []).map((a) => {
      const gh = String(a.browser_download_url || "");
      return {
        name: String(a.name || ""),
        githubUrl: gh,
        cnUrl: gh ? `${DEFAULT_SITE_MIRROR}${gh}` : "",
      };
    });
    return { tag: String(raw.tag_name), assets };
  }
  return null;
}

async function fetchJsonWithTimeout(url, timeoutMs = 4500) {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), timeoutMs);
  try {
    const res = await fetch(url, { signal: ctrl.signal, cache: "no-cache" });
    if (!res.ok) return null;
    return await res.json();
  } catch (_) {
    return null;
  } finally {
    clearTimeout(timer);
  }
}

async function hydrateLatestRelease() {
  const endpoints = [
    "./latest.json",
    "https://fastly.jsdelivr.net/gh/qover12/qing@release-meta/latest.json",
    "https://api.github.com/repos/qover12/qing/releases/latest",
  ];
  let rel = null;
  for (const ep of endpoints) {
    const raw = await fetchJsonWithTimeout(ep);
    const parsed = normalizeSiteRelease(raw);
    if (parsed && parsed.tag) {
      rel = parsed;
      break;
    }
  }
  if (!rel) return;

  const ver = document.getElementById("navVersion");
  if (ver) ver.textContent = rel.tag;

  const pick = (re) => rel.assets.find((a) => re.test(a.name || ""));
  const win = pick(/windows|win|\.exe$/i);
  const mac = pick(/mac|macos|darwin|\.dmg$|\.app\.zip$/i);
  const and = pick(/android.*arm64.*\.apk$/i) || pick(/\.apk$/i);

  const bindPair = (ghId, cnId, item) => {
    if (!item) return;
    if (item.githubUrl) document.getElementById(ghId)?.setAttribute("href", item.githubUrl);
    if (item.cnUrl || item.githubUrl) {
      document.getElementById(cnId)?.setAttribute("href", item.cnUrl || item.githubUrl);
    }
  };
  bindPair("dlWin", "dlWinCn", win);
  bindPair("dlMac", "dlMacCn", mac);
  bindPair("dlAndroid", "dlAndroidCn", and);

  const preferCn = currentLang === "zh";
  const pickUrl = (item) => (item ? (preferCn ? item.cnUrl || item.githubUrl : item.githubUrl) : "");
  if (win && /windows/i.test(navigator.userAgent)) {
    document.getElementById("heroPrimaryDownload")?.setAttribute("href", pickUrl(win));
  } else if (mac && /mac/i.test(navigator.userAgent)) {
    document.getElementById("heroPrimaryDownload")?.setAttribute("href", pickUrl(mac));
  } else if (and && /android/i.test(navigator.userAgent)) {
    document.getElementById("heroPrimaryDownload")?.setAttribute("href", pickUrl(and));
  }
}

document.getElementById("themeToggle")?.addEventListener("click", () => {
  applyTheme(currentTheme === "dark" ? "light" : "dark");
});
document.getElementById("langToggle")?.addEventListener("click", () => {
  applyLang(currentLang === "zh" ? "en" : "zh");
});

applyTheme(currentTheme);
applyLang(currentLang);
applyResolvedAssets();
initVideoAndClips();
initMotionToggles();
initLightbox();
initCopyButtons();
hydrateLatestRelease();
