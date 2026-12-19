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

  function formatShortcut(str) {
    if (!macFlag || !str) return str || '';
    const s = String(str).trim();
    if (!s) return s;
    return s.split(/\s*\/\s*/).map(formatOne).join(' / ');
  }

  function formatOne(part) {
    const tokens = part.split('+').map((t) => t.trim()).filter(Boolean);
    if (tokens.length === 0) return part;
    const mods = { ctrl: false, alt: false, shift: false, meta: false };
    const rest = [];
    for (const tk of tokens) {
      const low = tk.toLowerCase();
      if (low === 'ctrl' || low === 'control') mods.ctrl = true;
      else if (low === 'alt' || low === 'opt' || low === 'option') mods.alt = true;
      else if (low === 'shift') mods.shift = true;
      else if (low === 'cmd' || low === 'meta' || low === 'win') mods.meta = true;
      else rest.push(formatKeyToken(tk));
    }
    let prefix = '';
    if (mods.alt) prefix += '⌥';
    if (mods.shift) prefix += '⇧';
    if (mods.ctrl || mods.meta) prefix += '⌘';
    return prefix + rest.join('+');
  }

  function formatKeyToken(tk) {
    const low = tk.toLowerCase();
    if (low === 'del' || low === 'delete' || low === 'backspace') return '⌫';
    if (low === 'enter' || low === 'return') return '↩';
    if (low === 'esc' || low === 'escape') return '⎋';
    return tk;
  }

  window.QPLAT = {
    get isMac() { return macFlag; },
    setOS(osName) {
      if (osName === 'darwin') macFlag = true;
      else if (osName === 'windows' || osName === 'linux') macFlag = false;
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
    isMacShell() {
      return typeof window.__qingMacShell === 'object' && window.__qingMacShell !== null;
    },
  };
})();
