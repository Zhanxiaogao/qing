// ============================================================
// 统一「保存文件」出口（工单 #30；旧前端 settings_hotkeys.js 的
// qingSavedir / qingSetSavedir / qingBlobB64 / qingSaveFile / qingDownload /
// qingReveal 逐条移植，请求改走工单 #26 的请求封装——fetch 只允许出现在封装层）。
//
// 行为：桌面壳里弹系统「另存为」（默认系统「下载」文件夹，记住上次目录）；
// 没有桌面壳（无窗口内核 + 普通浏览器）→ /api/savefile 回 501 ⇒ 统一提示
// 「仅桌面版支持导出」。不再回退 <a download>（旧前端已废除：WebView2 里下载
// 不可控、会冒浏览器下载条）。保存成功后 toast 带「打开文件夹」（3 秒，单条）。
// ============================================================
import { ApiError, postJSON } from './api/http';
import { t } from './i18n.svelte';
import { probeNativeDialogs } from './native';
import { toast } from './ui/toast';

interface SavefileResp {
  ok?: boolean;
  path?: string;
  dir?: string;
  canceled?: boolean;
}

let savedirCache: string | null = null;

/** 上次保存目录（localStorage['qing.savedir']；进程内缓存，旧 qingSavedir 同款） */
function savedir(): string {
  if (savedirCache === null) {
    try {
      savedirCache = localStorage.getItem('qing.savedir') || '';
    } catch {
      savedirCache = '';
    }
  }
  return savedirCache;
}

function setSavedir(dir: string): void {
  if (!dir) return;
  savedirCache = dir;
  try {
    localStorage.setItem('qing.savedir', dir);
  } catch {
    /* 无 localStorage（隐私模式等）不影响保存本身 */
  }
}

/** Blob → base64：分块拼，别用 String.fromCharCode(...arr)（大文件会爆栈） */
async function blobB64(blob: Blob): Promise<string> {
  const buf = new Uint8Array(await blob.arrayBuffer());
  let s = '';
  const CH = 0x8000;
  for (let i = 0; i < buf.length; i += CH) {
    s += String.fromCharCode.apply(null, buf.subarray(i, i + CH) as unknown as number[]);
  }
  return btoa(s);
}

/** 在资源管理器中定位刚保存的文件（桌面壳钩子；旧 qingReveal 同款） */
export async function revealPath(path: string): Promise<void> {
  if (!path) return;
  try {
    await postJSON('/api/reveal', { path });
  } catch (e) {
    toast(t('common.open_folder_failed', { msg: (e instanceof Error && e.message) || String(e) }));
  }
}

export type QSaveStatus = 'ok' | 'cancel' | 'unsupported' | 'error';

let lastSaved = '';

/** 返回：'ok' | 'cancel' | 'unsupported' | 'error'（旧 qingSaveFile 同签名同语义） */
export async function saveFile(name: string, blob: Blob): Promise<QSaveStatus> {
  let j: SavefileResp;
  try {
    j = await postJSON<SavefileResp>('/api/savefile', {
      name,
      dir: savedir(),
      b64: await blobB64(blob),
    });
  } catch (e) {
    if (e instanceof ApiError) {
      if (e.status === 501) return 'unsupported'; // 无桌面壳
      toast(t('common.save_failed', { msg: e.message || `HTTP ${e.status}` }));
    }
    return 'error';
  }
  if (j && j.canceled) return 'cancel'; // 用户取消：静默
  if (j && j.dir) setSavedir(j.dir);
  lastSaved = (j && j.path) || '';
  if (lastSaved) {
    const canReveal = await probeNativeDialogs();
    toast(
      t('common.saved_to', { path: lastSaved }),
      canReveal
        ? {
            act: {
              label: t('common.show_in_folder'),
              onClick: () => {
                void revealPath(lastSaved);
              },
            },
          }
        : undefined,
    );
  }
  return 'ok';
}

/** 统一入口：导出 / 另存为都走它（旧 qingDownload 同款：无壳回退统一提示） */
export async function downloadFile(name: string, blob: Blob): Promise<QSaveStatus> {
  if (!(blob instanceof Blob)) blob = new Blob([blob]);
  const st = await saveFile(name, blob);
  if (st === 'unsupported') toast(t('common.desktop_only_export'));
  return st;
}
