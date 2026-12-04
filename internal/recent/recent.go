package recent

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Record stores non-sensitive metadata for one pseudo-stream request.
type Record struct {
	ID            string `json:"id"`
	Time          string `json:"time"`
	AuthLabel     string `json:"auth_label,omitempty"`
	Model         string `json:"model"`
	UpstreamModel string `json:"upstream_model"`
	SourceFormat  string `json:"source_format,omitempty"`
	Stream        bool   `json:"stream"`
	Status        int    `json:"status"`
	DurationMs    int64  `json:"duration_ms"`
	Error         string `json:"error,omitempty"`
}

// Ring keeps the most recent N records in memory.
type Ring struct {
	mu      sync.Mutex
	max     int
	records []Record
	seq     atomic.Uint64
}

// New creates a ring buffer with capacity max.
func New(max int) *Ring {
	return &Ring{max: max}
}

// Resize updates the maximum retained record count.
func (r *Ring) Resize(max int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if max < 0 {
		max = 0
	}
	r.max = max
	if r.max == 0 {
		r.records = nil
		return
	}
	if len(r.records) > r.max {
		r.records = append([]Record(nil), r.records[len(r.records)-r.max:]...)
	}
}

// Size returns the configured buffer capacity.
func (r *Ring) Size() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.max
}

// Add appends one completed record.
func (r *Ring) Add(rec Record) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.max <= 0 {
		return
	}
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("ps-%d", r.seq.Add(1))
	}
	if rec.Time == "" {
		rec.Time = time.Now().Format("15:04:05")
	}
	r.records = append(r.records, rec)
	if len(r.records) > r.max {
		r.records = r.records[len(r.records)-r.max:]
	}
}

// List returns records newest-first.
func (r *Ring) List() []Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.records)
	out := make([]Record, n)
	for i := 0; i < n; i++ {
		out[i] = r.records[n-1-i]
	}
	return out
}

// Page renders a minimal management page that fetches records via the authenticated management API.
func Page(apiPath string) []byte {
	html := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Gemini 伪流式 · 最近请求</title>
<style>
body{font-family:system-ui,-apple-system,sans-serif;margin:16px;background:#0f172a;color:#e2e8f0}
h2{margin:0 0 12px;font-size:18px}
table{width:100%%;border-collapse:collapse;font-size:13px;background:#1e293b;border-radius:8px;overflow:hidden}
th,td{padding:8px 10px;border-bottom:1px solid #334155;text-align:left}
th{background:#0b1220;color:#94a3b8}
.ok{color:#4ade80}.err{color:#f87171}
button{background:#3b82f6;color:#fff;border:0;padding:6px 12px;border-radius:6px;cursor:pointer;margin-bottom:10px}
</style>
</head>
<body>
<h2>Gemini 伪流式渠道 · 最近请求（仅内存元数据，不记正文）</h2>
<button onclick="load()">刷新</button>
<table><thead><tr><th>时间</th><th>凭据</th><th>请求模型</th><th>上游模型</th><th>来源</th><th>流式</th><th>状态</th><th>耗时(ms)</th><th>备注</th></tr></thead><tbody id="tb"></tbody></table>
<script>
const api = %q;
async function load(){
  const headers = {};
  const k = localStorage.getItem('management_key') || localStorage.getItem('cpa_management_key') || '';
  if (k) headers['Authorization'] = 'Bearer ' + k;
  const r = await fetch(api, {headers, credentials:'include'});
  if (!r.ok) { document.getElementById('tb').innerHTML = '<tr><td colspan="9">加载失败: HTTP ' + r.status + '</td></tr>'; return; }
  const d = await r.json();
  const rows = (d.records || []).map(x =>
    '<tr><td>'+esc(x.time)+'</td><td>'+esc(x.auth_label||'-')+'</td><td>'+esc(x.model)+'</td><td>'+esc(x.upstream_model)+'</td><td>'+esc(x.source_format||'-')+'</td><td>'+(x.stream?'是':'否')+'</td><td class="'+(x.status>=200&&x.status<300?'ok':'err')+'">'+x.status+'</td><td>'+x.duration_ms+'</td><td>'+esc(x.error||'')+'</td></tr>'
  ).join('');
  document.getElementById('tb').innerHTML = rows || '<tr><td colspan="9">暂无记录</td></tr>';
}
function esc(s){ return String(s||'').replace(/[&<>"]/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c])); }
load();
</script>
</body>
</html>`, apiPath)
	return []byte(html)
}
