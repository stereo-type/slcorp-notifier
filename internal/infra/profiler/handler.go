package profiler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type Handler struct{ store *Store }

func NewHandler(store *Store) *Handler { return &Handler{store: store} }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/debug/profiler")

	switch {
	case path == "" || path == "/":
		if r.URL.Query().Get("clear") == "1" {
			h.store.Clear()
			http.Redirect(w, r, "/debug/profiler", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, pageHTML)
	case path == "/api/traces":
		h.apiProfiles(w)
	case strings.HasPrefix(path, "/api/traces/"):
		h.apiProfile(w, strings.TrimPrefix(path, "/api/traces/"))
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) apiProfiles(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h.store.RecentRows())
}

func (h *Handler) apiProfile(w http.ResponseWriter, id string) {
	profile := h.store.Get(id)
	if profile == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(profile.Detail())
}

const pageHTML = `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Remarka Profiler</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#0d1117;color:#c9d1d9;font:13px/1.45 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}header{height:48px;display:flex;align-items:center;gap:16px;padding:0 18px;background:#161b22;border-bottom:1px solid #30363d;position:sticky;top:0;z-index:5}h1{font-size:15px;margin:0;color:#f0f6fc}.stats{display:flex;gap:10px;color:#8b949e;flex:1}.stat b{color:#f0f6fc}.btn{border:1px solid #30363d;background:#21262d;color:#c9d1d9;border-radius:5px;padding:5px 9px;text-decoration:none;cursor:pointer;font:inherit}.btn:hover{border-color:#58a6ff;background:#30363d}.layout{display:grid;grid-template-rows:minmax(190px,38vh) 1fr;height:calc(100vh - 48px)}.table-wrap{overflow:auto;border-bottom:2px solid #30363d}table{width:100%;border-collapse:collapse}th{position:sticky;top:0;background:#161b22;color:#8b949e;text-align:left;text-transform:uppercase;font-size:11px;font-weight:600;padding:7px 10px;border-bottom:1px solid #30363d}td{padding:7px 10px;border-bottom:1px solid #21262d;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:420px}tr{cursor:pointer}tbody tr:hover{background:#161b22}tbody tr.active{background:#1c2a3a;border-left:3px solid #58a6ff}.method{font-weight:700;border-radius:3px;padding:2px 6px}.GET{background:#1f3a23;color:#3fb950}.POST{background:#1a2d42;color:#58a6ff}.PUT{background:#3a3218;color:#d29922}.DELETE{background:#3a1e22;color:#f85149}.status-ok{color:#3fb950}.status-warn{color:#d29922}.status-err{color:#f85149}.pill{display:inline-block;border:1px solid #30363d;border-radius:999px;padding:1px 7px;color:#8b949e}.detail{overflow:auto;padding:14px 18px}.empty{display:flex;align-items:center;justify-content:center;height:100%;color:#8b949e}.summary{display:grid;grid-template-columns:repeat(6,minmax(120px,1fr));gap:10px;margin-bottom:12px}.card{border:1px solid #30363d;background:#161b22;border-radius:6px;padding:10px}.card .label{color:#8b949e;font-size:11px;text-transform:uppercase}.card .value{font-size:18px;color:#f0f6fc;margin-top:3px}.tabs{display:flex;gap:6px;border-bottom:1px solid #30363d;margin-bottom:12px}.tab{padding:8px 10px;border:0;border-bottom:2px solid transparent;background:transparent;color:#8b949e;cursor:pointer;font:inherit}.tab.active{color:#f0f6fc;border-color:#58a6ff}.panel{display:none}.panel.active{display:block}.grid2{display:grid;grid-template-columns:1fr 1fr;gap:12px}.section{border:1px solid #30363d;border-radius:6px;background:#0f141b;margin-bottom:12px}.section h3{font-size:12px;text-transform:uppercase;color:#8b949e;padding:8px 10px;margin:0;border-bottom:1px solid #30363d}.section .body{padding:10px}.kv{display:grid;grid-template-columns:170px 1fr;gap:6px 12px}.kv .k{color:#8b949e}pre{margin:0;white-space:pre-wrap;word-break:break-word;background:#05080d;border:1px solid #30363d;border-radius:5px;padding:10px;max-height:360px;overflow:auto}.copybar{display:flex;justify-content:flex-end;margin-bottom:8px}.event{display:grid;grid-template-columns:80px 90px 1fr 90px;gap:10px;border-bottom:1px solid #21262d;padding:7px 0}.event:last-child{border-bottom:0}.type-db{color:#3fb950}.type-redis{color:#f0883e}.type-kafka{color:#bc8cff}.type-request,.type-response{color:#58a6ff}.error{color:#f85149}.muted{color:#8b949e}.small{font-size:11px}.badge{font-size:11px;border-radius:3px;padding:1px 5px;background:#21262d;color:#8b949e}.sql{color:#e6edf3}.nowrap{white-space:nowrap}
</style>
</head>
<body>
<header><h1>Remarka Profiler</h1><div class="stats"><span class="stat">requests: <b id="s-total">0</b></span><span class="stat">avg: <b id="s-avg">-</b></span><span class="stat">errors: <b id="s-errors">0</b></span></div><a class="btn" href="/debug/profiler?clear=1">Clear</a></header>
<div class="layout"><div class="table-wrap"><table><thead><tr><th>Time</th><th>Method</th><th>Path</th><th>Status</th><th>Duration</th><th>DB</th><th>Redis</th><th>Kafka</th></tr></thead><tbody id="rows"><tr><td colspan="8" class="muted">No requests yet</td></tr></tbody></table></div><div id="detail" class="detail"><div class="empty">Select request</div></div></div>
<script>
let selected=null,current=null;const tabs=['Request','Response','Performance','Timeline','DB','Redis','Kafka','Logs','Spans'];
async function loadRows(){const r=await fetch('/debug/profiler/api/traces');const rows=await r.json();renderRows(rows||[])}
function renderRows(rows){document.getElementById('s-total').textContent=rows.length;document.getElementById('s-errors').textContent=rows.filter(function(r){return r.is_error||r.status>=500}).length;document.getElementById('s-avg').textContent=rows.length?fmt(rows.reduce(function(s,r){return s+r.duration_ms},0)/rows.length):'-';const body=document.getElementById('rows');if(!rows.length){body.innerHTML='<tr><td colspan="8" class="muted">No requests yet</td></tr>';return}body.innerHTML=rows.map(function(r){return '<tr class="'+(r.id===selected?'active':'')+'" onclick="selectProfile(\''+escAttr(r.id)+'\')"><td class="muted">'+esc(r.recorded)+'</td><td><span class="method '+esc(r.method)+'">'+esc(r.method)+'</span></td><td>'+esc(r.path)+'</td><td class="'+statusClass(r.status)+'">'+r.status+'</td><td>'+fmt(r.duration_ms)+'</td><td>'+r.db_count+' / '+fmt(r.db_duration_ms)+'</td><td>'+r.redis_count+' / '+fmt(r.redis_duration_ms)+'</td><td>'+r.kafka_count+' / '+fmt(r.kafka_duration_ms)+'</td></tr>'}).join('')}
async function selectProfile(id){selected=id;const r=await fetch('/debug/profiler/api/traces/'+id);current=await r.json();renderDetail(current);loadRows()}
function renderDetail(p){let html='<div class="summary">'+card('Duration',fmt(p.duration_ms),'')+card('Status',p.response.status,statusClass(p.response.status))+card('DB',p.performance.db_count,'')+card('Redis',p.performance.redis_count,'')+card('Kafka',p.performance.kafka_count,'')+card('Spans',p.performance.span_count,'')+'</div>';html+='<div class="tabs">'+tabs.map(function(t,i){return '<button class="tab '+(i===0?'active':'')+'" onclick="showTab(\''+t+'\',this)">'+t+'</button>'}).join('')+'</div>';html+='<div id="panels">'+tabs.map(function(t,i){return '<div class="panel '+(i===0?'active':'')+'" data-tab="'+t+'">'+renderTab(t,p)+'</div>'}).join('')+'</div>';document.getElementById('detail').innerHTML=html}
function card(label,value,cls){return '<div class="card"><div class="label">'+label+'</div><div class="value '+cls+'">'+value+'</div></div>'}
function showTab(name,btn){document.querySelectorAll('.tab').forEach(function(x){x.classList.remove('active')});btn.classList.add('active');document.querySelectorAll('.panel').forEach(function(x){x.classList.toggle('active',x.dataset.tab===name)})}
function renderTab(t,p){if(t==='Request')return requestTab(p);if(t==='Response')return responseTab(p);if(t==='Performance')return performanceTab(p);if(t==='Timeline')return timelineTab(p.timeline||[]);if(t==='DB')return dbTab(p.db||[]);if(t==='Redis')return redisTab(p.redis||[]);if(t==='Kafka')return kafkaTab(p.kafka||[]);if(t==='Logs')return logsTab(p.logs||[]);return spansTab(p.spans||[])}
function requestTab(p){return '<div class="copybar"><button class="btn" onclick="copyCurl()">Copy as cURL</button></div><div class="grid2"><div class="section"><h3>Request</h3><div class="body kv"><div class="k">Method</div><div>'+esc(p.request.method)+'</div><div class="k">URL</div><div>'+esc(p.request.url)+'</div><div class="k">Request ID</div><div>'+esc(p.request_id||'')+'</div><div class="k">Remote</div><div>'+esc(p.request.remote_addr)+'</div><div class="k">Content length</div><div>'+p.request.content_length+'</div></div></div><div class="section"><h3>Headers</h3><div class="body"><pre>'+esc(JSON.stringify(p.request.headers,null,2))+'</pre></div></div></div><div class="section"><h3>Body</h3><div class="body">'+bodyBlock(p.request.body)+'</div></div><div class="section"><h3>cURL</h3><div class="body"><pre>'+esc(p.curl)+'</pre></div></div>'}
function responseTab(p){return '<div class="grid2"><div class="section"><h3>Response</h3><div class="body kv"><div class="k">Status</div><div>'+p.response.status+'</div><div class="k">Content length</div><div>'+p.response.content_length+'</div></div></div><div class="section"><h3>Headers</h3><div class="body"><pre>'+esc(JSON.stringify(p.response.headers,null,2))+'</pre></div></div></div><div class="section"><h3>Body</h3><div class="body">'+bodyBlock(p.response.body)+'</div></div>'}
function performanceTab(p){const x=p.performance;return '<div class="grid2"><div class="section"><h3>Collectors</h3><div class="body kv"><div class="k">DB queries</div><div>'+x.db_count+' / '+fmt(x.db_duration_ms)+'</div><div class="k">Redis commands</div><div>'+x.redis_count+' / '+fmt(x.redis_duration_ms)+'</div><div class="k">Kafka publishes</div><div>'+x.kafka_count+' / '+fmt(x.kafka_duration_ms)+'</div><div class="k">OTel spans</div><div>'+x.span_count+'</div></div></div><div class="section"><h3>Runtime snapshot</h3><div class="body kv"><div class="k">Goroutines</div><div>'+x.goroutines_before+' -> '+x.goroutines_after+'</div><div class="k">Heap alloc KB</div><div>'+x.heap_alloc_before_kb+' -> '+x.heap_alloc_after_kb+'</div></div></div></div><div class="section"><h3>pprof</h3><div class="body"><a class="btn" href="/debug/pprof/" target="_blank">Open Go pprof</a></div></div>'}
function timelineTab(items){if(!items.length)return empty('No timeline events');return '<div class="section"><h3>Timeline</h3><div class="body">'+items.map(function(e){return '<div class="event"><div class="muted">+'+fmt(e.offset_ms)+'</div><div class="type-'+esc(e.type)+'">'+esc(e.type)+'</div><div><div class="'+(e.is_error?'error':'')+'">'+esc(e.label)+'</div><div class="muted small">'+esc(e.detail||'')+'</div></div><div class="nowrap">'+fmt(e.duration_ms)+'</div></div>'}).join('')+'</div></div>'}
function dbTab(items){if(!items.length)return empty('No DB queries');return '<div class="section"><h3>SQL queries</h3><div class="body">'+items.map(function(q){return '<div class="section"><h3>'+fmt(q.duration_ms)+' <span class="badge">rows '+q.rows+'</span> '+(q.error?'<span class="error">'+esc(q.error)+'</span>':'')+'</h3><div class="body"><pre class="sql">'+esc(q.sql)+'</pre></div></div>'}).join('')+'</div></div>'}
function redisTab(items){if(!items.length)return empty('No Redis commands');return '<div class="section"><h3>Redis</h3><div class="body">'+items.map(function(x){return '<div class="event"><div>'+fmt(x.duration_ms)+'</div><div class="type-redis">'+esc(x.command)+'</div><div>'+esc((x.args||[]).join(' '))+'</div><div class="error">'+esc(x.error||'')+'</div></div>'}).join('')+'</div></div>'}
function kafkaTab(items){if(!items.length)return empty('No Kafka publishes');return '<div class="section"><h3>Kafka</h3><div class="body">'+items.map(function(x){return '<div class="section"><h3>'+esc(x.topic)+' <span class="badge">'+fmt(x.duration_ms)+'</span> <span class="badge">'+x.size+' bytes</span> '+(x.error?'<span class="error">'+esc(x.error)+'</span>':'')+'</h3><div class="body kv"><div class="k">Key</div><div>'+esc(x.key||'')+'</div><div class="k">Payload</div><div>'+bodyBlock(x.value)+'</div></div></div>'}).join('')+'</div></div>'}
function logsTab(items){if(!items.length)return empty('No logs captured');return '<div class="section"><h3>Logs</h3><div class="body">'+items.map(function(x){return '<div class="section"><h3>'+esc(x.level)+' '+esc(x.message)+' <span class="badge">+'+fmt(x.offset_ms)+'</span></h3><div class="body"><pre>'+esc(JSON.stringify(x.fields||{},null,2))+'</pre></div></div>'}).join('')+'</div></div>'}
function spansTab(items){if(!items.length)return empty('No OpenTelemetry spans yet');return '<div class="section"><h3>OpenTelemetry spans</h3><div class="body">'+items.map(function(s){return '<div class="section"><h3>'+esc(s.name)+' <span class="badge">'+esc(s.kind)+'</span> <span class="badge">'+fmt(s.duration_ms)+'</span></h3><div class="body"><pre>'+esc(JSON.stringify(s.attrs,null,2))+'</pre></div></div>'}).join('')+'</div></div>'}
function bodyBlock(b){if(!b||(!b.text&&!b.size))return '<span class="muted">empty</span>';return '<div class="muted small">'+esc(b.content_type||'')+' size='+b.size+' captured='+b.captured+(b.truncated?' truncated':'')+(b.omitted?' omitted':'')+'</div><pre>'+esc(b.text||'')+'</pre>'}
function empty(text){return '<div class="empty">'+esc(text)+'</div>'}
function copyCurl(){if(current&&current.curl)navigator.clipboard.writeText(current.curl)}
function statusClass(s){if(s>=500)return 'status-err';if(s>=400)return 'status-warn';return 'status-ok'}
function fmt(v){return (Number(v)||0).toFixed(2)+' ms'}
function esc(v){return String(v??'').replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function escAttr(v){return esc(v).replace(/'/g,'&#39;')}
loadRows();setInterval(loadRows,2000);
</script>
</body>
</html>`
