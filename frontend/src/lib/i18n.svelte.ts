// ============================================================
// 新前端多语言状态与翻译函数（Svelte 5 Runes 响应式）。
// - 由 i18n/ 真源统一生成 registry.gen.ts / params.gen.ts / web/i18n/*.json；
// - 静态导入 zh-CN 作为兜底与 TS 键类型真源，其余语种通过 import.meta.glob 懒加载；
// - 通过 qing.locale / qing.locale.effective 与旧前端主窗/子窗实时同步，零重载切换。
// ============================================================
import zhCN from '../../../src/core/internal/uisrv/web/i18n/zh-CN.json';
import { getJSON, postJSON } from './api/http';
import { formatICU, type IcuParams } from './i18n/icu';
import type { I18nParams } from './i18n/params.gen';
import {
  BETA_LOCALES,
  DEFAULT_LOCALE,
  LOCALE_MATCH_RULES,
  LOCALE_NATIVE_NAMES,
  SUPPORTED_LOCALES,
  SYSTEM_FALLBACK_LOCALE,
  type LocaleMode,
  type SupportedLocale,
} from './i18n/registry.gen';
import { defineSignal, stringCodec } from './xwin';

export {
  BETA_LOCALES,
  DEFAULT_LOCALE,
  LOCALE_NATIVE_NAMES,
  SUPPORTED_LOCALES,
  SYSTEM_FALLBACK_LOCALE,
  type LocaleMode,
  type SupportedLocale,
};
export type I18nKey = keyof typeof zhCN;
export type I18nDict = Record<string, string>;

const localeModeSignal = defineSignal<string | null>('qing.locale', stringCodec());
const localeEffSignal = defineSignal<string | null>('qing.locale.effective', stringCodec());

const globLoaders = import.meta.glob<{ default: I18nDict }>(
  '../../../src/core/internal/uisrv/web/i18n/*.json',
);

const cache: Partial<Record<SupportedLocale, I18nDict>> = {
  'zh-CN': zhCN as I18nDict,
};

let currentMode = $state<LocaleMode>('system');
let currentLocale = $state<SupportedLocale>(DEFAULT_LOCALE);
let currentDict = $state<I18nDict>(zhCN as I18nDict);
let syncBound = false;

function matchPattern(s: string, pat: string): boolean {
  return pat.endsWith('*') ? s.startsWith(pat.slice(0, -1)) : s === pat;
}

export function normalizeLocale(tag: string | null | undefined): SupportedLocale | '' {
  const s = String(tag ?? '')
    .trim()
    .split('.')[0]
    .split('@')[0]
    .toLowerCase()
    .replace(/_/g, '-');
  if (!s) return '';
  for (const rule of LOCALE_MATCH_RULES) {
    for (const pat of rule.patterns) {
      if (matchPattern(s, pat)) return rule.code;
    }
  }
  return '';
}

export function normalizeMode(mode: string | null | undefined): LocaleMode {
  const s = String(mode ?? '').trim();
  if (!s || s.toLowerCase() === 'system') return 'system';
  return normalizeLocale(s) || 'system';
}

export function resolveLocale(mode: LocaleMode): SupportedLocale {
  if (mode !== 'system') return mode;
  const nav = typeof navigator !== 'undefined' ? navigator.language : '';
  return normalizeLocale(nav) || SYSTEM_FALLBACK_LOCALE;
}

export function formatLocaleLabel(loc: SupportedLocale): string {
  const name = LOCALE_NATIVE_NAMES[loc] || loc;
  return BETA_LOCALES.includes(loc) ? `${name} (Beta)` : name;
}

async function loadCatalog(loc: SupportedLocale): Promise<I18nDict> {
  const hit = cache[loc];
  if (hit) return hit;
  if (loc === 'zh-CN') return zhCN as I18nDict;
  const key = `../../../src/core/internal/uisrv/web/i18n/${loc}.json`;
  const loader = globLoaders[key];
  if (!loader) return zhCN as I18nDict;
  try {
    const mod = await loader();
    const dict = mod.default;
    cache[loc] = dict;
    return dict;
  } catch {
    return zhCN as I18nDict;
  }
}

function translateDynamic(key: string, params?: IcuParams): string {
  const base = zhCN as I18nDict;
  const msg = currentDict[key] || base[key] || String(key);
  return formatICU(currentLocale, msg, params);
}

export function t<K extends I18nKey>(
  key: K,
  ...args: K extends keyof I18nParams ? [params: I18nParams[K]] : [params?: IcuParams]
): string {
  return translateDynamic(String(key), args[0] as IcuParams | undefined);
}

export function fmtNumber(value: number, options?: Intl.NumberFormatOptions): string {
  try {
    return new Intl.NumberFormat(currentLocale, options).format(value);
  } catch {
    return String(value);
  }
}

export function fmtDate(value: Date | number | string, options?: Intl.DateTimeFormatOptions): string {
  const ts = value instanceof Date ? value.getTime() : typeof value === 'string' ? Date.parse(value) : value;
  try {
    return new Intl.DateTimeFormat(currentLocale, options).format(ts);
  } catch {
    return String(value);
  }
}

export function getLocale(): SupportedLocale {
  return currentLocale;
}

export function getLocaleMode(): LocaleMode {
  return currentMode;
}

function applyHtmlLang(loc: SupportedLocale): void {
  if (typeof document !== 'undefined' && document.documentElement) {
    document.documentElement.lang = loc;
  }
}

async function applyResolved(mode: LocaleMode, effective: SupportedLocale, persist: boolean): Promise<SupportedLocale> {
  const dict = await loadCatalog(effective);
  currentMode = mode;
  currentLocale = effective;
  currentDict = dict;
  applyHtmlLang(effective);
  if (persist) {
    localeModeSignal.set(mode);
    localeEffSignal.set(effective);
  }
  return effective;
}

function installShellI18nBridge(): void {
  if (typeof window === 'undefined') return;
  window.QI18N = {
    t: translateDynamic,
    getLocale,
    getMode: getLocaleMode,
  };
}

installShellI18nBridge();

export async function bootLocale(): Promise<SupportedLocale> {
  installShellI18nBridge();
  const localMode = normalizeMode(localeModeSignal.get());
  const localEff = normalizeLocale(localeEffSignal.get()) || resolveLocale(localMode);
  await applyResolved(localMode, localEff, false);
  try {
    const resp = await getJSON<{ ok?: boolean; mode?: string; locale?: string }>('/api/locale');
    if (resp && resp.mode) {
      const m = normalizeMode(resp.mode);
      const eff = normalizeLocale(resp.locale) || resolveLocale(m);
      return await applyResolved(m, eff, true);
    }
  } catch {
    /* 离线或内核无响应时维持本地语言 */
  }
  return currentLocale;
}

export async function setLocaleMode(mode: LocaleMode): Promise<SupportedLocale> {
  const norm = normalizeMode(mode);
  let eff = resolveLocale(norm);
  try {
    const resp = await postJSON<{ mode?: string; locale?: string }>('/api/locale', { mode: norm });
    eff = normalizeLocale(resp?.locale) || eff;
  } catch {
    /* 失败仍本地生效，保证界面响应 */
  }
  return applyResolved(norm, eff, true);
}

export function bindLocaleSync(): void {
  if (syncBound) return;
  syncBound = true;
  const syncFromSignals = () => {
    const m = normalizeMode(localeModeSignal.get());
    const eff = normalizeLocale(localeEffSignal.get()) || resolveLocale(m);
    if (m !== currentMode || eff !== currentLocale) {
      void applyResolved(m, eff, false);
    }
  };
  localeModeSignal.subscribe(syncFromSignals);
  localeEffSignal.subscribe(syncFromSignals);
}
