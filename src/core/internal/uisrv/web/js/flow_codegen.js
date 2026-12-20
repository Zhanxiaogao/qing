function openFlowSub(mode, anchorEl){
  const sub = $('#flowSub'); if(!sub) return;
  const m = $('#flowMenu'); if(!m) return;
  const cap = flowMenuCap(curFlow());
  const out = menuRender(flowSubSpec(mode, cap), cap, { cls:'item' });
  if(!out.any) return;                      // 子菜单一项都不剩：不展开
  sub.dataset.sub = mode;
  sub.innerHTML = out.html;
  m.classList.add('show');
  sub.classList.add('show');
  ctxSubPlace(sub, anchorEl, -2);
}

// shq 把字符串按 POSIX shell 规则加单引号。cURL 命令要能直接粘进终端，
// 所以含空格 / 引号 / 中文的头值和正文都必须转义（内部单引号用 '\'' 断开）。
function shq(v){
  return "'" + String(v == null ? '' : v).replace(/'/g, "'\\''") + "'";
}

// copyText 统一的复制出口（带失败提示）。
function copyText(text, okMsg){
  const t = String(text == null ? '' : text);
  if(!t){ toast(QI18N.t('common.nothing_to_copy')); return; }
  return qCopyText(t, okMsg || QI18N.t('common.copied'));
}

// buildCurlCommand 为单条 HTTP(S) 会话生成等价 curl 命令；非 HTTP(S) 返回空串。
function buildCurlCommand(f){
  if(!f) return '';
  const url = flowURL(f) || f.url || '';
  if(!/^https?:\/\//i.test(url)) return '';
  const lines = ['curl ' + shq(url)];
  const m = String(f.method || 'GET').toUpperCase();
  if(m !== 'GET') lines.push('-X ' + m);
  (f.reqHeaders || []).forEach(h => {
    if(!h || h.length !== 2) return;
    const name = String(h[0] || '').trim();
    if(!name || /^(content-length|host)$/i.test(name)) return;
    lines.push('-H ' + shq(name + ': ' + h[1]));
  });
  if(f.reqBody) lines.push('--data-raw ' + shq(f.reqBody));
  return lines.join(' \\\n  ');
}
// copyAsCurl 生成等价 curl 命令并复制；支持传入单条会话或选中会话数组。
function copyAsCurl(target){
  const list = Array.isArray(target) ? target.filter(Boolean) : (target ? [target] : []);
  if(!list.length) return;
  if(list.length === 1){
    const cmd = buildCurlCommand(list[0]);
    if(!cmd){ toast(QI18N.t('fg.no_http_url')); return; }
    copyText(cmd, QI18N.t('fg.copied_curl'));
    return;
  }
  const cmds = [];
  let skipped = 0;
  list.forEach(item => {
    const cmd = buildCurlCommand(item);
    if(cmd) cmds.push(cmd); else skipped++;
  });
  if(!cmds.length){ toast(QI18N.t('fg.no_http_url_multi')); return; }
  const msg = QI18N.t('fg.copied_curl_multi', { n: cmds.length, skipPart: skipped ? QI18N.t('fg.skipped_non_http', { n: skipped }) : '' });
  copyText(cmds.join('\n\n'), msg);
}

// 见 SPEC/ref §10
// 目标是「把当前会话的真实请求翻译成一段可直接用的代码」：method / url / 请求头 / 请求体。
const CODEGEN_TARGETS = [
  { id:'c-curl',          label:'C - cURL',             ext:'c'    },
  { id:'go-native',       label:'Go - Native',          ext:'go'   },
  { id:'javaAsyncHttp',   label:'Java - AsyncHttp',     ext:'java' },
  { id:'javaHttpClient',  label:'Java - HttpClient',    ext:'java' },
  { id:'javaOkHttp',      label:'Java - OkHttp',        ext:'java' },
  { id:'javaUnirest',     label:'Java - Unirest',       ext:'java' },
  { id:'javascriptAxios', label:'Javascript - Axios',   ext:'js'   },
  { id:'javascriptFetch', label:'Javascript - Fetch',   ext:'js'   },
  { id:'javascriptJquery',label:'Javascript - Jquery',  ext:'js'   },
  { id:'javascriptXhr',   label:'Javascript - XHR',     ext:'js'   },
  { id:'kotlinOkHttp',    label:'Kotlin - OkHttp',      ext:'kt'   },
  { id:'nodeAxios',       label:'NodeJS - Axios',       ext:'js'   },
  { id:'nodeFetch',       label:'NodeJS - Fetch',       ext:'js'   },
  { id:'nodeNative',      label:'NodeJS - Native',      ext:'js'   },
  { id:'nodeRequest',     label:'NodeJS - Request',     ext:'js'   },
  { id:'nodeUnirest',     label:'NodeJS - Unirest',     ext:'js'   },
  { id:'php-curl',        label:'PHP - cURL',           ext:'php'  },
  { id:'phpGuzzle',       label:'PHP - Guzzle',         ext:'php'  },
  { id:'pythonNative',    label:'Python - http.client', ext:'py'   },
  { id:'python-requests', label:'Python - Requests',    ext:'py'   },
  { id:'shell-curl',      label:'Shell - cURL',         ext:'sh'   },
];
const cgState = { flow:null, target:'python-requests', code:'' };
// shell 续行分隔（写成常量，避免补丁脚本里的转义歧义）
const CG_SEP = ' \\' + '\n  ';

// 生成用的请求头：去掉 Content-Length（正文原样重发时它会自动重算，写进去反而打架）。
function cgHeaders(f){
  return (f.reqHeaders || []).filter(h => h && h.length === 2)
    .map(h => [String(h[0] == null ? '' : h[0]).trim(), String(h[1] == null ? '' : h[1])])
    .filter(function(p){ return p[0] && !/^content-length$/i.test(p[0]); });
}
function cgEsc(s){ return String(s == null ? '' : s).replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/\r/g, '\\r').replace(/\n/g, '\\n').replace(/\t/g, '\\t'); }
// PHP 双引号串会插值：`$` 必须转义，否则 $x / ${x} 会被静默替换掉（白盒回归 D2）
function phpEsc(s){ return cgEsc(s).replace(/\$/g, '\\$'); }
// ⚠ 必须把 \r 也转义：Python 源码里裸 CR 会被当行终止符 ⇒ 字符串未闭合（白盒回归 D4）
function pyStr(s){ return "'" + String(s == null ? '' : s).replace(/\\/g, '\\\\').replace(/'/g, "\\'").replace(/\r/g, '\\r').replace(/\n/g, '\\n') + "'"; }

function cgShellCurl(f){
  const url = flowURL(f) || f.url || '';
  const m = String(f.method || 'GET').toUpperCase();
  const out = ['curl ' + shq(url)];
  if(m !== 'GET') out.push('-X ' + m);
  cgHeaders(f).forEach(function(p){ if(!/^host$/i.test(p[0])) out.push('-H ' + shq(p[0] + ': ' + p[1])); });
  if(f.reqBody) out.push('--data-raw ' + shq(f.reqBody));
  return out.join(CG_SEP);
}
// 见 SPEC/ref §10
// 与既有 5 个目标同口径：复用 cgHeaders（去 Content-Length、保留 Host）；正文转义后落在同一物理行。
// 只服务 16 个**新** id（c-curl / go-native / php-curl / python-requests / shell-curl 仍走原分支）。
function cgReqParts(f){
  return { url:(flowURL(f) || f.url || ''), m:String(f.method || 'GET').toUpperCase(),
           hs:cgHeaders(f), body:(f.reqBody || '') };
}
// 从 URL 拆出 node/Java 原生客户端需要的 host / path（解析失败时给安全兜底）
function cgParseUrl(u){
  try{
    const o = new URL(u);
    const scheme = String(o.protocol || 'https:').replace(':','');
    const port = o.port || (scheme === 'https' ? '443' : '80');
    return { scheme:scheme, hostname:String(o.hostname || ''), port:String(port),
             host:String(o.host || o.hostname || ''), path:(o.pathname || '/') + (o.search || '') };
  }catch(e){ return { scheme:'https', hostname:'', port:'443', host:'', path:'/' }; }
}
// JS 单引号串（转义 \ ' \r \n；裸 tab 合法，无需处理）——与 pyStr 同形，语义自解释
function jsStr(s){ return pyStr(s); }
// Kotlin 用双引号串，与 Java 同形；但 `$` 触发模板插值 ⇒ 必须转义
function kotlinStr(s){ return cgEsc(s).replace(/\$/g, '\\$'); }

function cgJavaAsyncHttp(f){
  const r = cgReqParts(f); const L = [];
  L.push('import org.asynchttpclient.*;', '');
  L.push('public class Main {');
  L.push('    public static void main(String[] args) throws Exception {');
  L.push('        AsyncHttpClient client = new DefaultAsyncHttpClient();');
  L.push('        client.prepare("' + r.m + '", "' + cgEsc(r.url) + '")');
  r.hs.forEach(function(p){ L.push('            .setHeader("' + cgEsc(p[0]) + '", "' + cgEsc(p[1]) + '")'); });
  if(r.body) L.push('            .setBody("' + cgEsc(r.body) + '")');
  L.push('            .execute()');
  L.push('            .toCompletableFuture()');
  L.push('            .thenAccept(System.out::println)');
  L.push('            .join();');
  L.push('        client.close();');
  L.push('    }');
  L.push('}');
  return L.join('\n');
}
function cgJavaHttpClient(f){
  const r = cgReqParts(f); const L = [];
  L.push('import java.net.URI;');
  L.push('import java.net.http.HttpClient;');
  L.push('import java.net.http.HttpRequest;');
  L.push('import java.net.http.HttpResponse;');
  L.push('');
  L.push('public class Main {');
  L.push('    public static void main(String[] args) throws Exception {');
  L.push('        HttpClient client = HttpClient.newHttpClient();');
  L.push('        HttpRequest request = HttpRequest.newBuilder()');
  L.push('            .uri(URI.create("' + cgEsc(r.url) + '"))');
  L.push('            .method("' + r.m + '", HttpRequest.BodyPublishers.ofString("' + cgEsc(r.body) + '"))');
  r.hs.forEach(function(p){ L.push('            .header("' + cgEsc(p[0]) + '", "' + cgEsc(p[1]) + '")'); });
  L.push('            .build();');
  L.push('');
  L.push('        HttpResponse<String> response = client.send(request, HttpResponse.BodyHandlers.ofString());');
  L.push('        System.out.println(response.body());');
  L.push('    }');
  L.push('}');
  return L.join('\n');
}
function cgJavaOkHttp(f){
  const r = cgReqParts(f); const L = [];
  const ct = r.hs.filter(function(p){ return /^content-type$/i.test(p[0]); })[0];
  L.push('import okhttp3.*;', '');
  L.push('public class Main {');
  L.push('    public static void main(String[] args) throws Exception {');
  L.push('        OkHttpClient client = new OkHttpClient();', '');
  if(r.body){
    L.push('        MediaType mediaType = MediaType.parse("' + cgEsc(ct ? ct[1] : 'text/plain') + '");');
    L.push('        RequestBody body = RequestBody.create(mediaType, "' + cgEsc(r.body) + '");', '');
    L.push('        Request request = new Request.Builder()');
  } else {
    L.push('        Request request = new Request.Builder()');
  }
  L.push('            .url("' + cgEsc(r.url) + '")');
  L.push('            .method("' + r.m + '", ' + (r.body ? 'body' : 'null') + ')');
  r.hs.forEach(function(p){ L.push('            .addHeader("' + cgEsc(p[0]) + '", "' + cgEsc(p[1]) + '")'); });
  L.push('            .build();', '');
  L.push('        Response response = client.newCall(request).execute();');
  L.push('        System.out.println(response.body().string());');
  L.push('    }');
  L.push('}');
  return L.join('\n');
}
function cgJavaUnirest(f){
  const r = cgReqParts(f); const L = [];
  const FN = { GET:'get', POST:'post', PUT:'put', DELETE:'delete', PATCH:'patch', HEAD:'head', OPTIONS:'options' };
  const call = FN[r.m] ? 'Unirest.' + FN[r.m] + '("' + cgEsc(r.url) + '")'
                       : 'Unirest.request("' + r.m + '", "' + cgEsc(r.url) + '")';
  L.push('import kong.unirest.HttpResponse;');
  L.push('import kong.unirest.Unirest;');
  L.push('');
  L.push('public class Main {');
  L.push('    public static void main(String[] args) {');
  L.push('        HttpResponse<String> response = ' + call);
  r.hs.forEach(function(p){ L.push('            .header("' + cgEsc(p[0]) + '", "' + cgEsc(p[1]) + '")'); });
  if(r.body) L.push('            .body("' + cgEsc(r.body) + '")');
  L.push('            .asString();');
  L.push('        System.out.println(response.getBody());');
  L.push('    }');
  L.push('}');
  return L.join('\n');
}
// JS 对象的 headers 块（缩进 indent 个空格），供 axios/fetch/jquery/node 复用
function cgJsHeaders(L, hs, indent){
  const pad = new Array(indent + 1).join(' ');
  L.push(pad + 'headers: {');
  hs.forEach(function(p, i){
    L.push(pad + '  ' + jsStr(p[0]) + ': ' + jsStr(p[1]) + (i < hs.length - 1 ? ',' : ''));
  });
  L.push(pad + '},');
}
function cgJavascriptAxios(f){
  const r = cgReqParts(f); const L = [];
  L.push("const axios = require('axios');", '');
  L.push('const config = {');
  L.push("  method: '" + String(r.m).toLowerCase() + "',");
  L.push('  url: ' + jsStr(r.url) + ',');
  if(r.hs.length) cgJsHeaders(L, r.hs, 2);
  if(r.body) L.push('  data: ' + jsStr(r.body));
  L.push('};', '');
  L.push('axios(config)');
  L.push('  .then(function (response) { console.log(response.data); })');
  L.push('  .catch(function (error) { console.error(error); });');
  return L.join('\n');
}
function cgJavascriptFetch(f){
  const r = cgReqParts(f); const L = [];
  L.push('fetch(' + jsStr(r.url) + ', {');
  L.push("  method: '" + r.m + "',");
  if(r.hs.length) cgJsHeaders(L, r.hs, 2);
  if(r.body) L.push('  body: ' + jsStr(r.body));
  L.push('})');
  L.push('  .then(function (response) { return response.text(); })');
  L.push('  .then(function (text) { console.log(text); });');
  return L.join('\n');
}
function cgJavascriptJquery(f){
  const r = cgReqParts(f); const L = [];
  L.push('$.ajax({');
  L.push('  url: ' + jsStr(r.url) + ',');
  L.push("  method: '" + r.m + "',");
  if(r.hs.length) cgJsHeaders(L, r.hs, 2);
  if(r.body) L.push('  data: ' + jsStr(r.body) + ',');
  L.push('  success: function (result) { console.log(result); }');
  L.push('});');
  return L.join('\n');
}
function cgJavascriptXhr(f){
  const r = cgReqParts(f); const L = [];
  L.push('var xhr = new XMLHttpRequest();');
  L.push("xhr.open('" + r.m + "', " + jsStr(r.url) + ");");
  r.hs.forEach(function(p){ L.push('xhr.setRequestHeader(' + jsStr(p[0]) + ', ' + jsStr(p[1]) + ');'); });
  L.push('xhr.onload = function () { console.log(xhr.responseText); };');
  if(r.body) L.push('xhr.send(' + jsStr(r.body) + ');');
  else L.push('xhr.send();');
  return L.join('\n');
}
function cgKotlinOkHttp(f){
  const r = cgReqParts(f); const L = [];
  const ct = r.hs.filter(function(p){ return /^content-type$/i.test(p[0]); })[0];
  L.push('import okhttp3.*');
  L.push('');
  L.push('fun main() {');
  L.push('    val client = OkHttpClient()');
  L.push('');
  if(r.body){
    L.push('    val mediaType = "' + kotlinStr(ct ? ct[1] : 'text/plain') + '".toMediaType()');
    L.push('    val body = "' + kotlinStr(r.body) + '".toRequestBody(mediaType)');
    L.push('    val request = Request.Builder()');
  } else {
    L.push('    val request = Request.Builder()');
  }
  L.push('        .url("' + kotlinStr(r.url) + '")');
  L.push('        .method("' + r.m + '", ' + (r.body ? 'body' : 'null') + ')');
  r.hs.forEach(function(p){ L.push('        .addHeader("' + kotlinStr(p[0]) + '", "' + kotlinStr(p[1]) + '")'); });
  L.push('        .build()');
  L.push('');
  L.push('    val response = client.newCall(request).execute()');
  L.push('    println(response.body?.string())');
  L.push('}');
  return L.join('\n');
}
function cgNodeAxios(f){
  const r = cgReqParts(f); const L = [];
  L.push("const axios = require('axios');", '');
  L.push('const options = {');
  L.push("  method: '" + r.m + "',");
  L.push('  url: ' + jsStr(r.url) + ',');
  if(r.hs.length) cgJsHeaders(L, r.hs, 2);
  if(r.body) L.push('  data: ' + jsStr(r.body));
  L.push('};', '');
  L.push('axios.request(options).then(function (response) {');
  L.push('  console.log(response.data);');
  L.push('}).catch(function (error) {');
  L.push('  console.error(error);');
  L.push('});');
  return L.join('\n');
}
function cgNodeFetch(f){
  const r = cgReqParts(f); const L = [];
  L.push("const fetch = require('node-fetch');", '');
  L.push('fetch(' + jsStr(r.url) + ', {');
  L.push("  method: '" + r.m + "',");
  if(r.hs.length) cgJsHeaders(L, r.hs, 2);
  if(r.body) L.push('  body: ' + jsStr(r.body));
  L.push('})');
  L.push('  .then(function (res) { return res.text(); })');
  L.push('  .then(function (text) { console.log(text); });');
  return L.join('\n');
}
function cgNodeNative(f){
  const r = cgReqParts(f); const u = cgParseUrl(r.url); const L = [];
  L.push("const " + u.scheme + " = require('" + u.scheme + "');");
  L.push('');
  L.push('const options = {');
  L.push("  method: '" + r.m + "',");
  L.push('  hostname: ' + jsStr(u.hostname) + ',');
  L.push("  port: " + u.port + ',');
  L.push('  path: ' + jsStr(u.path) + ',');
  if(r.hs.length){
    L.push('  headers: {');
    r.hs.forEach(function(p, i){
      L.push('    ' + jsStr(p[0]) + ': ' + jsStr(p[1]) + (i < r.hs.length - 1 ? ',' : ''));
    });
    L.push('  },');
  }
  L.push('};', '');
  L.push('const req = ' + u.scheme + '.request(options, function (res) {');
  L.push("  res.on('data', function (chunk) { process.stdout.write(chunk); });");
  L.push('});');
  if(r.body) L.push('req.write(' + jsStr(r.body) + ');');
  L.push('req.end();');
  return L.join('\n');
}
function cgNodeRequest(f){
  const r = cgReqParts(f); const L = [];
  L.push("const request = require('request');", '');
  L.push('const options = {');
  L.push("  method: '" + r.m + "',");
  L.push('  url: ' + jsStr(r.url) + ',');
  if(r.hs.length) cgJsHeaders(L, r.hs, 2);
  if(r.body) L.push('  body: ' + jsStr(r.body));
  L.push('};', '');
  L.push('request(options, function (error, response, body) {');
  L.push('  console.log(body);');
  L.push('});');
  return L.join('\n');
}
function cgNodeUnirest(f){
  const r = cgReqParts(f); const L = [];
  const FN = { GET:'get', POST:'post', PUT:'put', DELETE:'delete', PATCH:'patch', HEAD:'head', OPTIONS:'options' };
  L.push("const unirest = require('unirest');", '');
  L.push(FN[r.m] ? 'unirest.' + FN[r.m] + '(' + jsStr(r.url) + ')'
                 : 'unirest("' + r.m + '", ' + jsStr(r.url) + ')');
  if(r.hs.length) cgJsHeaders(L, r.hs, 2);
  if(r.body) L.push('  .send(' + jsStr(r.body) + ')');
  L.push('  .end(function (response) {');
  L.push('    console.log(response.body);');
  L.push('  });');
  return L.join('\n');
}
function cgPhpGuzzle(f){
  const r = cgReqParts(f); const L = [];
  L.push('<?php');
  L.push('');
  L.push('$client = new \\GuzzleHttp\\Client();');
  L.push('');
  L.push('$response = $client->request("' + r.m + '", "' + phpEsc(r.url) + '", [');
  if(r.hs.length){
    L.push("    'headers' => [");
    r.hs.forEach(function(p, i){
      L.push('        "' + phpEsc(p[0]) + '" => "' + phpEsc(p[1]) + '"' + (i < r.hs.length - 1 ? ',' : ''));
    });
    L.push('    ],');
  }
  if(r.body) L.push("    'body' => \"" + phpEsc(r.body) + "\"");
  L.push(']);');
  L.push('');
  L.push('echo $response->getBody();');
  return L.join('\n');
}
function cgPythonNative(f){
  const r = cgReqParts(f); const u = cgParseUrl(r.url); const L = [];
  const cls = u.scheme === 'https' ? 'HTTPSConnection' : 'HTTPConnection';
  const hostPort = u.port ? (u.hostname + ':' + u.port) : u.hostname;
  L.push('import http.client');
  L.push('');
  L.push('conn = http.client.' + cls + '("' + hostPort + '")');
  L.push('payload = ' + pyStr(r.body));
  if(r.hs.length){
    L.push('');
    L.push('headers = {');
    r.hs.forEach(function(p){ L.push('    ' + pyStr(p[0]) + ': ' + pyStr(p[1]) + ','); });
    L.push('}');
  }
  L.push('');
  L.push('conn.request("' + r.m + '", "' + String(u.path).replace(/"/g, '\\"') + '", payload, '
    + (r.hs.length ? 'headers' : '{}') + ')');
  L.push('');
  L.push('res = conn.getresponse()');
  L.push('data = res.read()');
  L.push('print(data.decode("utf-8"))');
  return L.join('\n');
}

const CG_GENERATORS = {
  javaAsyncHttp: cgJavaAsyncHttp,
  javaHttpClient: cgJavaHttpClient,
  javaOkHttp: cgJavaOkHttp,
  javaUnirest: cgJavaUnirest,
  javascriptAxios: cgJavascriptAxios,
  javascriptFetch: cgJavascriptFetch,
  javascriptJquery: cgJavascriptJquery,
  javascriptXhr: cgJavascriptXhr,
  kotlinOkHttp: cgKotlinOkHttp,
  nodeAxios: cgNodeAxios,
  nodeFetch: cgNodeFetch,
  nodeNative: cgNodeNative,
  nodeRequest: cgNodeRequest,
  nodeUnirest: cgNodeUnirest,
  phpGuzzle: cgPhpGuzzle,
  pythonNative: cgPythonNative,
};
function codegenCode(f, id){
  const url = flowURL(f) || f.url || '';
  const m = String(f.method || 'GET').toUpperCase();
  const hs = cgHeaders(f);
  const body = f.reqBody || '';
  const L = [];
  const gen = CG_GENERATORS[id];
  if(gen) return gen(f);
  if(id === 'shell-curl') return cgShellCurl(f);
  if(id === 'c-curl'){
    L.push('#include <curl/curl.h>', '', 'CURL *hnd = curl_easy_init();', '');
    L.push('curl_easy_setopt(hnd, CURLOPT_CUSTOMREQUEST, "' + m + '");');
    L.push('curl_easy_setopt(hnd, CURLOPT_URL, "' + cgEsc(url) + '");', '');
    L.push('struct curl_slist *headers = NULL;');
    hs.forEach(function(p){ L.push('headers = curl_slist_append(headers, "' + cgEsc(p[0] + ': ' + p[1]) + '");'); });
    L.push('curl_easy_setopt(hnd, CURLOPT_HTTPHEADER, headers);');
    if(body){ L.push('', 'curl_easy_setopt(hnd, CURLOPT_POSTFIELDS, "' + cgEsc(body) + '");'); }
    L.push('', 'curl_easy_perform(hnd);', 'curl_easy_cleanup(hnd);');
    return L.join('\n');
  }
  if(id === 'go-native'){
    let theHost = null;
    L.push('package main', '', 'import (', '\t"fmt"', '\t"io"', '\t"net/http"');
    if(body) L.push('\t"strings"');
    L.push(')', '', 'func main() {');
    L.push('\turl := "' + cgEsc(url) + '"');
    L.push(body ? '\tpayload := strings.NewReader("' + cgEsc(body).replace(/\n/g, '\\n') + '")'
                : '\tvar payload io.Reader');
    L.push('\treq, _ := http.NewRequest("' + m + '", url, payload)');
    theHost = hs.filter(function(p){ return /^host$/i.test(p[0]); })[0];
    hs.forEach(function(p){ if(!/^host$/i.test(p[0])) L.push('\treq.Header.Add("' + cgEsc(p[0]) + '", "' + cgEsc(p[1]) + '")'); });
    if(theHost) L.push('\treq.Host = "' + cgEsc(theHost[1]) + '"');   // Header.Add("Host") 是空操作，必须走 req.Host
    L.push('', '\tres, _ := http.DefaultClient.Do(req)', '\tdefer res.Body.Close()',
           '\tbody, _ := io.ReadAll(res.Body)', '\tfmt.Println(res)', '\tfmt.Println(string(body))', '}');
    return L.join('\n');
  }
  if(id === 'php-curl'){
    L.push('<?php', '$curl = curl_init();', '', 'curl_setopt_array($curl, [');
    L.push('  CURLOPT_URL => "' + phpEsc(url) + '",');
    L.push('  CURLOPT_RETURNTRANSFER => true,');
    L.push('  CURLOPT_CUSTOMREQUEST => "' + m + '",');
    if(body) L.push('  CURLOPT_POSTFIELDS => "' + phpEsc(body) + '",');
    L.push('  CURLOPT_HTTPHEADER => [');
    hs.forEach(function(p){ L.push('    "' + phpEsc(p[0] + ': ' + p[1]) + '",'); });
    L.push('  ],', ']);', '');
    L.push('$response = curl_exec($curl);', '$err = curl_error($curl);', 'curl_close($curl);', '');
    L.push('if ($err) { echo "cURL Error: " . $err; } else { echo $response; }');
    return L.join('\n');
  }
  const FN = { GET:'get', POST:'post', PUT:'put', DELETE:'delete', HEAD:'head', PATCH:'patch', OPTIONS:'options' };
  L.push('import requests', '');
  L.push('url = "' + cgEsc(url) + '"', '');
  if(hs.length){
    L.push('headers = {');
    hs.forEach(function(p){ L.push('    ' + pyStr(p[0]) + ': ' + pyStr(p[1]) + ','); });
    L.push('}', '');
  }
  const tail = (hs.length ? ', headers=headers' : '') + (body ? ', data=' + pyStr(body) : '');
  if(FN[m]) L.push('response = requests.' + FN[m] + '(url' + tail + ')');
  else L.push('response = requests.request("' + m + '", url' + tail + ')');
  L.push('', 'print(response.text)');
  return L.join('\n');
}

function cgEscapeHtml(t){ return qEsc(t); }
// 只上两种颜色：字符串 / 注释（字符串优先 —— 同一行里它先出现就先被匹配，注释符在串内不会被误判）
// 2026-11-05：生成代码按目标语言着色（语言取 CODEGEN_TARGETS 的 ext）
function cgLangOf(id){
  const t = CODEGEN_TARGETS.filter(function(x){ return x.id === id; })[0];
  return (t && t.ext) ? t.ext : 'plain';
}
function cgRender(){
  const f = cgState.flow; if(!f) return;
  const code = codegenCode(f, cgState.target);
  cgState.code = code;
  const lines = qhlLines(code, cgLangOf(cgState.target));
  const host = $('#cgBody'); if(!host) return;
  host.innerHTML = lines.map(function(ln, i){
    return '<div class="cg-line"><span class="cg-lno">' + (i + 1) + '</span>'
         + '<span class="cg-ltext">' + (ln || ' ') + '</span></div>';
  }).join('');
}
function codegenOpen(f){
  if(!f) return;
  const url = flowURL(f) || f.url || '';
  if(!/^https?:\/\//i.test(url)){ toast(QI18N.t('fg.no_codegen_req')); return; }
  cgState.flow = f;
  const sel = $('#cgLang');
  if(sel){
    if(!sel.options.length){
      sel.innerHTML = CODEGEN_TARGETS.map(function(t){
        return '<option value="' + t.id + '">' + esc(t.label) + '</option>';
      }).join('');
    }
    sel.value = cgState.target;
  }
  cgRender();
  const d = $('#cgDlg'), ov = $('#cgOverlay');
  if(d) d.classList.add('show');
  if(ov) ov.classList.add('show');
}
function codegenClose(){
  const d = $('#cgDlg'), ov = $('#cgOverlay');
  if(d) d.classList.remove('show');
  if(ov) ov.classList.remove('show');
}
function cgTargetExt(){
  const t = CODEGEN_TARGETS.filter(function(x){ return x.id === cgState.target; })[0];
  return (t && t.ext) || 'txt';
}
function codegenSave(){
  if(!cgState.code) return;
  const blob = new Blob([cgState.code], { type: 'text/plain;charset=utf-8' });
  qingDownload('qing-codegen.' + cgTargetExt(), blob);
}
function codegenBind(){
  const sel = $('#cgLang');
  if(sel) sel.onchange = function(){ cgState.target = sel.value; cgRender(); };
  const ok = $('#cgOk');
  if(ok) ok.onclick = function(){ copyText(cgState.code, QI18N.t('fg.copied_code')); codegenClose(); };
  const sv = $('#cgSave'); if(sv) sv.onclick = codegenSave;
  const cc = $('#cgCancel'); if(cc) cc.onclick = codegenClose;
  const ov = $('#cgOverlay'); if(ov) ov.onclick = codegenClose;
  const tip = QI18N.t('fg.more_langs_tip');
  const hp = $('#cgInfo'); if(hp) hp.onclick = function(){ toast(tip); };
  // Esc 关闭（只在弹窗开着时接手，避免影响别处）
  document.addEventListener('keydown', function(e){
    if(e.key !== 'Escape') return;
    const d = $('#cgDlg'); if(!d || !d.classList.contains('show')) return;
    e.preventDefault(); codegenClose();
  });
}

// flowWithBody 保证拿到带正文的会话。
// 列表里下发的摘要在体积上有截断（大正文不下发），所以复制正文前可能要按 id 取一次详情。
async function flowWithBody(f){
  if(!f) return null;
  // 2026-11-19（复核 G3）：>512KB / 不捕获类型时 respBody 是**空串**、正文只在 resp.bin，
  // 所以不能只看「字段是否存在」—— 有落盘文件就必须补拉。
  const fileResp = !f.respBody && !f.respBodyBase64 && ((Number(f.respBodyFileSize) || 0) > 0 || !!f.respBodyFile);
  const fileReq  = !f.reqBody && !f.reqBodyBase64 && ((Number(f.reqBodyFileSize) || 0) > 0 || !!f.reqBodyFile);
  const source = flowSource(f);
  let full = f;
  if(f.reqBody === undefined || f.respBody === undefined || fileResp || fileReq){
    try{
      // 2026-11-19：按当前 tab 取数 —— 历史批次 tab 里会话在历史库，走实时接口必然 404，
      // 摘要的正文就会变成「无」。
      const r = await fetch(flowApiBase(f.id, source), { cache: 'no-store' });
      if(r.ok){ const d = await r.json(); const got = (d && (d.flow || d)) || null; if(got && got.id) full = got; }
    }catch(e){}
  }
  const out = rememberFlowSource((full === f) ? f : Object.assign({}, full), source);
  const respCt = String(out.respContentType || headerVal(out.respHeaders, 'content-type') || '');
  const reqCt = String(headerVal(out.reqHeaders, 'content-type') || '');
  // 二进制（图片/音视频/字体/压缩包…）只值得一句「已省略」，不值得把几十 MB 拉下来。
  if(!out.respBody && !out.respBodyBase64 && !BINARY_CT_RE.test(respCt)
     && ((Number(out.respBodyFileSize) || 0) > 0 || !!out.respBodyFile)){
    const t = await fetchBodyText(out, 'resp');
    if(t != null) out.respBody = t;
  }
  if(!out.reqBody && !out.reqBodyBase64 && !BINARY_CT_RE.test(reqCt)
     && ((Number(out.reqBodyFileSize) || 0) > 0 || !!out.reqBodyFile)){
    const t = await fetchBodyText(out, 'req');
    if(t != null) out.reqBody = t;
  }
  return out;
}
// fetchBodyText：取落盘正文（按 Content-Encoding 解码）的文本；失败 / 超 64MB / 二进制不可读返回 null。
// 端点：<当前数据源>/body/decoded（历史库与实时库都支持，请求侧带 ?side=req）。
async function fetchBodyText(f, side){
  try{
    const url = flowApiBase(f.id, flowSource(f)) + '/body/decoded' + (side === 'req' ? '?side=req' : '');
    const r = await fetch(url, { cache: 'no-store' });
    if(!r.ok) return null;
    const buf = await r.arrayBuffer();
    return new TextDecoder('utf-8').decode(buf);
  }catch(e){ return null; }
}

// flowRowText（2026-11-03 需求 7「行」）：把列表里这一行**当前显示**的列值按列序用 Tab 拼接。
// 直接读 DOM 而不重算：用户看到什么（含 0.175s / 3.84 KB 这类格式化文本）就复制什么，
// 且自动跟随用户自定义的列与列序。纯图标单元格（结果点）用其悬停提示兜底。
function flowRowText(f){
  if(!f) return '';
  const tr = document.querySelector('#flowBody tr[data-id="' + String(f.id).replace(/"/g, '\\"') + '"]');
  if(!tr) return '';
  return Array.from(tr.children).map(td => {
    let t = (td.textContent || '').replace(/\s+/g, ' ').trim();
    if(!t){
      const e = td.querySelector('[data-tip],[title]');
      t = e ? (e.getAttribute('data-tip') || e.getAttribute('title') || '') : (td.getAttribute('data-tip') || td.getAttribute('title') || '');
    }
    return t;
  }).join('\t');
}
// requestIdOf 取「X-Request-Id 类」头（先响应后请求；不区分大小写，兼容 request-id / trace-id / traceid）。
function requestIdOf(f){
  if(!f) return '';
  const pick = (hs) => {
    for(const h of (hs || [])){
      if(!h || h.length !== 2) continue;
      const k = String(h[0] || '').trim().toLowerCase().replace(/_/g, '-');
      if(k === 'x-request-id' || k === 'request-id' || k === 'x-trace-id' || k === 'trace-id'
         || k === 'traceid' || k === 'x-traceid'){
        return String(h[1] || '').trim();
      }
    }
    return '';
  };
  return pick(f.respHeaders) || pick(f.reqHeaders) || '';
}
// bodyForSummary 摘要里的正文兜底：二进制仍只给说明；**文本不再截断**（2026-11-19 定板）。
function bodyForSummary(text, contentType, hasBase64){
  const b = String(text == null ? '' : text);
  if(!b) return hasBase64 ? QI18N.t('fg.omitted_bin') : QI18N.t('fl.hl_none');
  if(bodyOpaqueForSearch(b, contentType)) return QI18N.t('fg.omitted_bin_size', { size: fmtSize(b.length) });
  return b;
}

// ---- 接口摘要（2026-12-10 优化：仅保留业务请求内容）----
// 1. x-www-form-urlencoded / GET query / multipart / 缺 Content-Type 的表单串：
//    - 优先识别 data 字段：仅当其值为合法 JSON 对象或数组（{...}/[...]）时直接提取该 JSON；
//    - 否则按内置保守黑名单过滤公共/设备噪音参数（全被过滤时兜底保留全部），
//      URL 解码后以 & 拼成单行；multipart 若含文件段或截断提示则保留占位并逐行展示。
// 2. application/json：顶层 data 为对象/数组或合法 JSON 对象/数组字符串时提取 data，否则保留原体。
// 3. 响应仍保留完整原始响应体（二进制省略）。
const SUMMARY_OMIT_MIN = 1024;   // base64 / 图片至少这么长才判定为二进制
const SUMMARY_NOISE_KEYS = new Set([
  'lj', 'lw', 'did', 'app_id', 'appid', 'ts', 'sign',
  'devinfo', 'devdetail', 'clientagent', 'nonce',
]);

// summaryLooksBinary：data 整体是图片或 base64 时返回 true（JSON 结构不在此列）。
function summaryLooksBinary(v){
  const t = String(v == null ? '' : v).trim();
  if(!t || t.length < SUMMARY_OMIT_MIN) return false;
  if(/^data:image\//i.test(t)) return true;
  if(/^(iVBORw0KGgo|\/9j\/|R0lGOD|UklGR|Qk0)/.test(t)) return true;
  return /^[A-Za-z0-9+/=\r\n]+$/.test(t) && !/[{}[\]:,"]/.test(t);
}
function summaryOmitted(v){
  return QI18N.t('fg.omitted_img_bin', { size: fmtSize(String(v == null ? '' : v).length) });
}
// summaryClipData：data 的统一出口（空 / 图片 / 文本）。
function summaryClipData(v){
  const t = String(v == null ? '' : v);
  if(!t) return QI18N.t('fl.hl_none');
  if(summaryLooksBinary(t)) return summaryOmitted(t);
  return t;   // 文本不限长度（2026-11-19 定板）
}
// summaryJsonContainerText：判断文本是否为合法 JSON 对象或数组（排除纯字符串/数字/布尔/null）。
function summaryJsonContainerText(v){
  const t = String(v == null ? '' : v).trim();
  if(!t || (t[0] !== '{' && t[0] !== '[')) return null;
  try{
    const o = JSON.parse(t);
    if(o && typeof o === 'object') return t;
  }catch(e){}
  return null;
}
// summaryJsonData：JSON 文本里取 data 字段；仅当 data 为对象/数组或合法 JSON 对象/数组字符串时提取。
function summaryJsonData(raw){
  try{
    const o = JSON.parse(raw);
    if(o && typeof o === 'object' && !Array.isArray(o) && Object.prototype.hasOwnProperty.call(o, 'data')){
      const v = o.data;
      if(v && typeof v === 'object'){
        return { found:true, text:JSON.stringify(v) };
      }
      if(typeof v === 'string'){
        const jt = summaryJsonContainerText(v);
        if(jt != null) return { found:true, text:jt };
      }
    }
  }catch(e){}
  return { found:false, text:'' };
}
// summaryParseQueryPairs：解析 query / form-urlencoded 为解码后的 [key, value] 列表。
function summaryParseQueryPairs(qs){
  const pairs = [];
  try{
    const usp = new URLSearchParams(qs);
    usp.forEach((v, k) => pairs.push([k, v]));
  }catch(e){}
  return pairs;
}
// summaryKvPairsText：表单 / Query 键值对统一提炼：
// 优先提取值为合法 JSON 对象/数组的 data；否则过滤内置噪音字段（全过滤则兜底保留全部），& 单行拼接。
function summaryKvPairsText(pairs){
  if(!pairs || !pairs.length) return '';
  for(let i = 0; i < pairs.length; i++){
    if(String(pairs[i][0] || '').toLowerCase() === 'data'){
      const jt = summaryJsonContainerText(pairs[i][1]);
      if(jt != null) return summaryClipData(jt);
    }
  }
  const kept = pairs.filter(p => !SUMMARY_NOISE_KEYS.has(String(p[0] || '').toLowerCase()));
  const list = kept.length ? kept : pairs;
  return list.map(p => p[0] + '=' + (summaryLooksBinary(p[1]) ? summaryOmitted(p[1]) : p[1])).join('&');
}
// summaryLooksFormEncoded：缺少/写错 Content-Type 时识别单行 k=v&k2=v2 表单串。
function summaryLooksFormEncoded(raw){
  const t = String(raw || '').trim();
  if(!t || /[\r\n]/.test(t)) return false;
  if(t[0] === '{' || t[0] === '[' || t[0] === '<') return false;
  if(t.indexOf('=') < 0) return false;
  return t.split('&').every(s => s && /^[^=\s<>]+=.*/.test(s));
}
// summaryQueryText：GET 等的实际 query 参数，走统一的 JSON data 优先 + 去噪 + & 单行输出。
function summaryQueryText(f){
  const path = flowPath(f) || '';
  const qi = path.indexOf('?');
  if(qi < 0) return '';
  const rawQs = path.slice(qi + 1);
  const pairs = summaryParseQueryPairs(rawQs);
  return pairs.length ? summaryKvPairsText(pairs) : rawQs;
}
// summaryFormText：x-www-form-urlencoded 走统一的 JSON data 优先 + 去噪 + & 单行输出。
function summaryFormText(raw){
  const pairs = summaryParseQueryPairs(raw);
  return pairs.length ? summaryKvPairsText(pairs) : '';
}
// binString / utf8Of：base64 → 「一字符一字节」的串（长度=真实字节数），再还原成 UTF-8 文本。
// 2026-11-19（复核 G4）：内存里的 reqBody 是**转义后文本**（不可打印字节变 \xNN，最多虚高 4 倍），
// 算文件段大小时不能用它；有 reqBodyBase64 就以真实字节为准。
function binString(b64){
  try{ return atob(String(b64 || '')); }catch(e){ return ''; }
}
function utf8Of(bin){
  try{
    const u = new Uint8Array(bin.length);
    for(let i=0;i<bin.length;i++) u[i] = bin.charCodeAt(i) & 0xff;
    return new TextDecoder('utf-8').decode(u);
  }catch(e){ return bin; }
}
// summaryMultipartText：multipart 文本段复用 JSON data 优先 + 黑名单去噪，文件段保留名称与真实大小占位。
// 2026-11-19（复核 G4 残留）：>512KB 的上传**没有** reqBodyBase64，只有 reqBodyRaw
// （原始字节前缀，1 字符 = 1 字节）与 reqBodyKept/reqBodySize ⇒ 三个都要认，
// 否则文件段大小会被 \xNN 转义虚高（最多 4 倍）且尾段整段丢失还看不出来。
function summaryMultipartText(f){
  const ctRaw = String(headerVal(f.reqHeaders, 'content-type') || '');
  const m = /boundary=(?:"([^"]+)"|([^;]+))/i.exec(ctRaw);
  if(!m) return '';
  const boundary = '--' + String(m[1] || m[2] || '').trim();
  const b64 = String(f.reqBodyBase64 || f.reqBodyRaw || '');
  const bin = b64 ? binString(b64) : '';
  const src = bin || String(f.reqBody == null ? '' : f.reqBody);
  const kept = Number(f.reqBodyKept) || 0;
  const total = Number(f.reqBodySize) || 0;
  const truncated = kept > 0 && total > kept;
  const textPairs = [];
  const fileLines = [];
  src.split(boundary).forEach(p => {
    const sep = p.indexOf('\r\n\r\n') >= 0 ? '\r\n\r\n' : '\n\n';
    const idx = p.indexOf(sep);
    if(idx < 0) return;
    const head = p.slice(0, idx);
    const nm = /name="([^"]*)"/i.exec(head);
    if(!nm) return;
    const val = p.slice(idx + sep.length).replace(/\r?\n$/, '');
    if(/filename="/i.test(head)) fileLines.push(nm[1] + '=' + QI18N.t('fg.file_entry', { prefix: truncated ? '≥ ' : '', size: fmtSize(val.length) }));
    else textPairs.push([nm[1], bin ? utf8Of(val) : val]);
  });
  const truncLine = truncated ? QI18N.t('fg.body_truncated', { total: fmtSize(total), kept: fmtSize(kept) }) : '';
  let jsonData = null;
  for(let i = 0; i < textPairs.length; i++){
    if(String(textPairs[i][0] || '').toLowerCase() === 'data'){
      const jt = summaryJsonContainerText(textPairs[i][1]);
      if(jt != null){ jsonData = summaryClipData(jt); break; }
    }
  }
  if(jsonData != null){
    const lines = [jsonData].concat(fileLines);
    if(truncLine) lines.push(truncLine);
    return lines.join('\n');
  }
  const filtered = textPairs.filter(p => !SUMMARY_NOISE_KEYS.has(String(p[0] || '').toLowerCase()));
  const usePairs = (filtered.length || fileLines.length) ? filtered : textPairs;
  const textFormatted = usePairs.map(p => p[0] + '=' + (summaryLooksBinary(p[1]) ? summaryOmitted(p[1]) : p[1]));
  if(!fileLines.length && !truncLine) return textFormatted.join('&');
  const lines = textFormatted.concat(fileLines);
  if(truncLine) lines.push(truncLine);
  return lines.join('\n');
}
// summaryRequestText：请求参数的摘要口径（仅保留业务请求内容）。
function summaryRequestText(f){
  const ctRaw = String(headerVal(f.reqHeaders, 'content-type') || '');
  const ct = ctRaw.toLowerCase();
  const raw = String(f.reqBody == null ? '' : f.reqBody);
  const b64 = String(f.reqBodyBase64 || f.reqBodyRaw || '');
  if(raw || b64){
    if(ct.indexOf('multipart/form-data') >= 0){
      const t = summaryMultipartText(f);   // boundary 区分大小写，必须用原文
      if(t) return t;
    }else if(ct.indexOf('application/x-www-form-urlencoded') >= 0){
      const t = summaryFormText(raw);
      if(t) return t;
    }else if(ct.indexOf('json') >= 0 || /^\s*[{[]/.test(raw)){
      const j = summaryJsonData(raw);
      if(j.found) return summaryClipData(j.text);
      return bodyForSummary(raw, ct);
    }else if(summaryLooksFormEncoded(raw)){
      const t = summaryFormText(raw);
      if(t) return t;
    }
    return bodyForSummary(raw, ct);
  }
  // 无 body（典型 GET）：按实际 query 参数提炼。
  const qs = summaryQueryText(f);
  if(qs) return qs;
  const reqSz = Number(f.reqBodySize) || Number(f.reqBodyFileSize) || 0;
  if(reqSz > 0 && BINARY_CT_RE.test(ct)) return QI18N.t('fg.omitted_bin_req', { size: fmtSize(reqSz) });
  if(f.reqBodyOmitted) return bodyOmittedText(f.reqBodyOmitted, reqSz, true);
  if(reqSz > 0) return QI18N.t('fg.req_body_unavailable', { size: fmtSize(reqSz) });
  return QI18N.t('fl.hl_none');
}
// summaryResponseText：响应给**完整原始响应体**（2026-11-19 定板：不再只取 data、不再 64KB 截断）；
// 二进制仍只给一行说明，避免把乱码粘出去。
function summaryResponseText(f){
  const raw = String(f.respBody == null ? '' : f.respBody);
  const ct = f.respContentType || headerVal(f.respHeaders, 'content-type') || '';
  // 真实字节数：优先 bodySize / 落盘文件大小（raw.length 是转义后文本长度，二进制时会虚高）
  const size = Number(f.respBodySize) || Number(f.respBodyFileSize) || raw.length;
  if(!raw){
    // 「按设计不取」（二进制 / 超限）必须说「已省略」，不能写成「取不到」——
    // 否则用户会以为抓包丢数据、跑去重试（复核第三轮）。0 字节 = 真的没有正文。
    if(size > 0 && (f.respBodyBase64 || BINARY_CT_RE.test(ct))) return QI18N.t('fg.omitted_bin_size', { size: fmtSize(size) });
    if(f.respBodyOmitted) return bodyOmittedText(f.respBodyOmitted, size, false);
    if(size > 0) return QI18N.t('fg.body_unavailable', { size: fmtSize(size) });
    return QI18N.t('fl.hl_none');
  }
  if(f.respBodyBase64 || bodyOpaqueForSearch(raw, ct)) return QI18N.t('fg.omitted_bin_size', { size: fmtSize(size) });
  return raw;
}
// bodyOmittedText：把后端的 omitted 机器码（too_large / binary_type / spool_failed / spool_evicted）
// 翻成中文并带上大小 —— 用户复制出去的是给人看的摘要，不能出现半截英文（2026-11-19）。
function bodyOmittedText(reason, size, isReq){
  const map = { too_large: QI18N.t('fg.reason_too_large'), binary_type: QI18N.t('fg.reason_binary_type'), spool_failed: QI18N.t('fg.reason_spool_failed'), spool_evicted: QI18N.t('fg.reason_spool_evicted') };
  const why = map[String(reason || '')] || String(reason || QI18N.t('fg.reason_not_captured'));
  return QI18N.t('fg.not_captured_fmt', { kind: isReq ? QI18N.t('fl.find_req_body') : QI18N.t('fg.body_word'), why: why, sizePart: Number(size) > 0 ? QI18N.t('fg.size_total_part', { size: fmtSize(Number(size)) }) : '' });
}
// flowSummaryText 生成「接口摘要」：路径（去参数）+ 请求参数 + 响应结果 + 请求id。
function flowSummaryText(f){
  if(!f) return '';
  return QI18N.t('fg.sum_path') + flowPath(f).split('?')[0] + '\n'
       + QI18N.t('fg.sum_req') + summaryRequestText(f) + '\n'
       + QI18N.t('fg.sum_resp') + summaryResponseText(f) + '\n'
       + QI18N.t('fg.sum_req_id') + (requestIdOf(f) || QI18N.t('fl.hl_none'));
}

const COPY_FIELD_LABELS = {
  url: 'URL', get domain(){ return QI18N.t('fx.domain'); }, get path(){ return QI18N.t('fc.path'); },
  get serverIp(){ return QI18N.t('fc.server_ip'); }, get clientIp(){ return QI18N.t('fl.find_client'); },
  get serverAddr(){ return QI18N.t('fx.server_addr'); }, get clientAddr(){ return QI18N.t('fx.client_addr'); },
  get line(){ return QI18N.t('fx.line'); }, get remark(){ return QI18N.t('fl.find_note'); }, get summary(){ return QI18N.t('fx.summary'); },
};
const COPY_DEDUPE_FIELDS = new Set(['domain', 'serverIp', 'clientIp', 'serverAddr', 'clientAddr']);

// copyFlowPart 复制会话的指定字段或摘要；传入数组且多于 1 条时按可见顺序批量复制。
async function copyFlowPart(target, kind){
  const list = Array.isArray(target) ? target.filter(Boolean) : (target ? [target] : []);
  if(!list.length) return;
  const hdrs = (hs) => (hs || []).filter(h => h && h.length === 2)
    .map(h => h[0] + ': ' + h[1]).join('\n');
  if(kind === 'selUrls'){ kind = 'url'; }
  if(list.length > 1){
    const label = COPY_FIELD_LABELS[kind] || QI18N.t('fg.content_fallback');
    if(kind === 'summary'){
      const fullList = [];
      const concurrency = 6;
      for(let i = 0; i < list.length; i += concurrency){
        const chunk = await Promise.all(list.slice(i, i + concurrency).map(x => flowWithBody(x)));
        fullList.push(...chunk);
      }
      const blocks = fullList.map(flowSummaryText).filter(Boolean);
      if(!blocks.length){ toast(QI18N.t('fg.no_summary_multi')); return; }
      copyText(blocks.join('\n\n'), QI18N.t('fg.copied_summary_multi', { n: blocks.length }));
      return;
    }
    if(COPY_FIELD_LABELS[kind]){
      const rawVals = list.map(x => flowCopyField(x, kind)).filter(Boolean);
      if(!rawVals.length){ toast(QI18N.t('fg.no_field_multi', { label: label })); return; }
      let vals = rawVals;
      const dedupe = COPY_DEDUPE_FIELDS.has(kind);
      if(dedupe){
        const seen = new Set();
        vals = [];
        rawVals.forEach(v => { if(!seen.has(v)){ seen.add(v); vals.push(v); } });
      }
      const unit = '';
      const suffix = (dedupe && vals.length < rawVals.length) ? QI18N.t('fg.deduped_suffix') : '';
      copyText(vals.join('\n'), QI18N.t('fg.copied_field_multi', { n: vals.length, label: label, suffix: suffix }));
      return;
    }
  }
  const f = list[0];
  if(kind === 'url'){ copyText(flowURL(f) || f.url || '', QI18N.t('fg.copied_label', { label: 'URL' })); return; }
  if(kind === 'domain'){ copyText(flowHost(f), QI18N.t('fg.copied_label', { label: QI18N.t('fx.domain') })); return; }
  if(kind === 'path'){ copyText(flowPath(f), QI18N.t('fg.copied_label', { label: QI18N.t('fc.path') })); return; }
  if(kind === 'serverIp'){ copyText(f.serverIP || '', QI18N.t('fg.copied_label', { label: QI18N.t('fc.server_ip') })); return; }
  if(kind === 'clientIp'){ copyText(f.clientIP || '', QI18N.t('fg.copied_label', { label: QI18N.t('fl.find_client') })); return; }
  if(kind === 'serverAddr'){
    copyText(f.serverIP ? f.serverIP + (f.serverPort ? ':' + f.serverPort : '') : '', QI18N.t('fg.copied_label', { label: QI18N.t('fx.server_addr') })); return;
  }
  if(kind === 'clientAddr'){
    copyText(f.clientAddr || (f.clientIP ? f.clientIP + (f.clientPort ? ':' + f.clientPort : '') : ''), QI18N.t('fg.copied_label', { label: QI18N.t('fx.client_addr') })); return;
  }
  if(kind === 'line'){ copyText(flowRowText(f), QI18N.t('fg.copied_label', { label: QI18N.t('fx.line') })); return; }
  if(kind === 'remark'){ copyText(f.remark || '', QI18N.t('fg.copied_label', { label: QI18N.t('fl.find_note') })); return; }
  if(kind === 'summary'){
    const full = await flowWithBody(f);
    copyText(flowSummaryText(full), QI18N.t('fg.copied_label', { label: QI18N.t('fx.summary') }));
    return;
  }
  if(kind === 'reqHeaders'){ copyText(hdrs(f.reqHeaders), QI18N.t('fg.copied_label', { label: QI18N.t('fl.find_req_header') })); return; }
  if(kind === 'respHeaders'){ copyText(hdrs(f.respHeaders), QI18N.t('fg.copied_label', { label: QI18N.t('fl.find_resp_header') })); return; }
  const full = await flowWithBody(f);
  if(kind === 'reqBody'){ copyText(full.reqBody || '', QI18N.t('fg.copied_label', { label: QI18N.t('fl.find_req_body') })); return; }
  if(kind === 'respBody'){ copyText(full.respBody || '', QI18N.t('fg.copied_label', { label: QI18N.t('fl.find_resp_body') })); return; }
  if(kind === 'allText'){
    const head = `${String(full.method || 'GET').toUpperCase()} ${flowURL(full) || full.url || ''}\n`;
    const st = full.statusCode ? `HTTP ${full.statusCode} ${statusReasonText(full.statusCode, full.statusText)}\n`.replace(/ \n$/, '\n') : '';
    copyText(
      head
      + QI18N.t('fg.hdr_req_headers') + '\n' + hdrs(full.reqHeaders) + '\n\n'
      + QI18N.t('fg.hdr_req_body') + '\n' + (full.reqBody || '') + '\n\n'
      + st
      + QI18N.t('fg.hdr_resp_headers') + '\n' + hdrs(full.respHeaders) + '\n\n'
      + QI18N.t('fg.hdr_resp_body') + '\n' + (full.respBody || ''),
      QI18N.t('fg.copied_all'));
  }
}

// runSelectAction「选择」子菜单的三个动作，都作用于当前可见列表。
function runSelectAction(kind){
  const rows = (typeof sortedFlows === 'function' ? sortedFlows() : (state.flows || []))
    .filter(typeof passFilter === 'function' ? passFilter : () => true);
  if(!rows.length){ toast(QI18N.t('fg.list_no_flows')); return; }
  if(kind === 'all'){ selectAllFlows(); return; }
  if(kind === 'invert'){
    const had = new Set(state.selectedIds || []);
    const next = rows.filter(r => !had.has(r.id)).map(r => r.id);
    state.selectedIds = new Set(next);
    state.selectedId = next[0] || null;
    state.selAnchor = next[0] || null;
    paintSelection(); renderDetail(); updateSelCount();
    toast(QI18N.t('fg.inverted_n', { n: next.length }));
    return;
  }
  if(kind === 'samehost'){
    const picked = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : (curFlow() ? [curFlow()] : []);
    const hosts = [];
    const hostSet = new Set();
    picked.forEach(x => { const h = flowHost(x); if(h && !hostSet.has(h)){ hostSet.add(h); hosts.push(h); } });
    if(!hostSet.size) return;
    const hit = rows.filter(r => hostSet.has(flowHost(r))).map(r => r.id);
    state.selectedIds = new Set(hit);
    state.selectedId = hit[0] || (picked[0] && picked[0].id) || null;
    state.selAnchor = hit[0] || null;
    paintSelection(); renderDetail(); updateSelCount();
    const tip = hosts.length === 1 ? (' (' + hosts[0] + ')') : QI18N.t('fg.same_host_multi', { n: hosts.length });
    toast(QI18N.t('fg.selected_same_host', { n: hit.length, tip: tip }));
  }
}

// replayFlowsN 统一处理单条与多选批量重发（含次数、延迟、间隔与代理选项）。
async function replayFlowsN(flows, count, delayMs, intervalMs, direct, pool){
  const list = Array.isArray(flows) ? flows.filter(Boolean) : (flows ? [flows] : []);
  if(!list.length) return;
  if(list.length === 1){
    await replayFlowN(list[0], count, delayMs, intervalMs, direct, pool);
    return;
  }
  const playable = list.filter(x => replayBlockReason(x) === '');
  const skipped = list.length - playable.length;
  if(!playable.length){
    toast(QI18N.t('fg.none_replayable', { reason: replayBlockReason(list[0]) }));
    return;
  }
  const n = Math.max(1, Math.min(100, parseInt(count, 10) || 1));
  const d = Math.max(0, Math.min(60000, parseInt(delayMs, 10) || 0));
  const iv = Math.max(0, Math.min(60000, parseInt(intervalMs, 10) || 0));
  const total = playable.length * n;
  // 总重发次数设上限，避免大批量多选误点高次数把目标服务和内核内存打满。
  if(total > 100){
    toast(QI18N.t('fg.batch_limit_exceeded', { a: playable.length, b: n, total: total }));
    return;
  }
  const skipNote = skipped ? QI18N.t('fg.skip_unreplayable', { n: skipped }) : '';
  if(n === 1 && d === 0 && iv === 0 && !direct && pool !== false){
    const inBatch = isBatchTab();
    const source = currentBatchId();
    let payload;
    try{
      const full = source && !isFavTabId(source)
        ? await Promise.all(playable.map(x => archiveReplayFlow(rememberFlowSource(x, source))))
        : playable;
      payload = inBatch
        ? { specs: full.map(specFromLocalFlow), concurrency: 4 }
        : { ids: playable.map(x => x.id), concurrency: 4 };
    }catch(e){ toast(QI18N.t('fa.batch_resend_failed', { msg: e.message })); return; }
    try{
      const r = await replayPost('/api/replay-batch', payload);
      const ok = (r && r.ok) || 0, failed = (r && r.failed) || 0;
      if(!failed){ toast(QI18N.t('fa.batch_resend_ok', { ok: ok }) + skipNote); return; }
      const reason = ((r && r.results) || []).filter(x => x.error).slice(0, 2).map(x => x.error).join('；');
      toast(QI18N.t('fa.batch_resend_partial', { ok: ok, failed: failed, reason: reason }) + skipNote);
    }catch(e){ toast(QI18N.t('fa.batch_resend_failed', { msg: coreErrText(e) })); }
    return;
  }
  let okCount = 0, asyncScheduled = 0, failCount = 0;
  for(const item of playable){
    let body;
    try{
      body = flowSource(item) && !isFavTabId(flowSource(item))
        ? { spec: specFromLocalFlow(await archiveReplayFlow(item)) }
        : { ids: [item.id] };
    }catch(e){ failCount++; continue; }
    if(n > 1 || d > 0 || iv > 0){ body.count = n; body.delayMs = d; body.intervalMs = iv; }
    if(direct || pool === false){
      body.spec = Object.assign({}, body.spec || {}, { proxy: direct ? 'direct' : '' });
      if(pool === false) body.spec.pool = false;
    }
    try{
      const r = await replayPost('/api/replay', body);
      if(!r || !r.ok){ failCount++; continue; }
      if(r.async){ asyncScheduled += (r.scheduled || n); } else { okCount++; }
    }catch(e){ failCount++; }
  }
  if(asyncScheduled > 0){
    toast(QI18N.t('fg.batch_resend_started', { flows: playable.length, n: n, total: asyncScheduled, failPart: failCount ? QI18N.t('fg.fail_part', { n: failCount }) : '', skipPart: skipNote })
      );
    return;
  }
  if(failCount){
    toast(QI18N.t('fg.batch_resend_summary', { ok: okCount, fail: failCount, skipPart: skipNote }));
    return;
  }
  toast(QI18N.t('fg.batch_resend_done_skip', { ok: okCount, skipPart: skipNote }));
}

// replayFlowN 按次数重发一条会话。
//
// 与「编辑并重发」的区别：这里**不改请求内容**，只是把同一条请求发 N 次，
// 每次生成一条独立的新会话（id 与时间都是新的）。详情见 proxy/replay.go 的 ReplayRepeated。
async function replayFlowN(f, count, delayMs, intervalMs, direct, pool){
  const why = replayBlockReason(f); if(why){ toast(why); return; }
  const n = Math.max(1, Math.min(100, parseInt(count, 10) || 1));
  const d = Math.max(0, Math.min(60000, parseInt(delayMs, 10) || 0));
  const iv = Math.max(0, Math.min(60000, parseInt(intervalMs, 10) || 0));
  let body;
  try{ body = flowSource(f) && !isFavTabId(flowSource(f)) ? {spec:specFromLocalFlow(await archiveReplayFlow(f))} : {ids:[f.id]}; }
  catch(e){ toast(QI18N.t('fa.resend_failed_msg', { msg: e.message })); return; }
  if(n > 1 || d > 0 || iv > 0){ body.count = n; body.delayMs = d; body.intervalMs = iv; }
  if(direct || pool === false){
    body.spec = Object.assign({}, body.spec || {}, { proxy: direct ? 'direct' : '' });
    if(pool === false) body.spec.pool = false;
  }
  try{
    const r = await replayPost('/api/replay', body);
    if(!r || !r.ok){ toast(QI18N.t('fa.resend_failed_msg', { msg: (r && r.error) || QI18N.t('fa.unknown_error') })); return; }
    if(r.async){
      toast(QI18N.t('fg.resend_scheduled', { n: r.scheduled, ivPart: iv > 0 ? QI18N.t('fg.interval_part', { ms: iv }) : '' }));
      return;
    }
    const nid = r.flow && r.flow.id;
    if(nid){ selectOne(nid); openDetail(); }
    toast(QI18N.t('fg.resent_one', { idPart: nid ? ' (' + nid + ')' : '' }));
  }catch(e){ toast(QI18N.t('fa.resend_failed_msg', { msg: coreErrText(e) })); }
}
