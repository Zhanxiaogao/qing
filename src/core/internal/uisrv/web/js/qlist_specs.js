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
    { key:'name', label:'名称',     role:'key',   width:264 },
    { key:'cond', label:'匹配条件', role:'text',  width:380 },
    { key:'act',  label:'',         role:'short', width:150, pinned:'right' }
  ],
  ruleRows: [
    { key:'chk',  label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name', label:'名称',     role:'key',   width:240 },
    { key:'cond', label:'匹配条件', role:'text',  width:380 },
    { key:'act',  label:'行为',     role:'short', width:180 }
  ],
  gwRows: [
    { key:'chk',  label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name', label:'名称',     role:'key',   width:220 },
    { key:'lv',   label:'层级',     role:'short', width:72 },
    { key:'cond', label:'匹配条件', role:'text',  width:380 },
    { key:'act',  label:'行为',     role:'short', width:180 }
  ],
  bpRows: [
    { key:'chk',  label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name', label:'名称',     role:'key',   width:240 },
    { key:'cond', label:'匹配条件', role:'text',  width:380 },
    { key:'req',  label:'请求',     role:'mark',  width:52 },
    { key:'resp', label:'响应',     role:'mark',  width:52 }
  ],
  sslRows: [
    { key:'chk',  label:'',     role:'mark',  width:34,  pinned:'left' },
    { key:'name', label:'名称', role:'key',   width:220 },
    { key:'host', label:'域名', role:'text',  width:320 },
    { key:'mode', label:'模式', role:'short', width:200 }
  ],
  scTable: [
    { key:'name', label:'功能',   role:'key',   width:240 },
    { key:'key',  label:'快捷键', role:'short', width:160 },
    { key:'act',  label:'操作',   role:'short', width:88,  pinned:'right' }
  ],
  thRows: [
    { key:'chk',  label:'',     role:'mark',  width:34,  pinned:'left' },
    { key:'name', label:'名称', role:'key',   width:180 },
    { key:'host', label:'匹配', role:'text',  width:300 },
    { key:'mode', label:'模式', role:'short', width:260 },
    { key:'dev',  label:'设备', role:'short', width:160 }
  ],
  hosts: [
    { key:'chk',   label:'',           role:'mark',  width:34,  pinned:'left' },
    { key:'name',  label:'方案名称',   role:'key',   width:240 },
    { key:'dev',   label:'生效设备',   role:'short', width:180 },
    { key:'count', label:'有效规则数', role:'short', width:110 }
  ],
  itcRows: [
    { key:'chk',    label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name',   label:'名称',     role:'key',   width:220 },
    { key:'cond',   label:'匹配条件', role:'text',  width:320 },
    { key:'target', label:'目标地址', role:'text',  width:280 },
    { key:'status', label:'状态',     role:'mark',  width:60 }
  ],
  upRows: [
    { key:'chk',    label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name',   label:'名称',     role:'key',   width:180 },
    { key:'proto',  label:'协议',     role:'short', width:76 },
    { key:'addr',   label:'地址',     role:'text',  width:220 },
    { key:'mode',   label:'模式',     role:'short', width:96 },
    { key:'rules',  label:'域名规则', role:'text',  width:260 },
    { key:'status', label:'状态',     role:'short', width:120 }
  ],
  upDetectRows: [
    { key:'name',    label:'代理类型', role:'key',   width:140 },
    { key:'proto',   label:'协议',     role:'short', width:72 },
    { key:'addr',    label:'地址',     role:'text',  width:210 },
    { key:'latency', label:'延迟',     role:'short', width:80, sortType:'num' },
    { key:'act',     label:'操作',     role:'short', width:124, pinned:'right' }
  ],
  rpBody: [
    { key:'chk',    label:'',         role:'mark',  width:34,  pinned:'left' },
    { key:'name',   label:'名称',     role:'key',   width:180 },
    { key:'proto',  label:'协议',     role:'short', width:80 },
    { key:'port',   label:'本地端口', role:'short', width:96,  sortType:'num' },
    { key:'remote', label:'远程地址', role:'text',  width:260 },
    { key:'act',    label:'操作',     role:'short', width:136, pinned:'right' }
  ],
  sslAutoBypassRows: [
    { key:'host',   label:'域名',        role:'key',   width:220 },
    { key:'reason', label:'原因',        role:'text',  width:240 },
    { key:'count',  label:'触发 / 绕行', role:'short', width:112 },
    { key:'device', label:'设备',        role:'text',  width:150 },
    { key:'remain', label:'剩余时间',    role:'short', width:96 },
    { key:'act',    label:'操作',        role:'short', width:172, pinned:'right' }
  ]
};
function qlistAttach(id){
  if(!window.QLIST) return;
  var spec = QLIST_SPECS[id];
  if(!spec) return;
  var t = document.querySelector('table.qlist-table[data-qlist="' + id + '"]');
  if(t) QLIST.attach(t, { id:id, cols:spec });
}
