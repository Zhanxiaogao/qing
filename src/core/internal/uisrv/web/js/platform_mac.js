(function () {
  'use strict';
  let macFlag = false;
  try {
    const plat = (typeof navigator !== 'undefined' && (navigator.platform || navigator.userAgent)) || '';
    macFlag = /Mac|iPhone|iPad|iPod/i.test(plat);
  } catch (_) {}

  function eventKey(e) {
    if (!e) return '';
    if (e.altKey && typeof e.code === 'string') {
      const mKey = /^Key([A-Z])$/.exec(e.code);
      if (mKey) return mKey[1].toLowerCase();
      const mDig = /^Digit([0-9])$/.exec(e.code);
      if (mDig) return mDig[1];
    }
    return String(e.key || '').toLowerCase();
  }

  const MAC_SEP = '\u2009';
  const SC_CHORD_RE = /(?:(?:Ctrl|Control|Alt|Opt|Option|Shift|Cmd|Meta|Win)\+)+(?:Enter|Return|Escape|Esc|Backspace|Delete|Del|Space|Tab|F(?:1[0-2]|[1-9])|[A-Za-z0-9]|[+\-=[\]\\/.,;↑↓←→])/gi;
  const SC_SINGLE_RE = /\b(Enter|Return|Escape|Esc|Backspace|Delete|Del)\b/g;

  function syncPlatClass() {
    if (typeof document !== 'undefined' && document.documentElement) {
      document.documentElement.classList.toggle('plat-mac', macFlag);
    }
  }

  function formatShortcut(str) {
    if (!macFlag || !str) return str || '';
    const s = String(str).trim();
    if (!s) return s;
    if (/[⌃⌥⇧⌘]/.test(s) && !/(?:^|[\s+/(（])(?:ctrl|control|alt|opt|option|shift|cmd|meta|win)\s*\+/i.test(s)) {
      return s;
    }
    return s.split(/\s+\/\s+/).map(formatOne).join(' / ');
  }

  function formatOne(part) {
    const trimmed = String(part).trim();
    if (!trimmed) return trimmed;
    const mods = { ctrl: false, alt: false, shift: false, meta: false };
    let s = trimmed;
    while (s.length) {
      const m = /^(ctrl|control|alt|opt|option|shift|cmd|meta|win)\s*\+\s*/i.exec(s);
      if (!m) break;
      const low = m[1].toLowerCase();
      if (low === 'ctrl' || low === 'control') mods.ctrl = true;
      else if (low === 'alt' || low === 'opt' || low === 'option') mods.alt = true;
      else if (low === 'shift') mods.shift = true;
      else if (low === 'cmd' || low === 'meta' || low === 'win') mods.meta = true;
      s = s.slice(m[0].length);
    }
    const syms = [];
    if (mods.alt) syms.push('⌥');
    if (mods.shift) syms.push('⇧');
    if (mods.ctrl || mods.meta) syms.push('⌘');
    if (s) syms.push(formatKeyToken(s));
    return syms.join(MAC_SEP);
  }

  function formatKeyToken(tk) {
    const low = tk.toLowerCase();
    if (low === 'del' || low === 'delete' || low === 'backspace') return '⌫';
    if (low === 'enter' || low === 'return') return '↩';
    if (low === 'esc' || low === 'escape') return '⎋';
    return tk;
  }

  function hasShortcutHint(text) {
    if (!text) return false;
    SC_CHORD_RE.lastIndex = 0;
    if (SC_CHORD_RE.test(text)) return true;
    SC_SINGLE_RE.lastIndex = 0;
    return SC_SINGLE_RE.test(text);
  }

  function formatShortcutText(text) {
    if (!macFlag || !text) return text || '';
    const out = String(text).replace(SC_CHORD_RE, (m) => formatOne(m));
    return out.replace(SC_SINGLE_RE, (m) => formatKeyToken(m));
  }

  function localizeStaticShortcuts(root, opts) {
    if (typeof document === 'undefined') return;
    const refreshRaw = !!(opts && opts.refreshRaw);
    const scope = (root && typeof root.querySelectorAll === 'function') ? root : document;
    scope.querySelectorAll('[title]').forEach((el) => {
      if (refreshRaw || el.dataset.rawTitle === undefined) {
        const cur = el.getAttribute('title') || '';
        if (!hasShortcutHint(cur)) {
          if (refreshRaw) delete el.dataset.rawTitle;
          return;
        }
        el.dataset.rawTitle = cur;
      }
      const raw = el.dataset.rawTitle;
      el.setAttribute('title', macFlag ? formatShortcutText(raw) : raw);
    });
    scope.querySelectorAll('[placeholder]').forEach((el) => {
      if (refreshRaw || el.dataset.rawPlaceholder === undefined) {
        const cur = el.getAttribute('placeholder') || '';
        if (!hasShortcutHint(cur)) {
          if (refreshRaw) delete el.dataset.rawPlaceholder;
          return;
        }
        el.dataset.rawPlaceholder = cur;
      }
      const raw = el.dataset.rawPlaceholder;
      el.setAttribute('placeholder', macFlag ? formatShortcutText(raw) : raw);
    });
    scope.querySelectorAll('[data-tip]').forEach((el) => {
      if (refreshRaw || el.dataset.rawTip === undefined) {
        const cur = el.getAttribute('data-tip') || '';
        if (!hasShortcutHint(cur)) {
          if (refreshRaw) delete el.dataset.rawTip;
          return;
        }
        el.dataset.rawTip = cur;
      }
      const raw = el.dataset.rawTip;
      el.setAttribute('data-tip', macFlag ? formatShortcutText(raw) : raw);
    });
    scope.querySelectorAll('[data-sc-text]').forEach((el) => {
      if (refreshRaw || el.dataset.rawScText === undefined) el.dataset.rawScText = el.textContent || '';
      const raw = el.dataset.rawScText;
      el.textContent = macFlag ? formatShortcutText(raw) : raw;
    });
    scope.querySelectorAll('[data-sc-key], [data-sc-keys] b').forEach((el) => {
      if (refreshRaw || el.dataset.rawScKey === undefined) el.dataset.rawScKey = el.textContent || '';
      const raw = el.dataset.rawScKey;
      el.textContent = macFlag ? formatShortcut(raw) : raw;
    });
  }

  window.QPLAT = {
    get isMac() { return macFlag; },
    macSep: MAC_SEP,
    setOS(osName) {
      if (osName === 'darwin') macFlag = true;
      else if (osName === 'windows' || osName === 'linux') macFlag = false;
      syncPlatClass();
      if (typeof document !== 'undefined' && document.readyState !== 'loading') {
        localizeStaticShortcuts(document);
      }
      if (window.QSC && typeof QSC.syncHints === 'function') {
        try { QSC.syncHints(); } catch (_) {}
      }
      if (typeof window.renderScTable === 'function' && typeof document !== 'undefined' && document.getElementById('scList')) {
        try { window.renderScTable(); } catch (_) {}
      }
    },
    modKey(e) {
      return !!(e && (e.metaKey || e.ctrlKey));
    },
    eventKey: eventKey,
    isDeleteKey(e) {
      if (!e) return false;
      return e.key === 'Delete' || (macFlag && e.key === 'Backspace');
    },
    formatShortcut: formatShortcut,
    formatShortcutText: formatShortcutText,
    localizeStaticShortcuts: localizeStaticShortcuts,
    isMacShell() {
      return typeof window.__qingMacShell === 'object' && window.__qingMacShell !== null;
    },
  };

  if (typeof document !== 'undefined') {
    syncPlatClass();
    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', () => {
        syncPlatClass();
        localizeStaticShortcuts(document);
      }, { once: true });
    } else {
      localizeStaticShortcuts(document);
    }
  }
})();
