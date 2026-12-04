package recent

import (
	"encoding/json"
	"fmt"
)

// PanelPage renders the unified management page with "Credentials" (create/edit/copy/delete)
// and "Recent Requests" tabs. It works seamlessly inside oh-my-cpa (zero-config session auth)
// as well as CPA's built-in management UI or standalone access.
func PanelPage(credsAPI, recentAPI, initialTab string) []byte {
	if initialTab != "recent" {
		initialTab = "credentials"
	}
	cfgJSON, _ := json.Marshal(map[string]string{
		"credsAPI":   credsAPI,
		"recentAPI":  recentAPI,
		"authAPI":    "/v0/management/auth-files",
		"statusAPI":  "/v0/management/auth-files/status",
		"initialTab": initialTab,
	})

	html := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<title>Gemini 伪流式 · 凭证与请求管理</title>
<style>
:root{
  --bg:#f5f6f8;--card:#ffffff;--fg:#1f2328;--mute:#6b7280;--line:#e5e7eb;--soft:#f1f3f5;
  --acc:#2563eb;--acc-soft:#e8effd;--ok:#16a34a;--ok-bg:#e8f7ee;--warn:#b45309;--warn-bg:#fef3e2;
  --bad:#dc2626;--bad-bg:#fdecec;--r:12px;--sh:0 1px 2px rgba(16,24,40,.06),0 1px 3px rgba(16,24,40,.08)
}
@media (prefers-color-scheme:dark){
  :root{
    --bg:#0f1115;--card:#171a20;--fg:#e6e8eb;--mute:#9aa3ad;--line:#262b33;--soft:#1f242d;
    --acc:#60a5fa;--acc-soft:#15233b;--ok:#4ade80;--ok-bg:#12301f;--warn:#fbbf24;--warn-bg:#33270e;
    --bad:#f87171;--bad-bg:#3a1717;--sh:none
  }
  .btn.primary{color:#0b1220}
}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;padding:18px 16px 40px}
.wrap{max-width:1120px;margin:0 auto}
.mono{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
.mute{color:var(--mute)}
header{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:14px}
h1{font-size:20px;line-height:1.3;margin:0;font-weight:650}
.sub{font-size:12px;color:var(--mute);margin-top:4px}
.tabs{display:inline-flex;gap:6px;background:var(--soft);border:1px solid var(--line);border-radius:10px;padding:4px}
.tab{appearance:none;border:0;background:transparent;color:var(--mute);padding:6px 14px;border-radius:7px;font:inherit;font-weight:550;cursor:pointer}
.tab.active{background:var(--card);color:var(--fg);box-shadow:var(--sh)}
.toolbar{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;margin-bottom:14px}
.toolbar-right{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.btn{appearance:none;border:1px solid var(--line);background:var(--card);color:var(--fg);border-radius:9px;height:34px;padding:0 12px;font:inherit;font-size:13px;font-weight:500;cursor:pointer;display:inline-flex;align-items:center;gap:6px}
.btn:hover{border-color:var(--acc)}
.btn:disabled{opacity:.5;cursor:not-allowed}
.btn.primary{background:var(--acc);border-color:var(--acc);color:#fff}
.btn.danger{color:var(--bad);border-color:var(--line)}
.btn.danger:hover{border-color:var(--bad);background:var(--bad-bg)}
.btn.sm{height:28px;padding:0 9px;font-size:12px;border-radius:7px}
.card{background:var(--card);border:1px solid var(--line);border-radius:var(--r);box-shadow:var(--sh)}
.banner{padding:10px 14px;border-radius:10px;font-size:13px;margin-bottom:12px}
.banner.err{background:var(--bad-bg);color:var(--bad)}
.banner.ok{background:var(--ok-bg);color:var(--ok)}
.banner.info{background:var(--acc-soft);color:var(--acc)}
.keybox{padding:14px;margin-bottom:14px}
.keybox .row{display:flex;gap:8px;margin-top:8px}
.input,.select,.textarea{width:100%%;border:1px solid var(--line);border-radius:9px;background:var(--soft);color:var(--fg);font:inherit;padding:8px 10px;outline:none}
.input:focus,.select:focus,.textarea:focus{border-color:var(--acc);background:var(--card)}
.textarea{min-height:140px;resize:vertical;font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:12px;line-height:1.45}
.cred-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(340px,1fr));gap:12px}
.cred-card{padding:15px;display:flex;flex-direction:column;gap:10px}
.cred-top{display:flex;align-items:flex-start;justify-content:space-between;gap:8px}
.cred-title{font-weight:650;font-size:15px;word-break:break-all}
.cred-file{font-size:12px;color:var(--mute);word-break:break-all;margin-top:2px}
.badges{display:flex;gap:6px;flex-wrap:wrap;align-items:center}
.tag{display:inline-flex;align-items:center;font-size:11px;padding:2px 8px;border-radius:999px;font-weight:550;white-space:nowrap}
.tag.ok{background:var(--ok-bg);color:var(--ok)}
.tag.warn{background:var(--warn-bg);color:var(--warn)}
.tag.bad{background:var(--bad-bg);color:var(--bad)}
.tag.info{background:var(--acc-soft);color:var(--acc)}
.tag.mute{background:var(--soft);color:var(--mute)}
.kv{display:grid;grid-template-columns:74px 1fr;gap:4px 10px;font-size:12.5px}
.kv .k{color:var(--mute)}
.kv .v{word-break:break-all}
.cred-actions{display:flex;gap:6px;flex-wrap:wrap;padding-top:8px;border-top:1px solid var(--line)}
.empty{padding:40px 16px;text-align:center;color:var(--mute);font-size:13.5px}
.editor{padding:18px;margin-bottom:16px}
.editor-head{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;margin-bottom:14px;padding-bottom:10px;border-bottom:1px solid var(--line)}
.editor-head h2{margin:0;font-size:16px}
.form-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
.field{display:flex;flex-direction:column;gap:5px}
.field.full{grid-column:1/-1}
.field label{font-size:12.5px;font-weight:600}
.hint{font-size:11.5px;color:var(--mute)}
.secret-row{display:flex;gap:6px}
.secret-row .input{flex:1}
.section{margin-top:16px;padding-top:14px;border-top:1px solid var(--line)}
.section-head{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;margin-bottom:10px}
.section-head h3{margin:0;font-size:14px}
.kv-row{display:grid;grid-template-columns:1fr 1.6fr auto;gap:8px;margin-bottom:8px;align-items:center}
.model-table-wrap{overflow-x:auto}
.model-table{width:100%%;border-collapse:collapse;font-size:12.5px;min-width:680px}
.model-table th,.model-table td{padding:6px;border-bottom:1px solid var(--line);text-align:left;vertical-align:middle}
.model-table th{color:var(--mute);font-weight:600;font-size:12px}
.model-table .input,.model-table .select{padding:5px 8px;font-size:12.5px}
.form-foot{display:flex;align-items:center;justify-content:flex-end;gap:8px;margin-top:16px;padding-top:14px;border-top:1px solid var(--line)}
.req-table-wrap{overflow-x:auto}
table.req{width:100%%;border-collapse:collapse;font-size:13px}
table.req th,table.req td{padding:9px 11px;border-bottom:1px solid var(--line);text-align:left}
table.req th{background:var(--soft);color:var(--mute);font-size:12px}
.switch{display:inline-flex;align-items:center;gap:6px;font-size:13px;color:var(--mute);cursor:pointer;user-select:none}
.check-inline{display:inline-flex;align-items:center;gap:6px;font-size:13px;cursor:pointer;user-select:none}
@media (max-width:720px){
  .form-grid{grid-template-columns:1fr}
  .cred-grid{grid-template-columns:1fr}
  .kv-row{grid-template-columns:1fr;gap:6px}
}
</style>
</head>
<body>
<div class="wrap">
  <header>
    <div>
      <h1>Gemini 伪流式渠道</h1>
      <div class="sub">作为独立认证凭证接入 CPA 原生多优先级调度，支持任意数量上游 API Key 与模型映射，保存即热生效。</div>
    </div>
    <div class="tabs">
      <button id="tab-credentials" class="tab" type="button">凭证管理</button>
      <button id="tab-recent" class="tab" type="button">最近请求</button>
    </div>
  </header>

  <div id="keybox" class="card keybox" hidden>
    <div><strong>需要 CPA 管理密钥</strong>（在 oh-my-cpa 面板内通常自动鉴权，无需填写）</div>
    <div class="row">
      <input id="mgmtKeyInput" class="input" type="password" placeholder="输入 CPA 管理密钥">
      <button id="saveKeyBtn" class="btn primary" type="button">确认</button>
    </div>
  </div>

  <div id="toast" class="banner" hidden></div>

  <!-- Credentials Tab -->
  <section id="panel-credentials" hidden>
    <div class="toolbar">
      <div class="mute" id="credCount">正在加载凭证…</div>
      <div class="toolbar-right">
        <button id="refreshCredsBtn" class="btn" type="button">刷新</button>
        <button id="newCredBtn" class="btn primary" type="button">+ 新增凭证</button>
      </div>
    </div>

    <div id="editorCard" class="card editor" hidden>
      <div class="editor-head">
        <h2 id="editorTitle">新增凭证</h2>
        <div class="toolbar-right">
          <select id="templateSelect" class="select" style="width:auto;min-width:190px;padding:5px 8px;font-size:12.5px" hidden>
            <option value="">从已有凭证导入模板…</option>
          </select>
          <button id="cancelEditorBtn" class="btn sm" type="button">取消</button>
        </div>
      </div>

      <div class="form-grid">
        <div class="field">
          <label for="fLabel">凭证标签（Label）</label>
          <input id="fLabel" class="input" placeholder="例如：my-gemini-backup">
          <div class="hint">面板中展示的友好名称</div>
        </div>
        <div class="field">
          <label for="fFileName">认证文件名（.json）</label>
          <input id="fFileName" class="input mono" placeholder="留空按标签自动生成，如 gemini-pseudostream-xxx.json">
          <div class="hint" id="fFileNameHint">仅允许字母、数字、点、下划线与连字符</div>
        </div>
        <div class="field">
          <label for="fBaseURL">上游地址（Base URL）*</label>
          <input id="fBaseURL" class="input mono" placeholder="https://api.example.com">
          <div class="hint">自动清理多余的 /v1beta 或 /models 后缀，防重复拼接</div>
        </div>
        <div class="field">
          <label for="fAPIKey">API 密钥（API Key）<span id="fKeyReq">*</span></label>
          <div class="secret-row">
            <input id="fAPIKey" class="input mono" type="password" autocomplete="new-password" placeholder="sk-your-api-key">
            <button id="toggleKeyBtn" class="btn" type="button">显示</button>
          </div>
          <div class="hint" id="fKeyHint">通过 x-goog-api-key 发送至上游</div>
        </div>
        <div class="field">
          <label for="fPriority">调度优先级（Priority）</label>
          <input id="fPriority" class="input mono" type="number" step="1" placeholder="-1">
          <div class="hint">数值越大越优先：10 优先 / 0 默认 / -1 故障兜底</div>
        </div>
        <div class="field">
          <label for="fAPIVersion">API 版本路径段</label>
          <input id="fAPIVersion" class="input mono" placeholder="v1beta">
          <div class="hint">默认 v1beta，留空继承插件默认设置</div>
        </div>
        <div class="field">
          <label for="fPrefix">模型前缀（可选）</label>
          <input id="fPrefix" class="input mono" placeholder="例如：backup（可留空）">
        </div>
        <div class="field">
          <label for="fProxyURL">独立代理（可选）</label>
          <input id="fProxyURL" class="input mono" placeholder="http://127.0.0.1:7890（可留空）">
        </div>
        <div class="field full">
          <label class="check-inline"><input id="fDisabled" type="checkbox"> 保存后暂时禁用此凭证（不参与调度）</label>
        </div>
      </div>

      <div class="section">
        <div class="section-head">
          <h3>自定义请求头（Headers，可选）</h3>
          <button id="addHeaderBtn" class="btn sm" type="button">+ 添加请求头</button>
        </div>
        <div id="headersList"></div>
        <div class="hint">同名键会覆盖插件全局 default_headers，例如自定义 User-Agent。</div>
      </div>

      <div class="section">
        <div class="section-head">
          <h3>模型别名映射（Models）</h3>
          <div class="toolbar-right">
            <button id="toggleModelModeBtn" class="btn sm" type="button">切换 JSON 编辑</button>
            <button id="addModelBtn" class="btn sm" type="button">+ 添加模型行</button>
          </div>
        </div>
        <div id="modelsTableBox" class="model-table-wrap">
          <table class="model-table">
            <thead>
              <tr>
                <th style="width:24%%">对外别名 (alias)</th>
                <th style="width:22%%">上游模型 (name)</th>
                <th style="width:14%%">思考等级</th>
                <th style="width:24%%">允许等级 (逗号分隔)</th>
                <th style="width:8%%">强制</th>
                <th style="width:8%%">操作</th>
              </tr>
            </thead>
            <tbody id="modelsBody"></tbody>
          </table>
        </div>
        <div id="modelsJsonBox" hidden>
          <textarea id="modelsJsonInput" class="textarea" placeholder='[{"alias":"gemini-2.5-pro-high","name":"gemini-2.5-pro","thinking_level":"HIGH","thinking_levels":["low","medium","high"]}]'></textarea>
        </div>
        <div class="hint" style="margin-top:6px">留空则继承插件全局 default_models；alias 决定 CPA 暴露给客户端的模型名，name 是实际发往上游的模型名。</div>
      </div>

      <div class="form-foot">
        <button id="cancelEditorBtn2" class="btn" type="button">取消</button>
        <button id="saveCredBtn" class="btn primary" type="button">保存凭证并立即生效</button>
      </div>
    </div>

    <div id="credList" class="cred-grid"></div>
  </section>

  <!-- Recent Requests Tab -->
  <section id="panel-recent" hidden>
    <div class="toolbar">
      <div class="mute" id="recentMeta">仅内存保留最近请求元数据，从不记录请求与回复正文。</div>
      <div class="toolbar-right">
        <label class="switch"><input id="autoRefresh" type="checkbox"> 自动刷新</label>
        <button id="refreshRecentBtn" class="btn primary" type="button">刷新</button>
      </div>
    </div>
    <div class="card req-table-wrap">
      <table class="req">
        <thead>
          <tr><th>时间</th><th>凭据</th><th>请求模型</th><th>上游模型</th><th>来源</th><th>流式</th><th>状态</th><th>耗时(ms)</th><th>备注</th></tr>
        </thead>
        <tbody id="recentBody"></tbody>
      </table>
    </div>
  </section>
</div>

<script>
const CFG = %s;
const SS_KEY = 'gemini-pseudostream-mgmt-key';
let activeTab = CFG.initialTab || 'credentials';
let credentials = [];
let editingMode = null; // 'create' | 'edit'
let editingFileName = '';
let modelJsonMode = false;
let autoTimer = null;

const $ = (id) => document.getElementById(id);

function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"]/g, (c) => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
}

function showToast(msg, kind) {
  const el = $('toast');
  if (!msg) { el.hidden = true; return; }
  el.textContent = msg;
  el.className = 'banner ' + (kind || 'info');
  el.hidden = false;
}

function readNativePanelKey() {
  try {
    const raw = localStorage.getItem('cli-proxy-auth');
    if (!raw) return '';
    let text = raw;
    if (raw.startsWith('enc::v1::')) {
      const salt = 'cli-proxy-api-webui::secure-storage|' + window.location.host + '|' + navigator.userAgent;
      const keyBytes = new TextEncoder().encode(salt);
      const bin = atob(raw.slice(9));
      const out = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i) ^ keyBytes[i %% keyBytes.length];
      text = new TextDecoder().decode(out);
    }
    const parsed = JSON.parse(text);
    const st = (parsed && parsed.state) || parsed || {};
    return typeof st.managementKey === 'string' ? st.managementKey : '';
  } catch (_) {
    return '';
  }
}

function getExplicitKey() {
  return sessionStorage.getItem(SS_KEY) || '';
}

async function apiFetch(url, opts) {
  const init = Object.assign({ cache: 'no-store' }, opts || {});
  const headers = Object.assign({}, init.headers || {});
  const explicitKey = getExplicitKey();
  if (explicitKey) {
    headers['Authorization'] = 'Bearer ' + explicitKey;
  }
  init.headers = headers;

  let res = await fetch(url, init);
  if (res.status === 401 && !explicitKey) {
    const panelKey = readNativePanelKey();
    if (panelKey) {
      sessionStorage.setItem(SS_KEY, panelKey);
      init.headers = Object.assign({}, headers, { 'Authorization': 'Bearer ' + panelKey });
      res = await fetch(url, init);
    }
  }
  if (res.status === 401) {
    $('keybox').hidden = false;
  } else {
    $('keybox').hidden = true;
  }
  return res;
}

function setTab(tab) {
  activeTab = tab;
  $('tab-credentials').classList.toggle('active', tab === 'credentials');
  $('tab-recent').classList.toggle('active', tab === 'recent');
  $('panel-credentials').hidden = tab !== 'credentials';
  $('panel-recent').hidden = tab !== 'recent';
  if (tab === 'credentials') {
    loadCredentials();
  } else {
    loadRecent();
  }
}

// ---------- Credentials List ----------

async function loadCredentials() {
  $('credCount').textContent = '正在加载凭证…';
  try {
    const res = await apiFetch(CFG.credsAPI);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      $('credCount').textContent = '加载失败';
      showToast('加载凭证失败：' + (data.error || ('HTTP ' + res.status)), 'err');
      return;
    }
    credentials = Array.isArray(data.credentials) ? data.credentials : [];
    renderCredentials();
    refreshTemplateOptions();
  } catch (err) {
    $('credCount').textContent = '加载失败';
    showToast('加载凭证出错：' + err.message, 'err');
  }
}

function renderCredentials() {
  $('credCount').textContent = '共 ' + credentials.length + ' 张 Gemini 伪流式凭证';
  const box = $('credList');
  if (!credentials.length) {
    box.innerHTML = '<div class="card empty" style="grid-column:1/-1">还没有配置 Gemini 伪流式凭证。<br><br>点击右上角 <strong>+ 新增凭证</strong>，填入上游地址、API Key 和模型映射即可立即生效。</div>';
    return;
  }
  box.innerHTML = credentials.map((c, idx) => {
    const prio = (c.priority === undefined || c.priority === null) ? 0 : c.priority;
    const modelCount = (c.models || []).length;
    const headerCount = c.headers ? Object.keys(c.headers).length : 0;
    const statusBadge = c.disabled
      ? '<span class="tag warn">已禁用</span>'
      : '<span class="tag ok">已启用</span>';
    const prioBadge = '<span class="tag info">priority: ' + esc(prio) + '</span>';
    const statsText = (c.success || 0) + ' 成功 / ' + (c.failed || 0) + ' 失败';
    return '<div class="card cred-card">'
      + '<div class="cred-top">'
      +   '<div>'
      +     '<div class="cred-title">' + esc(c.label || c.file_name) + '</div>'
      +     '<div class="cred-file mono">' + esc(c.file_name) + '</div>'
      +   '</div>'
      +   '<div class="badges">' + statusBadge + prioBadge + '</div>'
      + '</div>'
      + '<div class="kv">'
      +   '<div class="k">上游地址</div><div class="v mono">' + esc(c.base_url || '-') + '</div>'
      +   '<div class="k">API 密钥</div><div class="v mono">' + esc(c.api_key_masked || (c.has_api_key ? '***' : '未配置')) + '</div>'
      +   '<div class="k">模型映射</div><div class="v">' + (modelCount ? modelCount + ' 个映射' : '继承全局默认') + (headerCount ? ' · ' + headerCount + ' 个请求头' : '') + '</div>'
      +   '<div class="k">调用统计</div><div class="v mute">' + esc(statsText) + (c.api_version ? ' · ' + esc(c.api_version) : '') + '</div>'
      + '</div>'
      + '<div class="cred-actions">'
      +   '<button class="btn sm" type="button" data-act="edit" data-idx="' + idx + '">编辑</button>'
      +   '<button class="btn sm" type="button" data-act="clone" data-idx="' + idx + '">复制为新凭证</button>'
      +   '<button class="btn sm" type="button" data-act="toggle" data-idx="' + idx + '">' + (c.disabled ? '启用' : '禁用') + '</button>'
      +   '<button class="btn sm danger" type="button" data-act="delete" data-idx="' + idx + '">删除</button>'
      + '</div>'
      + '</div>';
  }).join('');

  box.querySelectorAll('button[data-act]').forEach((btn) => {
    btn.onclick = () => {
      const idx = Number(btn.dataset.idx);
      const item = credentials[idx];
      if (!item) return;
      const act = btn.dataset.act;
      if (act === 'edit') openEditor('edit', item);
      else if (act === 'clone') openEditor('create', item);
      else if (act === 'toggle') toggleCredential(item);
      else if (act === 'delete') deleteCredential(item);
    };
  });
}

function refreshTemplateOptions() {
  const sel = $('templateSelect');
  sel.innerHTML = '<option value="">从已有凭证导入模板…</option>' + credentials.map((c, idx) =>
    '<option value="' + idx + '">' + esc(c.label || c.file_name) + ' (' + ((c.models || []).length) + ' 模型)</option>'
  ).join('');
}

// ---------- Editor ----------

function openEditor(mode, source) {
  editingMode = mode;
  editingFileName = (mode === 'edit' && source) ? source.file_name : '';
  modelJsonMode = false;
  syncModelModeUI();
  showToast('');

  const isEdit = mode === 'edit';
  $('editorTitle').textContent = isEdit ? ('编辑凭证：' + (source.label || source.file_name)) : '新增 Gemini 伪流式凭证';
  $('templateSelect').hidden = isEdit || credentials.length === 0;
  $('templateSelect').value = '';

  $('fFileName').disabled = isEdit;
  $('fFileName').value = isEdit ? (source.file_name || '') : '';
  $('fFileNameHint').textContent = isEdit
    ? '编辑模式下文件名锁定；如需新文件名请使用「复制为新凭证」'
    : '留空则自动按标签生成 gemini-pseudostream-<标签>.json';

  $('fKeyReq').textContent = isEdit ? '（留空不改）' : '*';
  $('fAPIKey').value = '';
  $('fAPIKey').type = 'password';
  $('toggleKeyBtn').textContent = '显示';
  $('fAPIKey').placeholder = isEdit ? ('当前密钥：' + (source.api_key_masked || '***') + '，留空保持不变') : 'sk-your-api-key';
  $('fKeyHint').textContent = isEdit
    ? '出于安全考虑不回显完整明文密钥；留空保存将原样保留旧密钥'
    : '通过 x-goog-api-key 发送至上游';

  if (source) {
    $('fLabel').value = isEdit ? (source.label || '') : ((source.label || 'upstream') + '-copy');
    $('fBaseURL').value = source.base_url || '';
    $('fPriority').value = (source.priority === undefined || source.priority === null) ? -1 : source.priority;
    $('fAPIVersion').value = source.api_version || 'v1beta';
    $('fPrefix').value = source.prefix || '';
    $('fProxyURL').value = source.proxy_url || '';
    $('fDisabled').checked = isEdit ? !!source.disabled : false;
    renderHeaderRows(source.headers || {});
    renderModelRows(source.models || []);
  } else {
    $('fLabel').value = '';
    $('fBaseURL').value = '';
    $('fPriority').value = -1;
    $('fAPIVersion').value = 'v1beta';
    $('fPrefix').value = '';
    $('fProxyURL').value = '';
    $('fDisabled').checked = false;
    renderHeaderRows({});
    renderModelRows([]);
  }

  $('editorCard').hidden = false;
  $('editorCard').scrollIntoView({ behavior: 'smooth', block: 'start' });
}

function closeEditor() {
  $('editorCard').hidden = true;
  editingMode = null;
  editingFileName = '';
}

function renderHeaderRows(headersObj) {
  const box = $('headersList');
  box.innerHTML = '';
  const entries = Object.entries(headersObj || {});
  entries.forEach(([k, v]) => appendHeaderRow(k, v));
}

function appendHeaderRow(k, v) {
  const row = document.createElement('div');
  row.className = 'kv-row';
  row.innerHTML = '<input class="input mono hdr-k" placeholder="Header 名称，如 User-Agent" value="' + esc(k || '') + '">'
    + '<input class="input mono hdr-v" placeholder="Header 值" value="' + esc(v || '') + '">'
    + '<button class="btn sm danger" type="button">删除</button>';
  row.querySelector('button').onclick = () => row.remove();
  $('headersList').appendChild(row);
}

function collectHeaders() {
  const out = {};
  $('headersList').querySelectorAll('.kv-row').forEach((row) => {
    const k = row.querySelector('.hdr-k').value.trim();
    const v = row.querySelector('.hdr-v').value.trim();
    if (k && v) out[k] = v;
  });
  return out;
}

function renderModelRows(models) {
  const tb = $('modelsBody');
  tb.innerHTML = '';
  (models || []).forEach((m) => appendModelRow(m));
  $('modelsJsonInput').value = JSON.stringify(models || [], null, 2);
}

function appendModelRow(m) {
  const item = m || {};
  const tr = document.createElement('tr');
  const lvl = (item.thinking_level || '').toUpperCase();
  const levelsStr = Array.isArray(item.thinking_levels) ? item.thinking_levels.join(',') : '';
  const opts = ['', 'MINIMAL', 'LOW', 'MEDIUM', 'HIGH', 'XHIGH'].map((v) =>
    '<option value="' + v + '"' + (v === lvl ? ' selected' : '') + '>' + (v || '不指定') + '</option>'
  ).join('');
  tr.innerHTML =
    '<td><input class="input mono m-alias" placeholder="gemini-2.5-pro-high" value="' + esc(item.alias || '') + '"></td>'
    + '<td><input class="input mono m-name" placeholder="gemini-2.5-pro" value="' + esc(item.name || '') + '"></td>'
    + '<td><select class="select m-level">' + opts + '</select></td>'
    + '<td><input class="input mono m-levels" placeholder="low,medium,high,xhigh" value="' + esc(levelsStr) + '"></td>'
    + '<td style="text-align:center"><input type="checkbox" class="m-force"' + (item.force_thinking_level ? ' checked' : '') + '></td>'
    + '<td><button class="btn sm danger" type="button">删</button></td>';
  tr.querySelector('button').onclick = () => tr.remove();
  $('modelsBody').appendChild(tr);
}

function collectModelsFromTable() {
  const list = [];
  $('modelsBody').querySelectorAll('tr').forEach((tr) => {
    const alias = tr.querySelector('.m-alias').value.trim();
    const name = tr.querySelector('.m-name').value.trim();
    if (!alias && !name) return;
    const thinkingLevel = tr.querySelector('.m-level').value.trim();
    const rawLevels = tr.querySelector('.m-levels').value.trim();
    const thinkingLevels = rawLevels ? rawLevels.split(/[\s,]+/).map((s) => s.trim().toLowerCase()).filter(Boolean) : [];
    const force = tr.querySelector('.m-force').checked;
    const entry = { alias: alias || name, name: name || alias };
    if (thinkingLevel) entry.thinking_level = thinkingLevel;
    if (thinkingLevels.length) entry.thinking_levels = thinkingLevels;
    if (force) entry.force_thinking_level = true;
    list.push(entry);
  });
  return list;
}

function syncModelModeUI() {
  $('modelsTableBox').hidden = modelJsonMode;
  $('modelsJsonBox').hidden = !modelJsonMode;
  $('addModelBtn').hidden = modelJsonMode;
  $('toggleModelModeBtn').textContent = modelJsonMode ? '切换表格编辑' : '切换 JSON 编辑';
}

function collectModels() {
  if (modelJsonMode) {
    const raw = $('modelsJsonInput').value.trim();
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) throw new Error('模型映射 JSON 必须是数组');
    return parsed;
  }
  return collectModelsFromTable();
}

async function saveCredential() {
  showToast('');
  let models;
  try {
    models = collectModels();
  } catch (err) {
    showToast('模型映射格式错误：' + err.message, 'err');
    return;
  }

  const baseURL = $('fBaseURL').value.trim();
  const apiKey = $('fAPIKey').value.trim();
  if (!baseURL) { showToast('请填写上游地址（Base URL）', 'err'); $('fBaseURL').focus(); return; }
  if (editingMode === 'create' && !apiKey) { showToast('新增凭证时必须填写 API 密钥', 'err'); $('fAPIKey').focus(); return; }

  const rawPrio = $('fPriority').value.trim();
  let priority = null;
  if (rawPrio !== '') {
    const parsedPrio = Number(rawPrio);
    if (!Number.isInteger(parsedPrio)) { showToast('优先级必须是整数', 'err'); return; }
    priority = parsedPrio;
  }

  const payload = {
    create: editingMode === 'create',
    file_name: editingMode === 'edit' ? editingFileName : $('fFileName').value.trim(),
    label: $('fLabel').value.trim(),
    priority: priority,
    base_url: baseURL,
    api_key: apiKey,
    api_version: $('fAPIVersion').value.trim(),
    prefix: $('fPrefix').value.trim(),
    proxy_url: $('fProxyURL').value.trim(),
    disabled: $('fDisabled').checked,
    headers: collectHeaders(),
    models: models
  };

  $('saveCredBtn').disabled = true;
  try {
    const res = await apiFetch(CFG.credsAPI, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      showToast('保存失败：' + (data.error || ('HTTP ' + res.status)), 'err');
      return;
    }
    closeEditor();
    showToast('凭证已保存并热重载生效：' + (data.file_name || payload.file_name), 'ok');
    await loadCredentials();
  } catch (err) {
    showToast('保存请求失败：' + err.message, 'err');
  } finally {
    $('saveCredBtn').disabled = false;
  }
}

async function toggleCredential(item) {
  showToast('');
  const nextDisabled = !item.disabled;
  try {
    const res = await apiFetch(CFG.statusAPI, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: item.file_name, disabled: nextDisabled })
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      showToast('切换状态失败：' + (data.error || ('HTTP ' + res.status)), 'err');
      return;
    }
    showToast((nextDisabled ? '已禁用：' : '已启用：') + (item.label || item.file_name), 'ok');
    await loadCredentials();
  } catch (err) {
    showToast('切换状态出错：' + err.message, 'err');
  }
}

async function deleteCredential(item) {
  const display = (item.label ? item.label + ' (' + item.file_name + ')' : item.file_name);
  if (!confirm('确认删除凭证 ' + display + '？删除后会立即从 CPA 调度池移除。')) return;
  showToast('');
  try {
    const res = await apiFetch(CFG.authAPI + '?name=' + encodeURIComponent(item.file_name), {
      method: 'DELETE'
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      showToast('删除失败：' + (data.error || ('HTTP ' + res.status)), 'err');
      return;
    }
    if (editingMode === 'edit' && editingFileName === item.file_name) closeEditor();
    showToast('已删除凭证：' + item.file_name, 'ok');
    await loadCredentials();
  } catch (err) {
    showToast('删除请求出错：' + err.message, 'err');
  }
}

// ---------- Recent Requests ----------

async function loadRecent() {
  try {
    const res = await apiFetch(CFG.recentAPI);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      $('recentBody').innerHTML = '<tr><td colspan="9" class="empty">加载失败：HTTP ' + res.status + '</td></tr>';
      return;
    }
    const records = Array.isArray(data.records) ? data.records : [];
    $('recentMeta').textContent = '共 ' + records.length + ' 条（上限 ' + (data.size || 0) + ' 条，仅内存元数据，不记正文）';
    if (!records.length) {
      $('recentBody').innerHTML = '<tr><td colspan="9" class="empty">暂无经过 Gemini 伪流式渠道的请求记录</td></tr>';
      return;
    }
    $('recentBody').innerHTML = records.map((x) => {
      const ok = x.status >= 200 && x.status < 300;
      return '<tr>'
        + '<td class="mono">' + esc(x.time) + '</td>'
        + '<td>' + esc(x.auth_label || '-') + '</td>'
        + '<td class="mono">' + esc(x.model) + '</td>'
        + '<td class="mono">' + esc(x.upstream_model) + '</td>'
        + '<td>' + esc(x.source_format || '-') + '</td>'
        + '<td>' + (x.stream ? '是' : '否') + '</td>'
        + '<td><span class="tag ' + (ok ? 'ok' : 'bad') + '">' + esc(x.status) + '</span></td>'
        + '<td class="mono">' + esc(x.duration_ms) + '</td>'
        + '<td class="mute">' + esc(x.error || '') + '</td>'
        + '</tr>';
    }).join('');
  } catch (err) {
    $('recentBody').innerHTML = '<tr><td colspan="9" class="empty">加载出错：' + esc(err.message) + '</td></tr>';
  }
}

// ---------- Bindings ----------

$('tab-credentials').onclick = () => setTab('credentials');
$('tab-recent').onclick = () => setTab('recent');
$('refreshCredsBtn').onclick = loadCredentials;
$('newCredBtn').onclick = () => openEditor('create', null);
$('cancelEditorBtn').onclick = closeEditor;
$('cancelEditorBtn2').onclick = closeEditor;
$('saveCredBtn').onclick = saveCredential;
$('addHeaderBtn').onclick = () => appendHeaderRow('', '');
$('addModelBtn').onclick = () => appendModelRow({});
$('refreshRecentBtn').onclick = loadRecent;

$('toggleKeyBtn').onclick = () => {
  const inp = $('fAPIKey');
  const show = inp.type === 'password';
  inp.type = show ? 'text' : 'password';
  $('toggleKeyBtn').textContent = show ? '隐藏' : '显示';
};

$('templateSelect').onchange = () => {
  const idx = $('templateSelect').value;
  if (idx === '') return;
  const tpl = credentials[Number(idx)];
  if (!tpl) return;
  if (!$('fBaseURL').value.trim()) $('fBaseURL').value = tpl.base_url || '';
  if (tpl.priority !== undefined && tpl.priority !== null) $('fPriority').value = tpl.priority;
  if (tpl.api_version) $('fAPIVersion').value = tpl.api_version;
  renderHeaderRows(tpl.headers || {});
  renderModelRows(tpl.models || []);
  showToast('已从「' + (tpl.label || tpl.file_name) + '」导入模板，填入新名称与 API Key 即可保存', 'info');
};

$('toggleModelModeBtn').onclick = () => {
  if (!modelJsonMode) {
    const current = collectModelsFromTable();
    $('modelsJsonInput').value = JSON.stringify(current, null, 2);
    modelJsonMode = true;
  } else {
    try {
      const parsed = collectModels();
      renderModelRows(parsed);
      modelJsonMode = false;
    } catch (err) {
      showToast('JSON 格式有误，无法切回表格：' + err.message, 'err');
      return;
    }
  }
  syncModelModeUI();
};

$('saveKeyBtn').onclick = () => {
  const v = $('mgmtKeyInput').value.trim();
  if (!v) return;
  sessionStorage.setItem(SS_KEY, v);
  $('mgmtKeyInput').value = '';
  $('keybox').hidden = true;
  if (activeTab === 'credentials') loadCredentials();
  else loadRecent();
};

$('autoRefresh').onchange = () => {
  clearInterval(autoTimer);
  autoTimer = null;
  if ($('autoRefresh').checked) {
    autoTimer = setInterval(() => {
      if (activeTab === 'recent' && !document.hidden) loadRecent();
    }, 5000);
  }
};

setTab(activeTab);
</script>
</body>
</html>`, string(cfgJSON))
	return []byte(html)
}
