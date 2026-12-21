// 主窗口统一快捷键注册表、冲突检测、动态文案联动与分发器。
// 真源在后端 /api/listui (shortcuts)，localStorage 作首屏同步缓存并负责跨窗口即时通知。
(function(){
  'use strict';

  const SC_MAP_KEY = 'qing.shortcuts.v2';
  const SC_LEGACY_KEY = 'qing.shortcut';
  const SC_HL_LEGACY_KEY = 'qing.shortcut.highlight';

  const CATEGORIES = [
    { id:'all',       get label(){ return QI18N.t('qsc.cat_all'); },       icon:'ic_bar_shortcut' },
    { id:'general',   get label(){ return QI18N.t('qsc.cat_general'); },   icon:'ic_tab_settings' },
    { id:'file',      get label(){ return QI18N.t('qsc.cat_file'); },      icon:'ic_tab_history' },
    { id:'debug',     get label(){ return QI18N.t('qsc.cat_debug'); },     icon:'ic_capture_breakpoint' },
    { id:'flow',      get label(){ return QI18N.t('qsc.cat_flow'); },      icon:'ui_search' },
    { id:'highlight', get label(){ return QI18N.t('qsc.cat_highlight'); }, icon:'ic_theme_day' },
  ];

  const SHIFTED_ALIAS = {
    '{':'[', '}':']', '+':'=', '_':'-',
    '!':'1', '@':'2', '#':'3', '$':'4', '%':'5',
    '^':'6', '&':'7', '*':'8', '(':'9', ')':'0',
    '<':',', '>':'.', '?':'/', ':':';', '"':"'", '~':'`', '|':'\\',
  };

  const CODE_KEY_MAP = {
    Minus:'-', Equal:'=', BracketLeft:'[', BracketRight:']',
    Slash:'/', Backslash:'\\', Comma:',', Period:'.',
    Semicolon:';', Quote:"'", Backquote:'`', Space:'Space',
  };

  const KEY_DISPLAY = {
    ArrowLeft:'←', ArrowRight:'→', ArrowUp:'↑', ArrowDown:'↓',
    Space:'Space', Enter:'Enter', Escape:'Esc', Delete:'Del',
    Backspace:'Backspace', Tab:'Tab', Home:'Home', End:'End',
    PageUp:'PgUp', PageDown:'PgDn',
  };

  const EMPTY_BIND = () => ({ ctrl:false, shift:false, alt:false, meta:false, key:'' });
  const B = (key, opts) => {
    const o = opts || {};
    return { ctrl:!!o.ctrl, shift:!!o.shift, alt:!!o.alt, meta:!!o.meta, key: normKeyName(key) };
  };
  const C   = (k) => B(k, { ctrl:true });
  const CS  = (k) => B(k, { ctrl:true, shift:true });
  const CA  = (k) => B(k, { ctrl:true, alt:true });
  const CSA = (k) => B(k, { ctrl:true, shift:true, alt:true });
  const A   = (k) => B(k, { alt:true });
  const AS  = (k) => B(k, { alt:true, shift:true });
  const F   = (k) => B(k, {});

  function normKeyName(k){
    if(k == null || k === '') return '';
    const s = String(k);
    if(s === ' ' || s === 'Spacebar' || s.toLowerCase() === 'space') return 'Space';
    if(/^F([1-9]|1[0-2])$/i.test(s)) return s.toUpperCase();
    if(s === 'Esc') return 'Escape';
    if(s === 'Del') return 'Delete';
    if(s.length === 1) return s.toLowerCase();
    return s;
  }

  function eventToKey(e){
    if(!e) return '';
    const k = e.key || '';
    if(k === 'Control' || k === 'Shift' || k === 'Alt' || k === 'Meta') return '';
    if(k === ' ' || k === 'Spacebar') return 'Space';
    if(/^F([1-9]|1[0-2])$/i.test(k)) return k.toUpperCase();
    if(e.code && typeof e.code === 'string'){
      const mKey = /^Key([A-Z])$/.exec(e.code);
      if(mKey) return mKey[1].toLowerCase();
      const mDig = /^Digit([0-9])$/.exec(e.code);
      if(mDig) return mDig[1];
      if(CODE_KEY_MAP[e.code]) return CODE_KEY_MAP[e.code];
    }
    if(e.altKey && window.QPLAT && typeof QPLAT.eventKey === 'function'){
      const pk = QPLAT.eventKey(e);
      if(pk && pk.length === 1) return pk.toLowerCase();
    }
    if(k.length === 1){
      if(e.shiftKey && SHIFTED_ALIAS[k]) return SHIFTED_ALIAS[k];
      return k.toLowerCase();
    }
    return normKeyName(k);
  }

  function normBindObj(o){
    if(!o || typeof o !== 'object') return null;
    const key = normKeyName(o.key);
    if(!key) return EMPTY_BIND();
    const out = { ctrl:!!o.ctrl, shift:!!o.shift, alt:!!o.alt, meta:!!o.meta, key };
    if(out.ctrl && o.rawCtrl === true) out.rawCtrl = true;
    return out;
  }

  function bindSig(b){
    if(!b || !b.key) return '';
    const rc = (isMacOS() && b.ctrl && b.rawCtrl === true) ? 'RC' : '';
    return [b.ctrl?'C':'', rc, b.alt?'A':'', b.shift?'S':'', b.meta?'M':'', normKeyName(b.key)].join(':');
  }

  function bindEquals(a, b){
    return bindSig(a) === bindSig(b);
  }

  function isMacOS(){
    return !!(window.QPLAT && QPLAT.isMac);
  }

  function formatBindPlain(b){
    if(!b || !b.key) return '';
    const parts = [];
    if(b.ctrl) parts.push('Ctrl');
    if(b.alt) parts.push('Alt');
    if(b.shift) parts.push('Shift');
    if(b.meta) parts.push('Win');
    const disp = KEY_DISPLAY[b.key] || (b.key.length === 1 ? b.key.toUpperCase() : b.key);
    parts.push(disp);
    return parts.join('+');
  }

  function formatBind(b){
    if(!b || !b.key) return '';
    if(isMacOS()){
      const sep = (window.QPLAT && QPLAT.macSep) || '\u2009';
      const syms = [];
      if(b.ctrl && b.rawCtrl === true) syms.push('⌃');
      if(b.alt) syms.push('⌥');
      if(b.shift) syms.push('⇧');
      if(b.meta || (b.ctrl && b.rawCtrl !== true)) syms.push('⌘');
      let disp = KEY_DISPLAY[b.key] || (b.key.length === 1 ? b.key.toUpperCase() : b.key);
      if(window.QPLAT && typeof QPLAT.formatShortcut === 'function') disp = QPLAT.formatShortcut(disp);
      syms.push(disp);
      return syms.join(sep);
    }
    return formatBindPlain(b);
  }

  function isFuncKey(key){
    return /^F([1-9]|1[0-2])$/.test(key || '');
  }

  function captureRunning(){
    const pill = document.getElementById('capturePill');
    return !!(pill && !pill.classList.contains('paused'));
  }

  function toggleRuleAdd(kindKey, fnOpen, storageKey, val){
    try{ localStorage.setItem(storageKey, val || String(Date.now())); }catch(e){}
    if(typeof fnOpen === 'function') fnOpen();
    else if(typeof toast === 'function') toast(QI18N.t('qsc.no_standalone_win', { kind: QI18N.t(kindKey) }));
  }

  function runSelectedFlow(singleOnly, fn){
    const fs = (typeof selectedVisibleFlows === 'function')
      ? selectedVisibleFlows()
      : ((typeof curFlow === 'function' && curFlow()) ? [curFlow()] : []);
    if(!fs.length){
      if(typeof toast === 'function') toast(QI18N.t('qsc.pick_one_flow'));
      return;
    }
    if(singleOnly && fs.length > 1){
      if(typeof toast === 'function') toast(QI18N.t('qsc.single_flow_only'));
      return;
    }
    fn(fs);
  }

  async function toggleBookmarkByKey(){
    runSelectedFlow(false, async (fs) => {
      if(typeof flowHost !== 'function' || typeof isHostBookmarked !== 'function') return;
      if(fs.length > 1){
        const hosts = (typeof uniqueFlowHosts === 'function') ? uniqueFlowHosts(fs) : [];
        if(!hosts.length){ toast(QI18N.t('qsc.no_hosts_multi')); return; }
        const allBm = hosts.every(h => isHostBookmarked(h));
        if(allBm){
          hosts.forEach(h => removeBookmark(h));
        }else{
          hosts.forEach(h => { if(!isHostBookmarked(h)) addBookmark(h, workTree.active.bm); });
        }
        renderList(); renderWorkbench();
        return;
      }
      const f = fs[0];
      const host = flowHost(f);
      if(!host){ toast(QI18N.t('qsc.no_host')); return; }
      if(isHostBookmarked(host)){
        removeBookmark(host);
        renderList(); renderWorkbench();
        return;
      }
      const d = await openNameDialog({ title: QI18N.t('qsc.new_bm_title'), label: QI18N.t('fx.bookmark_label'), placeholder:'qing.com', value: host });
      if(!d) return;
      addBookmark(d, workTree.active.bm);
      renderList(); renderWorkbench();
    });
  }

  async function editRemarkByKey(){
    if(typeof flowMetaTarget !== 'function' || typeof openNameDialog !== 'function' || typeof applyFlowMeta !== 'function') return;
    const metaTarget = flowMetaTarget();
    if(!metaTarget || !metaTarget.flows || !metaTarget.flows.length){
      if(typeof toast === 'function') toast(QI18N.t('qsc.pick_one_flow'));
      return;
    }
    const isMulti = metaTarget.flows.length > 1;
    const sameRemark = isMulti && metaTarget.flows.every(x => (x.remark || '') === (metaTarget.flows[0].remark || ''));
    const v = await openNameDialog({
      title: isMulti ? QI18N.t('qsc.batch_remark_title') : QI18N.t('fl.find_note'),
      label: QI18N.t('fl.find_note'),
      optional: true,
      placeholder: isMulti ? QI18N.t('qsc.batch_remark_ph', { n: metaTarget.flows.length }) : QI18N.t('qsc.single_remark_ph'),
      value: isMulti ? (sameRemark ? (metaTarget.flows[0].remark || '') : '') : (metaTarget.flows[0].remark || ''),
    });
    if(v === null) return;
    const ok = await applyFlowMeta({ remark: v }, metaTarget);
    if(ok && isMulti) toast(v ? QI18N.t('qsc.batch_remark_set', { n: metaTarget.flows.length }) : QI18N.t('qsc.batch_remark_cleared', { n: metaTarget.flows.length }));
  }

  async function markReadByKey(){
    if(typeof flowMetaTarget !== 'function' || typeof applyFlowMeta !== 'function') return;
    const metaTarget = flowMetaTarget();
    if(!metaTarget || !metaTarget.flows || !metaTarget.flows.length){
      if(typeof toast === 'function') toast(QI18N.t('qsc.pick_one_flow'));
      return;
    }
    const allRead = metaTarget.flows.every(x => !!x.read);
    await applyFlowMeta({ read: !allRead }, metaTarget);
  }

  function openUrlViewDialog(){
    const fs = (typeof selectedVisibleFlows === 'function')
      ? selectedVisibleFlows()
      : ((typeof curFlow === 'function' && curFlow()) ? [curFlow()] : []);
    const f = fs[0];
    if(!f){
      if(typeof toast === 'function') toast(QI18N.t('qsc.pick_one_flow'));
      return;
    }
    const rawUrl = ((typeof flowURL === 'function') ? flowURL(f) : '') || f.url || '';
    if(!rawUrl){
      if(typeof toast === 'function') toast(QI18N.t('qsc.no_url'));
      return;
    }
    const dlg = document.getElementById('urlViewDlg');
    const ov = document.getElementById('urlViewDlgOverlay');
    if(!dlg || !ov) return;

    const textEl = document.getElementById('urlViewText');
    const metaEl = document.getElementById('urlViewMeta');
    const paramsEl = document.getElementById('urlViewParams');
    const paramsBox = document.getElementById('urlViewParamsWrap');
    if(textEl) textEl.value = rawUrl;
    if(metaEl){
      const m = f.method || '';
      const st = f.statusCode != null ? String(f.statusCode) : '';
      metaEl.textContent = [m, st, QI18N.t('qsc.url_chars', { n: rawUrl.length })].filter(Boolean).join(' · ');
    }
    if(paramsEl && paramsBox){
      let rows = [];
      try{
        const u = new URL(rawUrl);
        u.searchParams.forEach((v, k) => rows.push([k, v]));
      }catch(e){}
      if(rows.length){
        paramsBox.hidden = false;
        paramsEl.innerHTML = rows.map(([k, v]) =>
          '<div class="uv-row"><span class="uv-k">' + esc(k) + '</span><span class="uv-v">' + esc(v) + '</span></div>'
        ).join('');
      }else{
        paramsBox.hidden = true;
        paramsEl.innerHTML = '';
      }
    }
    if(!dlg._uvBound){
      dlg._uvBound = true;
      const close = () => closeUrlViewDialog();
      const c1 = document.getElementById('urlViewClose');
      const c2 = document.getElementById('urlViewDone');
      const cp = document.getElementById('urlViewCopy');
      if(c1) c1.onclick = close;
      if(c2) c2.onclick = close;
      if(ov) ov.onclick = close;
      if(cp){
        cp.onclick = () => {
          const val = (document.getElementById('urlViewText') || {}).value || '';
          if(!val) return;
          if(typeof qCopyText === 'function') qCopyText(val, QI18N.t('qsc.copied_full_url'));
          else if(typeof copyText === 'function') copyText(val, QI18N.t('qsc.copied_full_url'));
        };
      }
      if(window.LAYER && LAYER.regEsc){
        LAYER.regEsc({
          id: 'urlViewDlg',
          priority: 93,
          isOpen: () => {
            const d = document.getElementById('urlViewDlg');
            return !!(d && d.classList.contains('show'));
          },
          onEscape: close,
        });
      }
    }
    dlg.classList.add('show');
    ov.classList.add('show');
    setTimeout(() => {
      if(textEl){ try{ textEl.focus(); textEl.select(); }catch(e){} }
    }, 0);
  }

  function closeUrlViewDialog(){
    const dlg = document.getElementById('urlViewDlg');
    const ov = document.getElementById('urlViewDlgOverlay');
    if(dlg) dlg.classList.remove('show');
    if(ov) ov.classList.remove('show');
  }

  function ruleEntry(id, ruleKey, kind, def, run){
    return {
      id,
      cat: 'debug',
      get label(){
        const rule = QI18N.t(ruleKey);
        if(kind === 'toggle') return QI18N.t('qsc.e.rule_toggle_l', { rule: rule });
        if(kind === 'add') return QI18N.t('qsc.e.rule_add_l', { rule: rule });
        return QI18N.t('qsc.e.rule_manage_l', { rule: rule });
      },
      get desc(){
        const rule = QI18N.t(ruleKey);
        if(kind === 'toggle') return QI18N.t('qsc.e.rule_toggle_d', { rule: rule });
        if(kind === 'add') return QI18N.t('qsc.e.rule_add_d', { rule: rule });
        return QI18N.t('qsc.e.rule_manage_d', { rule: rule });
      },
      def,
      run,
    };
  }

  function tabNEntry(n){
    return {
      id: 'tab.' + n,
      cat: 'file',
      get label(){ return QI18N.t('qsc.e.tab_n_l', { n: n }); },
      get desc(){ return QI18N.t('qsc.e.tab_n_d'); },
      def: C(String(n)),
      run: () => listTabByIndex(n - 1),
    };
  }

  function hlColorEntry(id, colorKey, hlVal, hlKey){
    return {
      id,
      cat: 'highlight',
      get label(){ return QI18N.t('qsc.e.hl_color_l', { color: QI18N.t(colorKey) }); },
      get desc(){ return QI18N.t('qsc.e.hl_color_d', { color: QI18N.t(colorKey) }); },
      def: A(hlKey),
      hlVal,
      hlKey,
      run: () => { if(typeof applyFlowMeta === 'function') applyFlowMeta({ highlight: hlVal }); },
    };
  }

  // 主窗口全量快捷键清单（顺序决定 /shortcuts 列表默认展示顺序）
  const ENTRIES = [
    // ── 通用与窗口 ──
    { id:'tools.palette',   cat:'general', get label(){ return QI18N.t('qsc.e.tools_palette_l'); }, get desc(){ return QI18N.t('qsc.e.tools_palette_d'); }, def:CS('p'), run:()=>openCommandPalette() },
    { id:'app.settings',    cat:'general', get label(){ return QI18N.t('qsc.e.app_settings_l'); },  get desc(){ return QI18N.t('qsc.e.app_settings_d'); },  def:EMPTY_BIND(), run:()=>{ if(typeof openSettingsWindowIfSupported==='function') openSettingsWindowIfSupported(); } },
    { id:'view.quickbar',   cat:'general', get label(){ return QI18N.t('qsc.e.view_quickbar_l'); }, get desc(){ return QI18N.t('qsc.e.view_quickbar_d'); }, def:EMPTY_BIND(), run:()=>{ if(typeof openQuickBarDlg==='function') openQuickBarDlg(); } },
    { id:'view.shortcuts',  cat:'general', get label(){ return QI18N.t('qsc.e.view_shortcuts_l'); },get desc(){ return QI18N.t('qsc.e.view_shortcuts_d'); },def:EMPTY_BIND(), run:()=>{ if(typeof openShortcutDrawer==='function') openShortcutDrawer(); } },
    { id:'view.sidebar',    cat:'general', get label(){ return QI18N.t('qsc.e.view_sidebar_l'); },  get desc(){ return QI18N.t('qsc.e.view_sidebar_d'); },  def:CS('['), run:()=>toggleSideBar() },
    { id:'view.layout',     cat:'general', get label(){ return QI18N.t('qsc.e.view_layout_l'); },   get desc(){ return QI18N.t('qsc.e.view_layout_d'); },   def:CS(']'), run:()=>{ if(typeof applyLayout==='function' && typeof state!=='undefined') applyLayout(state.layout==='horizontal' ? 'vertical' : 'horizontal', true); } },
    { id:'view.zen',        cat:'general', get label(){ return QI18N.t('qsc.e.view_zen_l'); },      get desc(){ return QI18N.t('qsc.e.view_zen_d'); },      def:F('F11'), allowInInput:true, allowInDlg:true, run:()=>{ if(typeof toggleZenMode==='function') toggleZenMode(); } },
    { id:'view.zoomIn',     cat:'general', get label(){ return QI18N.t('qsc.e.view_zoomin_l'); },   get desc(){ return QI18N.t('qsc.e.view_zoomin_d'); },   def:C('='), allowInDlg:true, altMatch:[CS('=')], run:()=>zoomStep(1) },
    { id:'view.zoomOut',    cat:'general', get label(){ return QI18N.t('qsc.e.view_zoomout_l'); },  get desc(){ return QI18N.t('qsc.e.view_zoomout_d'); },  def:C('-'), allowInDlg:true, run:()=>zoomStep(-1) },
    { id:'view.zoomReset',  cat:'general', get label(){ return QI18N.t('qsc.e.view_zoomrst_l'); },  get desc(){ return QI18N.t('qsc.e.view_zoomrst_d'); },  def:C('0'), allowInDlg:true, run:()=>zoomReset() },
    { id:'view.workbench',  cat:'general', get label(){ return QI18N.t('menu.view.workbench'); },   get desc(){ return QI18N.t('qsc.e.view_wb_d'); },       def:F('F1'), allowInDlg:true, run:()=>switchToolRail('workbench') },
    { id:'view.collections',cat:'general', get label(){ return QI18N.t('menu.view.collections'); }, get desc(){ return QI18N.t('qsc.e.view_coll_d'); },     def:F('F2'), allowInDlg:true, run:()=>toggleCollectionsPane() },
    { id:'view.envs',       cat:'general', get label(){ return QI18N.t('menu.view.envs'); },        get desc(){ return QI18N.t('qsc.e.view_envs_d'); },     def:F('F3'), allowInDlg:true, run:()=>toggleEnvsPane() },
    { id:'view.history',    cat:'general', get label(){ return QI18N.t('menu.view.history'); },     get desc(){ return QI18N.t('qsc.e.view_hist_d'); },     def:F('F4'), allowInDlg:true, run:()=>toggleHistoryPane() },
    { id:'view.devices',    cat:'general', get label(){ return QI18N.t('menu.view.devices'); },     get desc(){ return QI18N.t('qsc.e.view_dev_d'); },      def:F('F5'), allowInDlg:true, run:()=>toast(QI18N.t('qsc.no_device_pane')) },
    { id:'view.toolbox',    cat:'general', get label(){ return QI18N.t('menu.view.toolbox'); },     get desc(){ return QI18N.t('qsc.e.view_tb_d'); },       def:F('F6'), allowInDlg:true, run:()=>openToolWindow('codec') },
    { id:'tools.terminal',  cat:'general', get label(){ return QI18N.t('menu.tools.terminal'); },   get desc(){ return QI18N.t('qsc.e.tools_term_d'); },    def:A('t'), run:()=>openToolWindow('terminal') },
    { id:'tools.grpc',      cat:'general', get label(){ return QI18N.t('qsc.tools_grpc'); },        get desc(){ return QI18N.t('qb.grpc_desc'); },          def:EMPTY_BIND(), run:()=>openToolWindow('grpc') },
    { id:'tools.protobuf',  cat:'general', get label(){ return QI18N.t('qsc.tools_protobuf'); },    get desc(){ return QI18N.t('qb.pb_desc'); },            def:EMPTY_BIND(), run:()=>openToolWindow('protobuf') },
    { id:'tools.scriptEnv', cat:'general', get label(){ return QI18N.t('menu.tools.script_env'); }, get desc(){ return QI18N.t('qsc.e.tools_scenv_d'); },   def:EMPTY_BIND(), run:()=>openScriptEnvDialog() },
    { id:'tools.mcp',       cat:'general', get label(){ return QI18N.t('qsc.e.tools_mcp_l'); },     get desc(){ return QI18N.t('qsc.e.tools_mcp_d'); },     def:EMPTY_BIND(), run:()=>openMcpWin() },
    { id:'tools.curlOpt',   cat:'general', get label(){ return QI18N.t('menu.tools.curl_opt'); },   get desc(){ return QI18N.t('qsc.e.tools_curl_d'); },    def:EMPTY_BIND(), run:()=>openToolWindow('curlopt') },
    { id:'tools.tokens',    cat:'general', get label(){ return QI18N.t('menu.tools.token'); },      get desc(){ return QI18N.t('qsc.e.tools_tok_d'); },     def:EMPTY_BIND(), run:()=>{ if(typeof window.openAISettingsModal==='function') window.openAISettingsModal('mcp'); else toast(QI18N.t('qsc.no_token_settings')); } },
    { id:'tools.qrcode',    cat:'general', get label(){ return QI18N.t('qsc.e.tools_qr_l'); },      get desc(){ return QI18N.t('qsc.e.tools_qr_d'); },      def:EMPTY_BIND(), run:()=>openQRWindow() },
    { id:'tools.ipquery',   cat:'general', get label(){ return QI18N.t('menu.tools.ipquery'); },    get desc(){ return QI18N.t('qsc.e.tools_ip_d'); },      def:EMPTY_BIND(), run:()=>openToolWindow('ipquery') },
    { id:'tools.timestamp', cat:'general', get label(){ return QI18N.t('qsc.e.tools_ts_l'); },      get desc(){ return QI18N.t('qsc.e.tools_ts_d'); },      def:EMPTY_BIND(), run:()=>openToolWindow('devtools', 'ts') },
    { id:'tools.uuid',      cat:'general', get label(){ return QI18N.t('qsc.e.tools_uuid_l'); },    get desc(){ return QI18N.t('qsc.e.tools_uuid_d'); },    def:EMPTY_BIND(), run:()=>openToolWindow('devtools', 'uuid') },
    { id:'tools.regex',     cat:'general', get label(){ return QI18N.t('qsc.e.tools_re_l'); },      get desc(){ return QI18N.t('qsc.e.tools_re_d'); },      def:EMPTY_BIND(), run:()=>openToolWindow('devtools', 'regex') },
    { id:'help.feedback',   cat:'general', get label(){ return QI18N.t('menu.help.feedback'); },    get desc(){ return QI18N.t('qsc.e.help_fb_d'); },       def:EMPTY_BIND(), run:()=>openFeedbackPage() },
    { id:'help.about',      cat:'general', get label(){ return QI18N.t('menu.help.about'); },       get desc(){ return QI18N.t('qsc.e.help_about_d'); },    def:EMPTY_BIND(), run:()=>openAboutDialog() },
    { id:'help.update',     cat:'general', get label(){ return QI18N.t('qsc.e.help_upd_l'); },      get desc(){ return QI18N.t('qsc.e.help_upd_d'); },      def:EMPTY_BIND(), run:()=>openUpdateCheckDialog() },
    { id:'app.quit',        cat:'general', get label(){ return QI18N.t('menu.file.quit'); },        get desc(){ return QI18N.t('qsc.e.app_quit_d'); },      def:EMPTY_BIND(), run:()=>{ if(typeof window.winClose==='function') window.winClose(); else toast(QI18N.t('qsc.close_window_manual')); } },

    // ── 文件与标签 ──
    { id:'file.newHttp',       cat:'file', get label(){ return QI18N.t('menu.file.new_http'); },       get desc(){ return QI18N.t('qsc.e.file_newhttp_d'); },  def:C('t'), run:()=>openNewRequest('http') },
    { id:'file.newWs',         cat:'file', get label(){ return QI18N.t('menu.file.new_ws'); },         get desc(){ return QI18N.t('qsc.e.file_newws_d'); },    def:CS('t'), run:()=>openNewRequest('ws') },
    { id:'file.newRaw',        cat:'file', get label(){ return QI18N.t('menu.file.new_raw'); },        get desc(){ return QI18N.t('qsc.e.file_newraw_d'); },   def:EMPTY_BIND(), run:()=>openNewRequest('raw') },
    { id:'file.open',          cat:'file', get label(){ return QI18N.t('menu.file.open'); },           get desc(){ return QI18N.t('qsc.e.file_open_d'); },     def:C('o'), run:()=>openFileDialog() },
    { id:'file.openClipboard', cat:'file', get label(){ return QI18N.t('menu.file.open_clip'); },      get desc(){ return QI18N.t('qsc.e.file_clip_d'); },     def:CS('o'), run:()=>openFromClipboard() },
    { id:'file.closeTab',      cat:'file', get label(){ return QI18N.t('qsc.e.file_close_l'); },       get desc(){ return QI18N.t('qsc.e.file_close_d'); },    def:C('w'), run:()=>closeCurrentTab() },
    { id:'file.closeAllTabs',  cat:'file', get label(){ return QI18N.t('menu.file.close_all_tabs'); }, get desc(){ return QI18N.t('qsc.e.file_closeall_d'); }, def:CS('w'), run:()=>closeAllTabs() },
    { id:'tab.prev',           cat:'file', get label(){ return QI18N.t('qsc.e.tab_prev_l'); },         get desc(){ return QI18N.t('qsc.e.tab_prev_d'); },      def:C('['), run:()=>listTabStep(-1) },
    { id:'tab.next',           cat:'file', get label(){ return QI18N.t('qsc.e.tab_next_l'); },         get desc(){ return QI18N.t('qsc.e.tab_next_d'); },      def:C(']'), run:()=>listTabStep(1) },
    { id:'tab.prevAlt',        cat:'file', get label(){ return QI18N.t('qsc.e.tab_prevalt_l'); },      get desc(){ return QI18N.t('qsc.e.tab_prevalt_d'); },   def:A('ArrowLeft'), run:()=>listTabStep(-1) },
    { id:'tab.nextAlt',        cat:'file', get label(){ return QI18N.t('qsc.e.tab_nextalt_l'); },      get desc(){ return QI18N.t('qsc.e.tab_nextalt_d'); },   def:A('ArrowRight'), run:()=>listTabStep(1) },
    { id:'tab.back',           cat:'file', get label(){ return QI18N.t('qsc.e.tab_back_l'); },         get desc(){ return QI18N.t('qsc.e.tab_back_d'); },      def:AS('ArrowLeft'), run:()=>listTabBack() },
    { id:'tab.last',           cat:'file', get label(){ return QI18N.t('qsc.e.tab_last_l'); },         get desc(){ return QI18N.t('qsc.e.tab_last_d'); },      def:AS('ArrowRight'), run:()=>listTabByIndex(-1) },
    tabNEntry(1), tabNEntry(2), tabNEntry(3), tabNEntry(4), tabNEntry(5),
    tabNEntry(6), tabNEntry(7), tabNEntry(8), tabNEntry(9),

    // ── 调试与规则 ──
    { id:'debug.capture',         cat:'debug', get label(){ return QI18N.t('qsc.e.dbg_cap_l'); },      get desc(){ return QI18N.t('qsc.e.dbg_cap_d'); },      def:C('g'), run:()=>{ if(typeof setCapturing==='function') setCapturing(!captureRunning()); } },
    { id:'flows.clear',           cat:'debug', get label(){ return QI18N.t('qsc.e.flows_clr_l'); },    get desc(){ return QI18N.t('qsc.e.flows_clr_d'); },    def:CS('r'), run:()=>{ if(typeof doClearFlows==='function') doClearFlows(); } },
    { id:'proxy.sysproxy',        cat:'debug', get label(){ return QI18N.t('qsc.e.proxy_sys_l'); },    get desc(){ return QI18N.t('qsc.e.proxy_sys_d'); },    def:F('F12'), allowInDlg:true, run:()=>{ if(typeof setSystemProxy==='function') setSystemProxy(!sysProxyOn); } },
    { id:'proxy.autoDebug',       cat:'debug', get label(){ return QI18N.t('qsc.e.proxy_auto_l'); },   get desc(){ return QI18N.t('qsc.e.proxy_auto_d'); },   def:EMPTY_BIND(), run:()=>{ if(typeof toggleAutoDebug==='function') toggleAutoDebug(); } },
    { id:'proxy.port',            cat:'debug', get label(){ return QI18N.t('menu.proxy.edit_port'); }, get desc(){ return QI18N.t('qsc.e.proxy_port_d'); },   def:EMPTY_BIND(), run:()=>{ if(typeof openPortEditor==='function') openPortEditor(); } },
    { id:'proxy.upstream',        cat:'debug', get label(){ return QI18N.t('qsc.e.proxy_up_l'); },     get desc(){ return QI18N.t('qsc.e.proxy_up_d'); },     def:EMPTY_BIND(), run:()=>{ if(typeof toggleUpstreamEnabledQuick==='function') toggleUpstreamEnabledQuick(); } },
    { id:'proxy.upstreamWin',     cat:'debug', get label(){ return QI18N.t('qsc.e.proxy_upwin_l'); },  get desc(){ return QI18N.t('qsc.e.proxy_upwin_d'); },  def:EMPTY_BIND(), run:()=>{ if(typeof openUpstreamManager==='function') openUpstreamManager(false); else openToolWindow('upstream'); } },
    { id:'debug.sslWin',          cat:'debug', get label(){ return QI18N.t('qsc.e.dbg_sslwin_l'); },   get desc(){ return QI18N.t('qsc.e.dbg_sslwin_d'); },   def:CA('p'), run:()=>{ if(typeof openSSLWindowIfSupported==='function') openSSLWindowIfSupported(); } },
    { id:'debug.sslToggle',       cat:'debug', get label(){ return QI18N.t('qsc.e.dbg_ssltgl_l'); },   get desc(){ return QI18N.t('qsc.e.dbg_ssltgl_d'); },   def:EMPTY_BIND(), run:()=>{ if(typeof sslQuickToggle==='function') sslQuickToggle(); } },
    { id:'debug.turbo',           cat:'debug', get label(){ return QI18N.t('menu.debug.turbo'); },     get desc(){ return QI18N.t('qsc.e.dbg_turbo_d'); },    def:F('F9'), allowInDlg:true, run:()=>toggleTurboMode() },
    { id:'debug.incognito',       cat:'debug', get label(){ return QI18N.t('menu.debug.incognito'); }, get desc(){ return QI18N.t('qsc.e.dbg_incog_d'); },    def:F('F10'), allowInDlg:true, run:()=>toggleIncognito() },
    ruleEntry('rule.gateway.toggle',    'rule.label.gateway',    'toggle', CS('g'), ()=>{ if(typeof gwQuickToggle==='function') gwQuickToggle(); }),
    ruleEntry('rule.gateway.add',       'rule.label.gateway',    'add',    AS('g'), ()=>{ if(typeof openGatewayWindow==='function'){ openGatewayWindow(); if(typeof gwSetPendingNew==='function') gwSetPendingNew(); } else toast(QI18N.t('qsc.no_standalone_win', { kind: QI18N.t('rule.label.gateway') })); }),
    ruleEntry('rule.gateway.manage',    'rule.label.gateway',    'manage', A('g'),  ()=>{ if(typeof openGatewayWindow==='function') openGatewayWindow(); else toast(QI18N.t('qsc.no_standalone_win', { kind: QI18N.t('rule.label.gateway') })); }),
    ruleEntry('rule.rewrite.toggle',    'rule.label.rewrite',    'toggle', CS('k'), ()=>{ if(typeof rwToggleEnabled==='function') rwToggleEnabled(); }),
    ruleEntry('rule.rewrite.add',       'rule.label.rewrite',    'add',    AS('k'), ()=>{ if(!(typeof openRewriteRuleWindow==='function' && openRewriteRuleWindow('', ''))){ if(typeof openTypePicker==='function') openTypePicker(); } }),
    ruleEntry('rule.rewrite.manage',    'rule.label.rewrite',    'manage', A('k'),  ()=>{ if(typeof openRulesDrawer==='function') openRulesDrawer(); }),
    ruleEntry('rule.breakpoint.toggle', 'rule.label.breakpoint', 'toggle', CS('b'), ()=>{ if(typeof bpToggleEnabled==='function') bpToggleEnabled(); }),
    ruleEntry('rule.breakpoint.add',    'rule.label.breakpoint', 'add',    AS('b'), ()=>{ if(typeof bpCtxOpenNew==='function') bpCtxOpenNew(); }),
    ruleEntry('rule.breakpoint.manage', 'rule.label.breakpoint', 'manage', A('b'),  ()=>{ if(typeof openBreakpointWin==='function') openBreakpointWin(); }),
    ruleEntry('rule.mirror.toggle',     'rule.label.mirror',     'toggle', CS('m'), ()=>{ if(typeof toggleRuleEngine==='function') toggleRuleEngine('mirror'); }),
    ruleEntry('rule.mirror.add',        'rule.label.mirror',     'add',    AS('m'), ()=>toggleRuleAdd('rule.label.mirror', window.openMirrorWindow, 'qing.mirror.add', String(Date.now()))),
    ruleEntry('rule.mirror.manage',     'rule.label.mirror',     'manage', A('m'),  ()=>{ if(typeof window.openMirrorWindow==='function') window.openMirrorWindow(); else toast(QI18N.t('qsc.no_standalone_win', { kind: QI18N.t('rule.label.mirror') })); }),
    ruleEntry('rule.script.toggle',     'rule.label.script',     'toggle', CSA('p'),()=>{ if(typeof toggleScriptMaster==='function') toggleScriptMaster(); else if(typeof toggleRuleEngine==='function') toggleRuleEngine('script'); }),
    ruleEntry('rule.script.add',        'rule.label.script',     'add',    AS('p'), ()=>toggleRuleAdd('rule.label.script', window.openScriptWindow, 'qing.script.add', String(Date.now()))),
    ruleEntry('rule.script.manage',     'rule.label.script',     'manage', A('p'),  ()=>{ if(typeof window.openScriptWindow==='function') window.openScriptWindow(); else toast(QI18N.t('qsc.no_standalone_win', { kind: QI18N.t('rule.label.script') })); }),
    ruleEntry('rule.throttle.toggle',   'rule.label.throttle',   'toggle', CS('j'), ()=>{ if(typeof thToggleEnabled==='function') thToggleEnabled(); }),
    ruleEntry('rule.throttle.add',      'rule.label.throttle',   'add',    EMPTY_BIND(), ()=>{ if(typeof thOpenWindow==='function'){ thOpenWindow(); setTimeout(()=>toggleRuleAdd('rule.label.throttle', null, 'qing.throttle.add', '1'), 250); } }),
    ruleEntry('rule.throttle.manage',   'rule.label.throttle',   'manage', EMPTY_BIND(), ()=>{ if(typeof thOpenWindow==='function') thOpenWindow(); }),
    { id:'rule.hosts.manage',     cat:'debug', get label(){ return QI18N.t('qsc.e.rule_hosts_l'); }, get desc(){ return QI18N.t('qsc.e.rule_hosts_d'); }, def:EMPTY_BIND(), run:()=>{ if(typeof window.openHostsWindow==='function') window.openHostsWindow(); else toast(QI18N.t('qsc.no_standalone_win', { kind: 'Hosts' })); } },
    { id:'rule.rp.manage',        cat:'debug', get label(){ return QI18N.t('qsc.e.rule_rp_l'); },    get desc(){ return QI18N.t('qsc.e.rule_rp_d'); },    def:EMPTY_BIND(), run:()=>openToolWindow('reverseproxy') },
    { id:'cert.manage',           cat:'debug', get label(){ return QI18N.t('qsc.e.cert_mgr_l'); },   get desc(){ return QI18N.t('qsc.e.cert_mgr_d'); },   def:EMPTY_BIND(), run:()=>{ if(typeof openCertDrawer==='function') openCertDrawer(); } },
    { id:'cert.qr',               cat:'debug', get label(){ return QI18N.t('qb.qr_lbl'); },          get desc(){ return QI18N.t('qsc.e.cert_qr_d'); },    def:EMPTY_BIND(), run:()=>{ if(typeof openCertQR==='function') openCertQR(); } },

    // ── 会话列表与详情 ──
    { id:'edit.find',       cat:'flow', get label(){ return QI18N.t('qsc.e.edit_find_l'); },   get desc(){ return QI18N.t('qsc.e.edit_find_d'); },   def:C('f'), allowInInput:true, managedExternally:true },
    { id:'flow.locate',     cat:'flow', get label(){ return QI18N.t('qsc.e.flow_loc_l'); },    get desc(){ return QI18N.t('qsc.e.flow_loc_d'); },    def:C('l'), run:()=>{ if(typeof state!=='undefined' && state.selectedId && typeof virtEnsureVisible==='function'){ if(virtEnsureVisible(state.selectedId)) paintSelection(); } } },
    { id:'flow.openWin',    cat:'flow', get label(){ return QI18N.t('qsc.e.flow_win_l'); },    get desc(){ return QI18N.t('qsc.e.flow_win_d'); },    def:C('n'), run:()=>{ if(typeof openDetailInWindow==='function') openDetailInWindow(); } },
    { id:'flow.replay',     cat:'flow', get label(){ return QI18N.t('qsc.e.flow_rep_l'); },    get desc(){ return QI18N.t('qsc.e.flow_rep_d'); },    def:C('Enter'), run:()=>runSelectedFlow(false, fs => { if(fs.length>1) replayFlowsN(fs, 1, 0, 0, false); else replayFlow(fs[0]); }) },
    { id:'flow.editResend', cat:'flow', get label(){ return QI18N.t('qsc.e.flow_edit_l'); },   get desc(){ return QI18N.t('qsc.e.flow_edit_d'); },   def:CS('Enter'), run:()=>runSelectedFlow(true, fs => { const f = fs[0]; if(window.QRest && typeof window.QRest.composeFromFlow==='function') window.QRest.composeFromFlow(f); else if(typeof rpdOpen==='function') rpdOpen(f); }) },
    { id:'flow.copyCurl',   cat:'flow', get label(){ return QI18N.t('rs.copy_curl'); },        get desc(){ return QI18N.t('qsc.e.flow_curl_d'); },   def:CS('c'), run:()=>runSelectedFlow(false, fs => copyAsCurl(fs)) },
    { id:'flow.codegen',    cat:'flow', get label(){ return QI18N.t('qsc.e.flow_code_l'); },   get desc(){ return QI18N.t('qsc.e.flow_code_d'); },   def:A('s'), run:()=>runSelectedFlow(true, fs => codegenOpen(fs[0])) },
    { id:'flow.viewUrl',    cat:'flow', get label(){ return QI18N.t('qsc.e.flow_url_l'); },    get desc(){ return QI18N.t('qsc.e.flow_url_d'); },    def:C('u'), run:()=>openUrlViewDialog() },
    { id:'flow.qr',         cat:'flow', get label(){ return QI18N.t('qsc.e.flow_qr_l'); },     get desc(){ return QI18N.t('qsc.e.flow_qr_d'); },     def:A('u'), run:()=>runSelectedFlow(true, fs => openFlowQR(fs[0])) },
    { id:'flow.ai',         cat:'flow', get label(){ return QI18N.t('qsc.e.flow_ai_l'); },     get desc(){ return QI18N.t('qsc.e.flow_ai_d'); },     def:CS('i'), run:()=>{ if(typeof openAIOperation==='function') openAIOperation(); } },
    { id:'flow.aiOpen',     cat:'flow', get label(){ return QI18N.t('qsc.e.flow_aiopen_l'); }, get desc(){ return QI18N.t('qsc.e.flow_aiopen_d'); }, def:EMPTY_BIND(), run:()=>{ if(typeof openAIWindowAny==='function') openAIWindowAny(); } },
    { id:'flow.remark',     cat:'flow', get label(){ return QI18N.t('qsc.e.flow_rem_l'); },    get desc(){ return QI18N.t('qsc.e.flow_rem_d'); },    def:EMPTY_BIND(), run:()=>editRemarkByKey() },
    { id:'flow.bookmark',   cat:'flow', get label(){ return QI18N.t('qsc.e.flow_bm_l'); },     get desc(){ return QI18N.t('qsc.e.flow_bm_d'); },     def:EMPTY_BIND(), run:()=>toggleBookmarkByKey() },
    { id:'flow.markRead',   cat:'flow', get label(){ return QI18N.t('qsc.e.flow_read_l'); },   get desc(){ return QI18N.t('qsc.e.flow_read_d'); },   def:EMPTY_BIND(), run:()=>markReadByKey() },

    // 系统固定（只读展示，保留原上下文感知实现）
    { id:'sys.copyUrl',     cat:'flow', get label(){ return QI18N.t('qsc.e.sys_copyurl_l'); },  get desc(){ return QI18N.t('qsc.e.sys_copyurl_d'); },  readonly:true, fixedText:'Ctrl+C' },
    { id:'sys.openDetail',  cat:'flow', get label(){ return QI18N.t('qsc.e.sys_opendet_l'); },  get desc(){ return QI18N.t('qsc.e.sys_opendet_d'); },  readonly:true, fixedText:'Enter' },
    { id:'sys.selectAll',   cat:'flow', get label(){ return QI18N.t('qsc.e.sys_selall_l'); },   get desc(){ return QI18N.t('qsc.e.sys_selall_d'); },   readonly:true, fixedText:'Ctrl+A' },
    { id:'sys.rangeSelect', cat:'flow', get label(){ return QI18N.t('qsc.e.sys_rangesel_l'); }, get desc(){ return QI18N.t('qsc.e.sys_rangesel_d'); }, readonly:true, fixedText:'Shift+A' },
    { id:'sys.delete',      cat:'flow', get label(){ return QI18N.t('qsc.e.sys_del_l'); },      get desc(){ return QI18N.t('qsc.e.sys_del_d'); },      readonly:true, fixedText:'Delete' },
    { id:'sys.nav',         cat:'flow', get label(){ return QI18N.t('qsc.e.sys_nav_l'); },      get desc(){ return QI18N.t('qsc.e.sys_nav_d'); },      readonly:true, fixedText:'↑ / ↓' },
    { id:'sys.navRange',    cat:'flow', get label(){ return QI18N.t('qsc.e.sys_navrng_l'); },   get desc(){ return QI18N.t('qsc.e.sys_navrng_d'); },   readonly:true, fixedText:'Shift+↑ / ↓' },
    { id:'sys.navEdge',     cat:'flow', get label(){ return QI18N.t('qsc.e.sys_navedge_l'); },  get desc(){ return QI18N.t('qsc.e.sys_navedge_d'); },  readonly:true, fixedText:'Alt+↑ / ↓' },
    { id:'sys.esc',         cat:'flow', get label(){ return QI18N.t('qsc.e.sys_esc_l'); },      get desc(){ return QI18N.t('qsc.e.sys_esc_d'); },      readonly:true, fixedText:'Esc' },

    // ── 高亮标记 ──
    hlColorEntry('hl.red',    'fl.hl_red',    'red',    '1'),
    hlColorEntry('hl.yellow', 'fl.hl_yellow', 'yellow', '2'),
    hlColorEntry('hl.green',  'fl.hl_green',  'green',  '3'),
    hlColorEntry('hl.blue',   'fl.hl_blue',   'blue',   '4'),
    hlColorEntry('hl.teal',   'fl.hl_teal',   'teal',   '5'),
    { id:'hl.strike', cat:'highlight', get label(){ return QI18N.t('qsc.e.hl_strike_l'); }, get desc(){ return QI18N.t('qsc.e.hl_strike_d'); }, def:A('-'), hlVal:'strike', hlKey:'-', run:()=>{ if(typeof applyFlowMeta==='function') applyFlowMeta({ highlight:'strike' }); } },
    { id:'hl.clear',  cat:'highlight', get label(){ return QI18N.t('qsc.e.hl_clear_l'); },  get desc(){ return QI18N.t('qsc.e.hl_clear_d'); },  def:A('0'), hlVal:'',       hlKey:'0', run:()=>{ if(typeof applyFlowMeta==='function') applyFlowMeta({ highlight:'' }); } },
  ];

  const ENTRY_BY_ID = Object.create(null);
  ENTRIES.forEach(it => { ENTRY_BY_ID[it.id] = it; });

  let _hlMod = 'alt';
  let _overrides = Object.create(null);
  let _recordingId = '';
  let _boundMain = false;
  let _serverReady = false;
  let _pushTimer = 0;

  function schedulePush(doc){
    const canPush = _serverReady || (typeof state !== 'undefined' && state && state.listuiLoaded);
    if(!canPush || typeof CORE !== 'string' || !CORE) return;
    if(typeof listuiPush === 'function' && typeof state !== 'undefined' && state && state.listuiLoaded){
      listuiPush({ shortcuts: doc });
      return;
    }
    clearTimeout(_pushTimer);
    _pushTimer = setTimeout(() => {
      fetch(CORE + '/api/listui', {
        method:'PUT',
        headers:{ 'Content-Type':'application/json' },
        body: JSON.stringify({ shortcuts: doc }),
      }).catch(() => {});
    }, 300);
  }

  function markServerReady(){
    _serverReady = true;
  }

  function effectiveBind(id){
    const it = ENTRY_BY_ID[id];
    if(!it || it.readonly) return null;
    if(Object.prototype.hasOwnProperty.call(_overrides, id)){
      return normBindObj(_overrides[id]) || EMPTY_BIND();
    }
    return it.def ? Object.assign({}, it.def) : EMPTY_BIND();
  }

  function isModified(id){
    const it = ENTRY_BY_ID[id];
    if(!it || it.readonly) return false;
    return !bindEquals(effectiveBind(id), it.def || EMPTY_BIND());
  }

  function isUnbound(id){
    const b = effectiveBind(id);
    return !b || !b.key;
  }

  function getTextPlain(id){
    const it = ENTRY_BY_ID[id];
    if(!it) return '';
    if(it.readonly) return it.fixedText || '';
    const b = effectiveBind(id);
    if(isMacOS() && b && b.ctrl && b.rawCtrl === true) return formatBind(b);
    return formatBindPlain(b);
  }

  function getText(id){
    const it = ENTRY_BY_ID[id];
    if(!it) return '';
    if(it.readonly) return isMacOS() && window.QPLAT ? QPLAT.formatShortcut(it.fixedText || '') : (it.fixedText || '');
    return formatBind(effectiveBind(id));
  }

  function computeConflicts(){
    const bySig = Object.create(null);
    ENTRIES.forEach(it => {
      if(it.readonly) return;
      const b = effectiveBind(it.id);
      const sig = bindSig(b);
      if(!sig) return;
      if(!bySig[sig]) bySig[sig] = [];
      bySig[sig].push(it.id);
    });
    const out = Object.create(null);
    Object.keys(bySig).forEach(sig => {
      const ids = bySig[sig];
      if(ids.length > 1){
        ids.forEach(id => {
          out[id] = ids.filter(x => x !== id);
        });
      }
    });
    return out;
  }

  function matchBind(b, e){
    if(!b || !b.key) return false;
    const ek = eventToKey(e);
    if(!ek || ek !== normKeyName(b.key)) return false;
    if(!!b.shift !== !!e.shiftKey) return false;
    if(!!b.alt !== !!e.altKey) return false;
    if(isMacOS() && b.ctrl && !b.meta && b.rawCtrl !== true){
      return !!(e.metaKey || e.ctrlKey);
    }
    return !!b.ctrl === !!e.ctrlKey && !!b.meta === !!e.metaKey;
  }

  function matchesId(id, e){
    const b = effectiveBind(id);
    if(!b || !b.key) return false;
    if(matchBind(b, e)) return true;
    const it = ENTRY_BY_ID[id];
    if(it && Array.isArray(it.altMatch) && !Object.prototype.hasOwnProperty.call(_overrides, id)){
      for(const ab of it.altMatch){
        if(matchBind(ab, e)){
          // 仅在没有其他条目显式绑定该备用键时才命中
          const sig = bindSig(ab);
          const taken = ENTRIES.some(x => x.id !== id && !x.readonly && bindSig(effectiveBind(x.id)) === sig);
          if(!taken) return true;
        }
      }
    }
    return false;
  }

  function toDoc(){
    const bindings = Object.create(null);
    Object.keys(_overrides).forEach(id => {
      if(!ENTRY_BY_ID[id] || ENTRY_BY_ID[id].readonly) return;
      const b = normBindObj(_overrides[id]) || EMPTY_BIND();
      if(!bindEquals(b, ENTRY_BY_ID[id].def || EMPTY_BIND())){
        bindings[id] = b;
      }
    });
    return { hlMod: _hlMod, bindings };
  }

  function syncLegacyGlobals(){
    try{
      if(typeof scCurrent !== 'undefined'){
        const cb = effectiveBind('flows.clear');
        if(cb) scCurrent = Object.assign({}, cb);
      }
      if(typeof scHLMod !== 'undefined') scHLMod = _hlMod;
    }catch(e){}
  }

  function save(opts){
    const skipPush = !!(opts && opts.skipPush);
    const doc = toDoc();
    try{
      localStorage.setItem(SC_MAP_KEY, JSON.stringify(doc));
      const clr = effectiveBind('flows.clear');
      if(clr) localStorage.setItem(SC_LEGACY_KEY, JSON.stringify(clr));
      localStorage.setItem(SC_HL_LEGACY_KEY, _hlMod);
    }catch(e){}
    syncLegacyGlobals();
    syncHints();
    if(!skipPush){
      schedulePush(doc);
    }
  }

  function loadLocal(){
    let loaded = false;
    try{
      const raw = localStorage.getItem(SC_MAP_KEY);
      if(raw){
        const doc = JSON.parse(raw);
        applyDocObject(doc);
        loaded = true;
      }
    }catch(e){}
    if(!loaded){
      // 兼容旧版只存了清空列表与高亮修饰键的配置
      try{
        const oldClr = localStorage.getItem(SC_LEGACY_KEY);
        if(oldClr){
          const o = normBindObj(JSON.parse(oldClr));
          if(o && !bindEquals(o, ENTRY_BY_ID['flows.clear'].def)){
            _overrides['flows.clear'] = o;
          }
        }
      }catch(e){}
      try{
        const oldHl = localStorage.getItem(SC_HL_LEGACY_KEY);
        if(oldHl === 'ctrl' || oldHl === 'alt'){
          _hlMod = oldHl;
          if(oldHl === 'ctrl') applyHlModOverrides('ctrl');
        }
      }catch(e){}
    }
    syncLegacyGlobals();
  }

  function applyDocObject(doc){
    if(!doc || typeof doc !== 'object') return;
    _hlMod = (doc.hlMod === 'ctrl') ? 'ctrl' : 'alt';
    _overrides = Object.create(null);
    const bs = doc.bindings;
    if(bs && typeof bs === 'object'){
      Object.keys(bs).forEach(id => {
        const it = ENTRY_BY_ID[id];
        if(!it || it.readonly) return;
        const nb = normBindObj(bs[id]);
        if(nb && !bindEquals(nb, it.def || EMPTY_BIND())){
          _overrides[id] = nb;
        }
      });
    }
  }

  function applyFromServer(doc){
    let hasLocal = false;
    try{
      hasLocal = localStorage.getItem(SC_MAP_KEY) !== null;
    }catch(e){}
    if(doc && typeof doc === 'object'){
      if(!hasLocal){
        applyDocObject(doc);
        save({ skipPush: true });
      }
    }else if(hasLocal || Object.keys(_overrides).length > 0 || _hlMod !== 'alt'){
      if(typeof listuiPush === 'function'){
        listuiPush({ shortcuts: toDoc() });
      }
    }
  }

  function setBinding(id, bindObj, opts){
    const it = ENTRY_BY_ID[id];
    if(!it || it.readonly) return false;
    const nb = bindObj ? (normBindObj(bindObj) || EMPTY_BIND()) : EMPTY_BIND();
    if(opts && Array.isArray(opts.clearIds)){
      opts.clearIds.forEach(cid => {
        const cit = ENTRY_BY_ID[cid];
        if(!cit || cit.readonly || cid === id) return;
        if(bindEquals(EMPTY_BIND(), cit.def || EMPTY_BIND())) delete _overrides[cid];
        else _overrides[cid] = EMPTY_BIND();
      });
    }
    if(bindEquals(nb, it.def || EMPTY_BIND())) delete _overrides[id];
    else _overrides[id] = nb;
    save();
    return true;
  }

  function resetOne(id){
    const it = ENTRY_BY_ID[id];
    if(!it || it.readonly) return;
    delete _overrides[id];
    save();
  }

  function applyHlModOverrides(mod){
    const useCtrl = mod === 'ctrl';
    ENTRIES.forEach(it => {
      if(it.cat !== 'highlight' || it.readonly) return;
      const nb = { ctrl: useCtrl, shift:false, alt: !useCtrl, meta:false, key: it.hlKey };
      if(bindEquals(nb, it.def)) delete _overrides[it.id];
      else _overrides[it.id] = nb;
    });
  }

  function setHlMod(mod){
    _hlMod = (mod === 'ctrl') ? 'ctrl' : 'alt';
    applyHlModOverrides(_hlMod);
    save();
  }

  function resetAll(){
    _hlMod = 'alt';
    _overrides = Object.create(null);
    _recordingId = '';
    save();
  }

  function setRecording(id){ _recordingId = id || ''; }
  function getRecording(){ return _recordingId; }
  function isRecording(){ return !!_recordingId; }

  function bindFromEvent(e){
    const key = eventToKey(e);
    if(!key) return null;
    const out = { ctrl:!!e.ctrlKey, shift:!!e.shiftKey, alt:!!e.altKey, meta:!!e.metaKey, key };
    if(isMacOS() && e.ctrlKey) out.rawCtrl = true;
    return out;
  }

  function quickBarHint(btnId){
    const map = {
      tbAI:'flow.aiOpen',
      tbThrottle:'rule.throttle.toggle',
      tbQr:'cert.qr',
      tbGateway:'rule.gateway.toggle',
      tbRewrite:'rule.rewrite.toggle',
      tbBreakpoint:'rule.breakpoint.toggle',
      tbMirror:'rule.mirror.toggle',
      tbScript:'rule.script.toggle',
      tbMcp:'tools.mcp',
      tbUpstream:'proxy.upstream',
      tbSysproxy:'proxy.sysproxy',
      tbSsl:'debug.sslToggle',
    };
    const id = map[btnId];
    return id ? getText(id) : '';
  }

  function setTipKey(el, text){
    if(!el) return;
    const t = String(text || '').trim();
    if(t) el.setAttribute('data-tip-k', t);
    else el.removeAttribute('data-tip-k');
  }

  function syncHints(){
    const pairText = (toggleId, manageId) => {
      const a = getTextPlain(toggleId);
      const b = getTextPlain(manageId);
      const parts = [];
      if(a) parts.push(QI18N.t('qsc.hint_toggle', { k: a }));
      if(b) parts.push(QI18N.t('qsc.hint_manage', { k: b }));
      return parts.join(' / ');
    };
    setTipKey(document.getElementById('tbAI'), getTextPlain('flow.ai'));
    setTipKey(document.getElementById('tbThrottle'), getTextPlain('rule.throttle.toggle'));
    setTipKey(document.getElementById('tbQr'), getTextPlain('cert.qr'));
    setTipKey(document.getElementById('tbGateway'), pairText('rule.gateway.toggle', 'rule.gateway.manage'));
    setTipKey(document.getElementById('tbRewrite'), pairText('rule.rewrite.toggle', 'rule.rewrite.manage'));
    setTipKey(document.getElementById('tbBreakpoint'), pairText('rule.breakpoint.toggle', 'rule.breakpoint.manage'));
    setTipKey(document.getElementById('tbMirror'), pairText('rule.mirror.toggle', 'rule.mirror.manage'));
    setTipKey(document.getElementById('tbScript'), pairText('rule.script.toggle', 'rule.script.manage'));
    setTipKey(document.getElementById('tbMcp'), getTextPlain('tools.mcp'));
    setTipKey(document.getElementById('tbUpstream'), getTextPlain('proxy.upstream'));
    setTipKey(document.getElementById('tbSysproxy'), getTextPlain('proxy.sysproxy'));
    setTipKey(document.getElementById('tbSsl'), getTextPlain('debug.sslToggle'));
    setTipKey(document.getElementById('btnSim'), getTextPlain('debug.capture'));
    const btnClear = document.getElementById('btnClear');
    if(btnClear){
      btnClear.setAttribute('data-tip', QI18N.t('tb.clear_flows'));
      setTipKey(btnClear, getTextPlain('flows.clear'));
    }
    // 同步 RULE_META 供调试菜单子项等处实时读取
    if(typeof RULE_META === 'object' && RULE_META){
      const syncRule = (kind) => {
        const m = RULE_META[kind];
        if(!m) return;
        m.shortcut = getTextPlain('rule.' + kind + '.toggle');
        m.addShortcut = getTextPlain('rule.' + kind + '.add');
        m.manageShortcut = getTextPlain('rule.' + kind + '.manage');
      };
      ['mirror', 'gateway', 'rewrite', 'breakpoint', 'script', 'throttle'].forEach(syncRule);
    }
  }

  function menuShortcut(menuKey, item){
    if(!item) return '';
    if(item.scId) return getTextPlain(item.scId);
    return item.k || '';
  }

  function isEditableEl(el){
    if(!el) return false;
    const tag = String(el.tagName || '').toLowerCase();
    if(tag === 'input' || tag === 'textarea' || tag === 'select') return true;
    if(el.isContentEditable) return true;
    if(el.classList && el.classList.contains('ro-field')) return true;
    return false;
  }

  function isMainWin(){
    if(typeof isMainWinPage === 'function') return isMainWinPage();
    const p = location.pathname.replace(/\/+$/, '');
    return p === '' || p === '/index.html';
  }

  function bindGlobalDispatcher(){
    if(_boundMain || !isMainWin()) return;
    _boundMain = true;
    document.addEventListener('keydown', (e) => {
      if(e.defaultPrevented || isRecording()) return;
      if(e.isComposing || e.keyCode === 229) return;
      if(document.body.classList.contains('shortcutswin')) return;
      const k = eventToKey(e);
      if(!k) return;

      const ae = document.activeElement;
      const typing = isEditableEl(ae);
      const dlgOpen = !!document.querySelector('.rpd.show, .overlay.show, #cfmDlg.show');
      const isF = isFuncKey(k);
      const isZoomDef = (e.ctrlKey || e.metaKey) && (k === '=' || k === '-' || k === '0');

      // 优先检查高亮项（当用户将高亮批量修饰键改为 Ctrl 时，避免被 Ctrl+1..5 标签切换拦截）
      const order = (_hlMod === 'ctrl')
        ? ENTRIES.filter(x => x.cat === 'highlight').concat(ENTRIES.filter(x => x.cat !== 'highlight'))
        : ENTRIES;

      for(const it of order){
        if(it.readonly || it.managedExternally || typeof it.run !== 'function') continue;
        if(!matchesId(it.id, e)) continue;
        if(typing && !it.allowInInput) continue;
        if(dlgOpen && !it.allowInDlg && !isF && !(isZoomDef && it.id.indexOf('view.zoom') === 0)) continue;
        if(e.repeat && it.cat !== 'general' && it.id !== 'view.zoomIn' && it.id !== 'view.zoomOut') continue;
        e.preventDefault();
        e.stopPropagation();
        try{ it.run(e); }catch(err){
          if(typeof toast === 'function') toast(QI18N.t('qsc.exec_fail', { msg: ((err && err.message) || err) }));
        }
        return;
      }
    }, true);
  }

  function init(){
    loadLocal();
    syncHints();
    if(isMainWin()){
      bindGlobalDispatcher();
    }
    window.addEventListener('storage', (e) => {
      if(e.key === SC_MAP_KEY || e.key === SC_LEGACY_KEY || e.key === SC_HL_LEGACY_KEY){
        loadLocal();
        syncHints();
        if(typeof window.__onQSCChange === 'function') window.__onQSCChange();
      }
    });
    if(window.QI18N && typeof window.QI18N.onChange === 'function'){
      window.QI18N.onChange(() => {
        syncHints();
        if(typeof window.__onQSCChange === 'function') window.__onQSCChange();
      });
    }
  }

  // 页面加载后立即读入本地缓存（先于菜单渲染与主 init）
  loadLocal();

  window.QSC = {
    CATEGORIES,
    ENTRIES,
    ENTRY_BY_ID,
    getHlMod: () => _hlMod,
    effectiveBind,
    isModified,
    isUnbound,
    getText,
    getTextPlain,
    formatBind,
    formatBindPlain,
    bindSig,
    bindEquals,
    bindFromEvent,
    isFuncKey,
    computeConflicts,
    matchesId,
    setBinding,
    resetOne,
    setHlMod,
    resetAll,
    setRecording,
    getRecording,
    isRecording,
    applyFromServer,
    markServerReady,
    toDoc,
    loadLocal,
    syncHints,
    quickBarHint,
    menuShortcut,
    openUrlViewDialog,
    closeUrlViewDialog,
    init,
  };
})();
