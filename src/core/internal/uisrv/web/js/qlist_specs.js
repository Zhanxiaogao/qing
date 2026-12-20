/* 各列表的列定义（唯一真源）：label / 默认宽 / 角色 / 固定位置 / 排序类型。
 定板：彻底取消弹性列，全站统一固定 px 列宽 + 表头拖序 + 右键显隐重置。 */
function hideTransientOverlays(){
  try{ if(window.QLIST && QLIST.hideTip) QLIST.hideTip(); }catch(e){}
  try{ if(window.LAYER && LAYER.closeAll) LAYER.closeAll(); }catch(e){}
  try{ if(window.QDetail && typeof QDetail.closePopovers === 'function') QDetail.closePopovers(); }catch(e){}
  try{ if(window.QKVOverlay && typeof QKVOverlay.close === 'function') QKVOverlay.close(true); }catch(e){}
}
var QLIST_META = {
  ruleRows:     { sortable:false, multiSelect:true  },
  bpRows:       { sortable:false, multiSelect:true  },
  gwRows:       { sortable:false, multiSelect:true  },
  itcRows:      { sortable:false, multiSelect:true  },
  qsRows:       { sortable:false, multiSelect:true  },
  sslRows:      { sortable:true,  multiSelect:true  },
  thRows:       { sortable:false, multiSelect:true  },
  hosts:        { sortable:false, multiSelect:true  },
  upRows:       { sortable:true,  multiSelect:true  },
  rpBody:       { sortable:true,  multiSelect:true  },
  scTable:           { sortable:true,  multiSelect:false },
  upDetectRows:      { sortable:true,  multiSelect:false },
  sslAutoBypassRows: { sortable:true,  multiSelect:false }
};
var QLIST_SPECS = {
  qsRows: [
    { key:'name', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; },     role:'key',   width:264 },
    { key:'cond', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.cond') : 'col.cond'; }, role:'text',  width:380 },
    { key:'act',  label:'',         role:'short', width:150, pinned:'right' }
  ],
  ruleRows: [
    { key:'chk',  label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; },     role:'key',   width:240 },
    { key:'cond', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.cond') : 'col.cond'; }, role:'text',  width:380 },
    { key:'act',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.act') : 'col.act'; },     role:'short', width:180 }
  ],
  gwRows: [
    { key:'chk',  label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; },     role:'key',   width:220 },
    { key:'lv',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.level') : 'col.level'; },     role:'short', width:72 },
    { key:'cond', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.cond') : 'col.cond'; }, role:'text',  width:380 },
    { key:'act',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.act') : 'col.act'; },     role:'short', width:180 }
  ],
  bpRows: [
    { key:'chk',  label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; },     role:'key',   width:240 },
    { key:'cond', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.cond') : 'col.cond'; }, role:'text',  width:380 },
    { key:'req',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.req') : 'col.req'; },     role:'mark',  width:52 },
    { key:'resp', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.resp') : 'col.resp'; },     role:'mark',  width:52 }
  ],
  sslRows: [
    { key:'chk',  label:'',     role:'mark',  width:34,  pinned:'left' },
    { key:'name', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; }, role:'key',   width:220 },
    { key:'host', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.host') : 'col.host'; }, role:'text',  width:320 },
    { key:'mode', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.mode') : 'col.mode'; }, role:'short', width:200 }
  ],
  scTable: [
    { key:'name', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.feature') : 'col.feature'; },   role:'key',   width:240 },
    { key:'key',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.shortcut') : 'col.shortcut'; }, role:'short', width:160 },
    { key:'act',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.ops') : 'col.ops'; },   role:'short', width:88,  pinned:'right' }
  ],
  thRows: [
    { key:'chk',  label:'',     role:'mark',  width:34,  pinned:'left' },
    { key:'name', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; }, role:'key',   width:180 },
    { key:'host', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.match') : 'col.match'; }, role:'text',  width:300 },
    { key:'mode', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.mode') : 'col.mode'; }, role:'short', width:260 },
    { key:'dev',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.device') : 'col.device'; }, role:'short', width:160 }
  ],
  hosts: [
    { key:'chk',   label:'',           role:'mark',  width:34,  pinned:'left' },
    { key:'name',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.profile_name') : 'col.profile_name'; },   role:'key',   width:240 },
    { key:'dev',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.active_device') : 'col.active_device'; },   role:'short', width:180 },
    { key:'count', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.rule_count') : 'col.rule_count'; }, role:'short', width:110 }
  ],
  itcRows: [
    { key:'chk',    label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; },     role:'key',   width:220 },
    { key:'cond',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.cond') : 'col.cond'; }, role:'text',  width:320 },
    { key:'target', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.target') : 'col.target'; }, role:'text',  width:280 },
    { key:'status', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.status') : 'col.status'; },     role:'mark',  width:60 }
  ],
  upRows: [
    { key:'chk',    label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; },     role:'key',   width:180 },
    { key:'proto',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.proto') : 'col.proto'; },     role:'short', width:76 },
    { key:'addr',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.addr') : 'col.addr'; },     role:'text',  width:220 },
    { key:'mode',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.mode') : 'col.mode'; },     role:'short', width:96 },
    { key:'rules',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.domain_rules') : 'col.domain_rules'; }, role:'text',  width:260 },
    { key:'status', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.status') : 'col.status'; },     role:'short', width:120 }
  ],
  upDetectRows: [
    { key:'name',    get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.proxy_type') : 'col.proxy_type'; }, role:'key',   width:140 },
    { key:'proto',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.proto') : 'col.proto'; },     role:'short', width:72 },
    { key:'addr',    get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.addr') : 'col.addr'; },     role:'text',  width:210 },
    { key:'latency', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.latency') : 'col.latency'; },     role:'short', width:80, sortType:'num' },
    { key:'act',     get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.ops') : 'col.ops'; },     role:'short', width:124, pinned:'right' }
  ],
  rpBody: [
    { key:'chk',    label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.name') : 'col.name'; },     role:'key',   width:180 },
    { key:'proto',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.proto') : 'col.proto'; },     role:'short', width:80 },
    { key:'port',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.local_port') : 'col.local_port'; }, role:'short', width:96,  sortType:'num' },
    { key:'remote', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.remote_addr') : 'col.remote_addr'; }, role:'text',  width:260 },
    { key:'act',    get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.ops') : 'col.ops'; },     role:'short', width:136, pinned:'right' }
  ],
  sslAutoBypassRows: [
    { key:'host',   get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.host') : 'col.host'; },        role:'key',   width:220 },
    { key:'reason', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.reason') : 'col.reason'; },        role:'text',  width:240 },
    { key:'count',  get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.hit_bypass') : 'col.hit_bypass'; }, role:'short', width:112 },
    { key:'device', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.device') : 'col.device'; },        role:'text',  width:150 },
    { key:'remain', get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.remain_time') : 'col.remain_time'; },    role:'short', width:96 },
    { key:'act',    get label(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('col.ops') : 'col.ops'; },        role:'short', width:172, pinned:'right' }
  ]
};
function qlistAttach(id){
  if(!window.QLIST) return;
  var spec = QLIST_SPECS[id];
  if(!spec) return;
  var t = document.querySelector('table.qlist-table[data-qlist="' + id + '"]');
  if(t) QLIST.attach(t, { id:id, cols:spec });
}
