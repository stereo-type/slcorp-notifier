package profiler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Handler отдаёт веб-UI профайлера на /debug/profiler.
type Handler struct{ store *Store }

func NewHandler(store *Store) *Handler { return &Handler{store} }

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
		h.apiTraces(w)

	case strings.HasPrefix(path, "/api/traces/"):
		traceID := strings.TrimPrefix(path, "/api/traces/")
		h.apiTrace(w, traceID)

	default:
		http.NotFound(w, r)
	}
}

// --- JSON API ---

type traceRow struct {
	TraceID    string  `json:"trace_id"`
	Recorded   string  `json:"recorded"`
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	Status     string  `json:"status"`
	DurationMs float64 `json:"duration_ms"`
	DBCount    int     `json:"db_count"`
	RedisCount int     `json:"redis_count"`
	IsError    bool    `json:"is_error"`
}

func (h *Handler) apiTraces(w http.ResponseWriter) {
	traces := h.store.Recent()
	rows := make([]traceRow, 0, len(traces))
	for _, tr := range traces {
		root := tr.Root()
		if root == nil {
			continue
		}
		rows = append(rows, traceRow{
			TraceID:    tr.TraceID,
			Recorded:   tr.Recorded.Format("15:04:05.000"),
			Method:     rootMethod(root),
			Path:       rootPath(root),
			Status:     rootStatus(root),
			DurationMs: msec(root.Duration),
			DBCount:    tr.DBCount(),
			RedisCount: tr.RedisCount(),
			IsError:    root.IsError,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rows) //nolint:errcheck
}

type waterfallSpan struct {
	SpanID    string  `json:"span_id"`
	ParentID  string  `json:"parent_id"`
	Type      string  `json:"type"`
	Label     string  `json:"label"`
	Detail    string  `json:"detail"`
	DurMs     float64 `json:"dur_ms"`
	OffsetPct float64 `json:"offset_pct"`
	WidthPct  float64 `json:"width_pct"`
	IsError   bool    `json:"is_error"`
}

type traceDetail struct {
	TraceID string          `json:"trace_id"`
	Spans   []waterfallSpan `json:"spans"`
}

func (h *Handler) apiTrace(w http.ResponseWriter, traceID string) {
	tr := h.store.Get(traceID)
	if tr == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	root := tr.Root()
	var traceStart time.Time
	totalDur := time.Duration(1)
	if root != nil {
		traceStart = root.Start
		totalDur = root.Duration
		if totalDur <= 0 {
			totalDur = 1
		}
	}

	sorted := tr.SortedSpans()
	spans := make([]waterfallSpan, 0, len(sorted))
	for _, s := range sorted {
		offset := float64(s.Start.Sub(traceStart)) / float64(totalDur) * 100
		width := float64(s.Duration) / float64(totalDur) * 100
		if offset < 0 {
			offset = 0
		}
		if width < 0.3 {
			width = 0.3
		}
		if offset+width > 100 {
			width = 100 - offset
		}

		spans = append(spans, waterfallSpan{
			SpanID:    s.SpanID,
			ParentID:  s.ParentID,
			Type:      spanType(s),
			Label:     spanLabel(s),
			Detail:    s.Attrs["db.statement"],
			DurMs:     msec(s.Duration),
			OffsetPct: offset,
			WidthPct:  width,
			IsError:   s.IsError,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(traceDetail{TraceID: traceID, Spans: spans}) //nolint:errcheck
}

// --- helpers ---

func rootMethod(s *Span) string {
	if m := s.Attrs["http.request.method"]; m != "" {
		return m
	}
	if m := s.Attrs["rpc.method"]; m != "" {
		return "gRPC"
	}
	return s.Name
}

func rootPath(s *Span) string {
	if p := s.Attrs["url.path"]; p != "" {
		return p
	}
	if svc := s.Attrs["rpc.service"]; svc != "" {
		return svc + "/" + s.Attrs["rpc.method"]
	}
	return s.Name
}

func rootStatus(s *Span) string {
	if st := s.Attrs["http.response.status_code"]; st != "" {
		return st
	}
	if s.IsError {
		return "ERR"
	}
	return "OK"
}

func spanType(s *Span) string {
	switch s.Attrs["db.system"] {
	case "postgresql":
		return "db"
	case "redis":
		return "redis"
	}
	switch s.Kind {
	case "server":
		return "http"
	case "client":
		return "client"
	}
	return "other"
}

func spanLabel(s *Span) string {
	if m := s.Attrs["http.request.method"]; m != "" {
		return m + " " + s.Attrs["url.path"]
	}
	if s.Attrs["db.system"] == "postgresql" {
		stmt := s.Attrs["db.statement"]
		if len(stmt) > 60 {
			stmt = stmt[:60] + "…"
		}
		if stmt != "" {
			return stmt
		}
		return s.Name
	}
	if s.Attrs["db.system"] == "redis" {
		return s.Name
	}
	return s.Name
}

func msec(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

// --- HTML ---

const pageHTML = `<!DOCTYPE html>
<html lang="ru">
<head>
<meta charset="UTF-8">
<title>Profiler — Remarka</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:'SF Mono',ui-monospace,'Fira Code',monospace;background:#0d1117;color:#c9d1d9;font-size:13px;line-height:1.5}

/* ── header ── */
header{display:flex;align-items:center;gap:16px;padding:12px 20px;background:#161b22;border-bottom:1px solid #30363d;position:sticky;top:0;z-index:10}
header h1{font-size:15px;font-weight:600;color:#f0f6fc;letter-spacing:.5px}
.stats{display:flex;gap:12px;flex:1;font-size:11px;color:#8b949e}
.stat{display:flex;gap:4px}
.stat b{color:#c9d1d9}
.btn{padding:4px 10px;border-radius:5px;border:1px solid #30363d;background:#21262d;color:#c9d1d9;cursor:pointer;font-size:12px;font-family:inherit;text-decoration:none;display:inline-flex;align-items:center;gap:4px}
.btn:hover{background:#30363d;border-color:#58a6ff}
.live-dot{width:7px;height:7px;background:#3fb950;border-radius:50%;display:inline-block;animation:pulse 2s infinite}
@keyframes pulse{0%,100%{opacity:1}50%{opacity:.3}}

/* ── table ── */
.table-wrap{overflow:auto;height:calc(50vh - 48px);border-bottom:2px solid #30363d}
table{width:100%;border-collapse:collapse}
thead th{padding:7px 12px;background:#161b22;color:#8b949e;font-weight:500;font-size:11px;text-transform:uppercase;letter-spacing:.5px;text-align:left;position:sticky;top:0;white-space:nowrap}
tbody tr{border-bottom:1px solid #21262d;cursor:pointer;transition:background .1s}
tbody tr:hover{background:#161b22}
tbody tr.active{background:#1c2a3a;border-left:3px solid #58a6ff}
td{padding:6px 12px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:300px}
.time{color:#8b949e;font-size:11px}
.method{font-weight:600;font-size:11px;padding:2px 6px;border-radius:3px;display:inline-block}
.m-GET{background:#1a3a1a;color:#3fb950}
.m-POST{background:#1a2a3a;color:#58a6ff}
.m-PUT{background:#2a2a1a;color:#d29922}
.m-DELETE{background:#3a1a1a;color:#f85149}
.m-PATCH{background:#2a1a2a;color:#bc8cff}
.m-gRPC{background:#1a1a3a;color:#a5a5ff}
.m-other{background:#21262d;color:#8b949e}
.path{color:#e6edf3;margin-left:6px}
.badge{display:inline-block;padding:1px 6px;border-radius:3px;font-size:11px;font-weight:600}
.s2{background:#1a3a1a;color:#3fb950}
.s3{background:#2a2a1a;color:#d29922}
.s4{background:#3a1a1a;color:#f85149}
.s5{background:#3a1a1a;color:#f85149}
.sE{background:#3a1a1a;color:#f85149}
.sO{background:#21262d;color:#8b949e}
.dur{color:#c9d1d9;text-align:right;min-width:60px}
.dur-bar{height:4px;background:#58a6ff33;border-radius:2px;margin-top:2px;overflow:hidden}
.dur-bar-fill{height:100%;background:#58a6ff;border-radius:2px;transition:width .3s}
.count{text-align:center;min-width:40px}
.count-db{color:#3fb950}
.count-redis{color:#f0883e}
.empty{padding:40px;text-align:center;color:#8b949e}

/* ── detail panel ── */
#detail{min-height:calc(50vh);padding:0}
.detail-header{padding:12px 20px;background:#161b22;border-bottom:1px solid #30363d;display:flex;align-items:center;gap:12px}
.detail-header .path-full{color:#e6edf3;font-size:14px;font-weight:600}
.detail-header .meta{color:#8b949e;font-size:12px;margin-left:auto;display:flex;gap:12px}
.waterfall{padding:16px 20px}
.wf-row{display:grid;grid-template-columns:260px 60px 1fr;gap:0;align-items:center;padding:3px 0;border-bottom:1px solid #21262d}
.wf-row:hover{background:#161b22}
.wf-label{display:flex;align-items:center;gap:6px;padding-right:8px;overflow:hidden}
.wf-indent{display:inline-block;width:16px;flex-shrink:0}
.wf-icon{width:10px;height:10px;border-radius:2px;flex-shrink:0}
.icon-http{background:#58a6ff}
.icon-db{background:#3fb950}
.icon-redis{background:#f0883e}
.icon-client{background:#bc8cff}
.icon-other{background:#8b949e}
.wf-name{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:#e6edf3;font-size:12px}
.wf-name.is-error{color:#f85149}
.wf-detail{font-size:10px;color:#8b949e;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;display:block}
.wf-dur{text-align:right;color:#8b949e;font-size:11px;padding-right:12px}
.wf-timeline{position:relative;height:20px}
.wf-bar{position:absolute;top:5px;height:10px;border-radius:2px;min-width:2px}
.bar-http{background:#58a6ff}
.bar-db{background:#3fb950}
.bar-redis{background:#f0883e}
.bar-client{background:#bc8cff}
.bar-other{background:#8b949e}
.bar-error{background:#f85149}
.wf-head{grid-template-columns:260px 60px 1fr;display:grid;padding:6px 0 4px;border-bottom:1px solid #30363d;margin-bottom:4px}
.wf-head span{font-size:11px;color:#8b949e;text-transform:uppercase;letter-spacing:.5px}
.wf-head span:nth-child(2){text-align:right;padding-right:12px}
.loading{padding:40px;text-align:center;color:#8b949e}
</style>
</head>
<body>
<header>
  <h1>⚡ Profiler</h1>
  <div class="stats" id="stats">
    <span class="stat">запросов: <b id="s-total">—</b></span>
    <span class="stat">avg: <b id="s-avg">—</b></span>
    <span class="stat">ошибок: <b id="s-err">—</b></span>
  </div>
  <span class="live-dot" title="обновляется каждые 2с"></span>
  <a class="btn" href="/debug/profiler?clear=1">🗑 Очистить</a>
</header>

<div class="table-wrap">
<table id="traces-table">
  <thead><tr>
    <th>Время</th>
    <th>Метод</th>
    <th>Путь</th>
    <th>Статус</th>
    <th style="text-align:right">Длит.</th>
    <th style="text-align:center">DB</th>
    <th style="text-align:center">Redis</th>
  </tr></thead>
  <tbody id="traces-body">
    <tr><td colspan="7" class="empty">Нет данных — сделай запрос к API</td></tr>
  </tbody>
</table>
</div>

<div id="detail">
  <div class="loading" style="color:#30363d">← выбери запрос из списка</div>
</div>

<script>
let selected = null;
let maxDur = 1;

async function loadTraces() {
  const r = await fetch('/debug/profiler/api/traces');
  const traces = await r.json();
  renderTable(traces);
}

function renderTable(traces) {
  const body = document.getElementById('traces-body');
  if (!traces || traces.length === 0) {
    body.innerHTML = '<tr><td colspan="7" class="empty">Нет данных — сделай запрос к API</td></tr>';
    document.getElementById('s-total').textContent = '0';
    document.getElementById('s-avg').textContent = '—';
    document.getElementById('s-err').textContent = '0';
    return;
  }

  maxDur = Math.max(...traces.map(t => t.duration_ms), 1);
  let totalDur = 0, errCount = 0;
  traces.forEach(t => { totalDur += t.duration_ms; if(t.is_error || t.status.startsWith('4') || t.status.startsWith('5') || t.status === 'ERR') errCount++; });

  document.getElementById('s-total').textContent = traces.length;
  document.getElementById('s-avg').textContent = fmtMs(totalDur / traces.length);
  document.getElementById('s-err').textContent = errCount;

  body.innerHTML = traces.map(t => {
    const mc = methodClass(t.method);
    const sc = statusClass(t.status);
    const pct = Math.round(t.duration_ms / maxDur * 100);
    const isActive = t.trace_id === selected ? 'active' : '';
    return ` + "`" + `<tr class="${isActive}" data-id="${t.trace_id}" onclick="selectTrace('${t.trace_id}', this)">
      <td class="time">${t.recorded}</td>
      <td><span class="method ${mc}">${t.method}</span></td>
      <td class="path">${escHtml(t.path)}</td>
      <td><span class="badge ${sc}">${t.status}</span></td>
      <td class="dur">${fmtMs(t.duration_ms)}<div class="dur-bar"><div class="dur-bar-fill" style="width:${pct}%"></div></div></td>
      <td class="count"><span class="count-db">${t.db_count || '—'}</span></td>
      <td class="count"><span class="count-redis">${t.redis_count || '—'}</span></td>
    </tr>` + "`" + `;
  }).join('');
}

async function selectTrace(traceId, row) {
  selected = traceId;
  document.querySelectorAll('#traces-body tr').forEach(r => r.classList.remove('active'));
  row.classList.add('active');

  const detail = document.getElementById('detail');
  detail.innerHTML = '<div class="loading">загрузка…</div>';

  const r = await fetch('/debug/profiler/api/traces/' + traceId);
  const data = await r.json();
  renderDetail(data);
}

function renderDetail(data) {
  if (!data.spans || data.spans.length === 0) {
    document.getElementById('detail').innerHTML = '<div class="loading">нет данных</div>';
    return;
  }

  const root = data.spans.find(s => !s.parent_id) || data.spans[0];
  const header = ` + "`" + `<div class="detail-header">
    <span class="method ${methodClass(labelMethod(root.label))}">${labelMethod(root.label)}</span>
    <span class="path-full">${escHtml(labelPath(root.label))}</span>
    <div class="meta">
      <span class="badge ${statusClass('')}">${fmtMs(root.dur_ms)}</span>
      <span>${data.spans.length} span(s)</span>
    </div>
  </div>` + "`" + `;

  const rows = data.spans.map(s => {
    const indent = s.parent_id ? 1 : 0;
    const barClass = s.is_error ? 'bar-error' : 'bar-' + s.type;
    const nameClass = s.is_error ? 'wf-name is-error' : 'wf-name';
    return ` + "`" + `<div class="wf-row">
      <div class="wf-label">
        ${indent ? '<span class="wf-indent"></span>' : ''}
        <span class="wf-icon icon-${s.is_error ? 'other' : s.type}"></span>
        <span>
          <span class="${nameClass}">${escHtml(s.label)}</span>
          ${s.detail ? '<span class="wf-detail">' + escHtml(s.detail) + '</span>' : ''}
        </span>
      </div>
      <div class="wf-dur">${fmtMs(s.dur_ms)}</div>
      <div class="wf-timeline">
        <div class="wf-bar ${barClass}" style="left:${s.offset_pct.toFixed(1)}%;width:${s.width_pct.toFixed(1)}%"></div>
      </div>
    </div>` + "`" + `;
  }).join('');

  document.getElementById('detail').innerHTML = header + ` + "`" + `
  <div class="waterfall">
    <div class="wf-head">
      <span>Span</span><span>Длит.</span><span>Timeline</span>
    </div>
    ${rows}
  </div>` + "`" + `;
}

function methodClass(m) {
  const map = {GET:'m-GET',POST:'m-POST',PUT:'m-PUT',DELETE:'m-DELETE',PATCH:'m-PATCH',gRPC:'m-gRPC'};
  return map[m] || 'm-other';
}

function statusClass(s) {
  if (!s) return 'sO';
  if (s.startsWith('2')) return 's2';
  if (s.startsWith('3')) return 's3';
  if (s.startsWith('4')) return 's4';
  if (s.startsWith('5') || s === 'ERR') return 's5';
  return 'sO';
}

function labelMethod(label) {
  const parts = label.split(' ');
  if (parts.length >= 2 && ['GET','POST','PUT','DELETE','PATCH','HEAD'].includes(parts[0])) return parts[0];
  return label;
}

function labelPath(label) {
  const parts = label.split(' ');
  if (parts.length >= 2 && ['GET','POST','PUT','DELETE','PATCH','HEAD'].includes(parts[0])) return parts.slice(1).join(' ');
  return label;
}

function fmtMs(ms) {
  if (ms < 1) return (ms * 1000).toFixed(0) + 'μs';
  if (ms < 1000) return ms.toFixed(1) + 'ms';
  return (ms / 1000).toFixed(2) + 's';
}

function escHtml(s) {
  return String(s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;');
}

loadTraces();
setInterval(loadTraces, 2000);
</script>
</body>
</html>
`
