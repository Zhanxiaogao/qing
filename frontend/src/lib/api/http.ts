// ============================================================
// 请求封装层（工单 #26）：全应用唯一允许出现 fetch 的位置（spec #18「治理」；
// ESLint 规则归工单 #27，本层的存在保证规则可执行）。
//
// 内核硬契约（middleware.go csrfGuard）：所有非 GET/HEAD/OPTIONS 请求必须带
// `Content-Type: application/json`，否则 415——**没有 body 的写请求也要带头**
// （浏览器不会自动补）。所以本层对一切写方法统一补 JSON 头，业务代码没有机会漏。
//
// 错误统一处理：非 2xx 一律抛 ApiError（带 status、path 与服务端 message 摘要），
// 网络层失败同样包装；调用方据此分支（501 = 无桌面壳能力，走无壳回退）。
// 提示类反馈（toast）归共享 UI 原语（工单 #28），本层只负责抛错。
// ============================================================

import { t } from '../i18n.svelte';

/** 统一请求错误：非 2xx 响应或网络层失败 */
export class ApiError extends Error {
  /** HTTP 状态码；网络层失败（fetch reject）时为 0 */
  readonly status: number;
  /** 请求路径（不含 origin），供日志与上层提示定位 */
  readonly path: string;

  constructor(status: number, path: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.path = path;
  }
}

/** 由响应体提取人类可读的错误信息（csrfGuard 的 415 回 text/plain，其余多为 JSON） */
async function responseMessage(res: Response): Promise<string> {
  let text = '';
  try {
    text = (await res.text()).trim();
  } catch {
    /* 无 body */
  }
  if (!text) return res.statusText || `HTTP ${res.status}`;
  // JSON 错误体优先取常见字段，否则截首行
  try {
    const j = JSON.parse(text) as Record<string, unknown>;
    const msg = j.message ?? j.error ?? j.msg;
    if (typeof msg === 'string' && msg) return msg;
  } catch {
    /* 非 JSON */
  }
  return text.split('\n', 1)[0].slice(0, 200);
}

/** 与旧前端 CORE 同口径：内核同源提供 UI 时用同源地址；非 http(s)（独立调试）回退固定内核地址 */
function baseOrigin(): string {
  const proto = location.protocol;
  if (proto === 'http:' || proto === 'https:') return location.origin;
  return 'http://127.0.0.1:9001';
}

function apiUrl(path: string): string {
  if (/^https?:\/\//i.test(path)) return path;
  return baseOrigin() + path;
}

const WRITE_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

export interface RequestOptions {
  /** 请求体（自动 JSON.stringify）；写方法即使不带 body 也带 JSON 头 */
  body?: unknown;
  /** 页面卸载时仍要发出的请求（boot-mark 上报用，同旧前端口径） */
  keepalive?: boolean;
  signal?: AbortSignal;
  cache?: RequestCache;
}

/**
 * 发请求并解析 JSON 响应。写方法统一带 `Content-Type: application/json`；
 * 非 2xx 抛 ApiError。`fetch` 只出现在本函数（含 getJSON/postJSON 等便捷包装）。
 */
export async function request<T>(method: string, path: string, opts: RequestOptions = {}): Promise<T> {
  const m = method.toUpperCase();
  const headers: Record<string, string> = {};
  if (WRITE_METHODS.has(m)) {
    // 无 body 的 POST/DELETE 也必须带头（内核 415 的硬契约），见文件头说明
    headers['Content-Type'] = 'application/json';
  }
  let body: string | undefined;
  if (opts.body !== undefined) body = JSON.stringify(opts.body);

  let res: Response;
  try {
    res = await fetch(apiUrl(path), {
      method: m,
      headers,
      body,
      keepalive: opts.keepalive,
      signal: opts.signal,
      cache: opts.cache,
    });
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err;
    throw new ApiError(0, path, t('err.core_disconnected', { msg: String(err) }));
  }
  if (!res.ok) {
    throw new ApiError(res.status, path, await responseMessage(res));
  }
  if (res.status === 204) return undefined as T;
  try {
    return (await res.json()) as T;
  } catch {
    throw new ApiError(res.status, path, t('err.invalid_json_response'));
  }
}

export const getJSON = <T>(path: string, opts: Omit<RequestOptions, 'body'> = {}): Promise<T> =>
  request<T>('GET', path, opts);

export const postJSON = <T>(path: string, body?: unknown, opts: RequestOptions = {}): Promise<T> =>
  request<T>('POST', path, { ...opts, body });

export const putJSON = <T>(path: string, body?: unknown, opts: RequestOptions = {}): Promise<T> =>
  request<T>('PUT', path, { ...opts, body });

export const patchJSON = <T>(path: string, body?: unknown, opts: RequestOptions = {}): Promise<T> =>
  request<T>('PATCH', path, { ...opts, body });

export const deleteJSON = <T>(path: string, opts: RequestOptions = {}): Promise<T> =>
  request<T>('DELETE', path, opts);
