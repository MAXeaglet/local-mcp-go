package ui

import (
	"html"
	"strings"
)

// RenderAdminConsoleHTML renders the modern browser management console (/admin)
// that replaces the heavy Electron desktop app alongside the lightweight system tray.
func RenderAdminConsoleHTML(serverName, version string) string {
	r := strings.NewReplacer(
		"__SERVER_NAME__", html.EscapeString(serverName),
		"__VERSION__", html.EscapeString(version),
	)
	return r.Replace(adminConsoleTemplate)
}

const adminConsoleTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>__SERVER_NAME__ · 控制台</title>
<script>
(function(){
  const saved = localStorage.getItem('localmcp-admin-theme') || 'auto';
  if (saved === 'dark' || saved === 'light') document.documentElement.setAttribute('data-theme', saved);
})();
</script>
<style>
:root{
  color-scheme:light dark;
  --bg:#fafafa;--surface:#ffffff;--surface-2:#f4f4f5;--surface-3:#e4e4e7;
  --border:rgba(9,9,11,.09);--border-strong:rgba(9,9,11,.16);
  --text:#09090b;--text-2:#52525b;--text-3:#71717a;
  --accent:#18181b;--accent-hover:#27272a;--accent-fg:#fafafa;
  --focus:#2563eb;--ring:rgba(37,99,235,.20);
  --ok:#16a34a;--ok-bg:rgba(22,163,74,.10);
  --warn:#d97706;--warn-bg:rgba(217,119,6,.11);
  --err:#dc2626;--err-bg:rgba(220,38,38,.09);--err-border:rgba(220,38,38,.24);
  --code-bg:#f4f4f5;
  --shadow-sm:0 1px 2px rgba(9,9,11,.04);
  --shadow-lg:0 12px 32px -8px rgba(9,9,11,.14),0 2px 6px rgba(9,9,11,.06);
  --radius:12px;--radius-sm:8px;
  --mono:"JetBrains Mono","Cascadia Code",ui-monospace,SFMono-Regular,Consolas,monospace;
  --sans:"Inter","Segoe UI Variable","PingFang SC",-apple-system,BlinkMacSystemFont,sans-serif;
}
@media(prefers-color-scheme:dark){
  :root:not([data-theme="light"]){
    --bg:#09090b;--surface:#111113;--surface-2:#18181b;--surface-3:#27272a;
    --border:rgba(255,255,255,.08);--border-strong:rgba(255,255,255,.15);
    --text:#fafafa;--text-2:#a1a1aa;--text-3:#71717a;
    --accent:#fafafa;--accent-hover:#e4e4e7;--accent-fg:#09090b;
    --focus:#60a5fa;--ring:rgba(96,165,250,.24);
    --ok:#22c55e;--ok-bg:rgba(34,197,94,.14);
    --warn:#f59e0b;--warn-bg:rgba(245,158,11,.15);
    --err:#f87171;--err-bg:rgba(248,113,113,.13);--err-border:rgba(248,113,113,.28);
    --code-bg:#0d0d10;
    --shadow-sm:0 1px 2px rgba(0,0,0,.3);
    --shadow-lg:0 16px 40px -10px rgba(0,0,0,.6);
  }
}
:root[data-theme="dark"]{
  color-scheme:dark;
  --bg:#09090b;--surface:#111113;--surface-2:#18181b;--surface-3:#27272a;
  --border:rgba(255,255,255,.08);--border-strong:rgba(255,255,255,.15);
  --text:#fafafa;--text-2:#a1a1aa;--text-3:#71717a;
  --accent:#fafafa;--accent-hover:#e4e4e7;--accent-fg:#09090b;
  --focus:#60a5fa;--ring:rgba(96,165,250,.24);
  --ok:#22c55e;--ok-bg:rgba(34,197,94,.14);
  --warn:#f59e0b;--warn-bg:rgba(245,158,11,.15);
  --err:#f87171;--err-bg:rgba(248,113,113,.13);--err-border:rgba(248,113,113,.28);
  --code-bg:#0d0d10;
  --shadow-sm:0 1px 2px rgba(0,0,0,.3);
  --shadow-lg:0 16px 40px -10px rgba(0,0,0,.6);
}
:root[data-theme="light"]{color-scheme:light}

*{box-sizing:border-box}
html,body{height:100%}
body{
  margin:0;background:var(--bg);color:var(--text);
  font:14px/1.55 var(--sans);
  -webkit-font-smoothing:antialiased;text-rendering:optimizeLegibility;
}
.mono{font-family:var(--mono)}
.tnum{font-variant-numeric:tabular-nums}

/* App Shell */
.app{display:grid;grid-template-columns:236px minmax(0,1fr);min-height:100vh}
.sidebar{
  position:sticky;top:0;height:100vh;display:flex;flex-direction:column;
  background:var(--surface);border-right:1px solid var(--border);padding:16px 12px;
}
.brand{display:flex;align-items:center;gap:10px;padding:4px 8px 16px}
.mark{
  width:30px;height:30px;border-radius:8px;background:var(--accent);color:var(--accent-fg);
  display:grid;place-items:center;flex:none;
}
.brand-title{font-size:14px;font-weight:600;letter-spacing:-.015em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.brand-ver{font-size:11.5px;color:var(--text-3);font-family:var(--mono)}
.nav{display:flex;flex-direction:column;gap:2px;flex:1}
.nav-btn{
  display:flex;align-items:center;gap:10px;width:100%;height:36px;padding:0 10px;
  border:0;border-radius:var(--radius-sm);background:transparent;color:var(--text-2);
  font:500 13.5px/1 var(--sans);cursor:pointer;text-align:left;transition:background .12s,color .12s;
}
.nav-btn:hover{background:var(--surface-2);color:var(--text)}
.nav-btn.active{background:var(--surface-2);color:var(--text);font-weight:600}
.nav-btn svg{flex:none;opacity:.75}
.nav-btn.active svg{opacity:1}
.nav-badge{
  margin-left:auto;padding:1px 7px;border-radius:999px;font-size:11px;font-family:var(--mono);
  background:var(--surface-3);color:var(--text-2);
}
.side-foot{
  margin-top:auto;padding-top:12px;border-top:1px solid var(--border);
  display:flex;flex-direction:column;gap:8px;
}
.theme-seg{
  display:grid;grid-template-columns:repeat(3,1fr);gap:2px;padding:3px;
  background:var(--surface-2);border-radius:var(--radius-sm);border:1px solid var(--border);
}
.theme-seg button{
  height:26px;border:0;border-radius:6px;background:transparent;color:var(--text-3);
  font:500 12px var(--sans);cursor:pointer;transition:background .12s,color .12s;
}
.theme-seg button.active{background:var(--surface);color:var(--text);box-shadow:var(--shadow-sm)}

/* Main Area */
.main-wrap{display:flex;flex-direction:column;min-width:0}
.topbar{
  position:sticky;top:0;z-index:20;height:56px;padding:0 28px;
  display:flex;align-items:center;justify-content:space-between;gap:16px;
  background:color-mix(in srgb, var(--bg) 86%, transparent);
  backdrop-filter:blur(10px);-webkit-backdrop-filter:blur(10px);
  border-bottom:1px solid var(--border);
}
.topbar-left{display:flex;align-items:center;gap:12px;min-width:0}
.page-title{font-size:15px;font-weight:600;letter-spacing:-.015em;margin:0}
.status-pill{
  display:inline-flex;align-items:center;gap:6px;padding:3px 9px;border-radius:999px;
  font-size:12px;font-weight:500;background:var(--ok-bg);color:var(--ok);white-space:nowrap;
}
.status-dot{width:6px;height:6px;border-radius:50%;background:currentColor}
.topbar-right{display:flex;align-items:center;gap:8px;flex:none}

.content{width:100%;max-width:960px;margin:0 auto;padding:24px 28px 56px}
.section{display:none}
.section.active{display:block}
.sec-head{display:flex;align-items:flex-end;justify-content:space-between;gap:16px;margin-bottom:18px;flex-wrap:wrap}
.sec-head h2{margin:0;font-size:20px;font-weight:600;letter-spacing:-.025em}
.sec-head p{margin:4px 0 0;font-size:13.5px;color:var(--text-2)}

/* Metrics */
.metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin-bottom:20px}
.metric{
  background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);
  padding:14px 16px;box-shadow:var(--shadow-sm);
}
.metric-k{font-size:12px;color:var(--text-3);margin-bottom:6px}
.metric-v{font-size:19px;font-weight:600;letter-spacing:-.02em;line-height:1.2}
.metric-s{font-size:12px;color:var(--text-3);margin-top:4px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}

/* Cards & Grids */
.grid-2{display:grid;grid-template-columns:minmax(0,1.45fr) minmax(240px,.85fr);gap:16px;margin-bottom:16px}
.card{
  background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);
  box-shadow:var(--shadow-sm);overflow:hidden;margin-bottom:16px;
}
.card.danger{border-color:var(--err-border)}
.card-h{
  padding:14px 18px;border-bottom:1px solid var(--border);
  display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;
}
.card-h h3{margin:0;font-size:14.5px;font-weight:600;letter-spacing:-.01em}
.card-h .sub{font-size:12.5px;color:var(--text-3)}
.card-b{padding:18px}

/* Buttons & Inputs */
.btn{
  height:34px;padding:0 13px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);
  background:var(--surface);color:var(--text);font:500 13px/1 var(--sans);
  cursor:pointer;display:inline-flex;align-items:center;justify-content:center;gap:6px;
  text-decoration:none;white-space:nowrap;transition:background .12s,border-color .12s,opacity .12s;
}
.btn:hover{background:var(--surface-2)}
.btn:disabled{opacity:.48;cursor:not-allowed}
.btn.primary{background:var(--accent);color:var(--accent-fg);border-color:transparent}
.btn.primary:hover{background:var(--accent-hover)}
.btn.danger{color:var(--err);border-color:var(--err-border);background:transparent}
.btn.danger:hover{background:var(--err-bg)}
.btn.sm{height:28px;padding:0 10px;font-size:12px}
.btn.icon{width:32px;padding:0}
.btn-group{display:flex;flex-wrap:wrap;gap:8px;align-items:center}

.input{
  width:100%;height:36px;padding:0 12px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);
  background:var(--bg);color:var(--text);font:13.5px var(--sans);outline:none;
  transition:border-color .15s,box-shadow .15s;
}
.input.mono{font-family:var(--mono);font-size:13px}
.input:focus{border-color:var(--focus);box-shadow:0 0 0 3px var(--ring)}
.input-row{display:flex;gap:8px;align-items:center}

/* Endpoint Box */
.endpoint-box{
  display:flex;align-items:center;gap:8px;padding:10px 12px;
  background:var(--code-bg);border:1px solid var(--border);border-radius:var(--radius-sm);
  font:13px/1.4 var(--mono);word-break:break-all;
}
.endpoint-text{flex:1;min-width:0;user-select:all}

/* Segmented Tabs */
.tabs{
  display:inline-flex;gap:2px;padding:3px;background:var(--surface-2);
  border:1px solid var(--border);border-radius:var(--radius-sm);flex-wrap:wrap;
}
.tab{
  height:26px;padding:0 10px;border:0;border-radius:6px;background:transparent;color:var(--text-2);
  font:500 12px var(--sans);cursor:pointer;transition:background .12s,color .12s;
}
.tab.active{background:var(--surface);color:var(--text);box-shadow:var(--shadow-sm)}
.code-block{
  margin:12px 0 0;padding:14px;background:var(--code-bg);border:1px solid var(--border);
  border-radius:var(--radius-sm);font:12.5px/1.6 var(--mono);color:var(--text);
  overflow:auto;max-height:240px;white-space:pre;
}

/* QR */
.qr-wrap{
  display:flex;flex-direction:column;align-items:center;text-align:center;gap:12px;
}
.qr-frame{
  padding:10px;background:#ffffff;border-radius:10px;border:1px solid var(--border);
  display:inline-block;
}
.qr-frame img{display:block;width:152px;height:152px}

/* List Rows & Switches */
.row{
  display:flex;align-items:center;justify-content:space-between;gap:16px;
  padding:13px 0;border-bottom:1px solid var(--border);
}
.row:first-child{padding-top:2px}
.row:last-child{border-bottom:0;padding-bottom:2px}
.row-title{font-size:13.5px;font-weight:500;display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.row-desc{font-size:12.5px;color:var(--text-3);margin-top:2px}
.tag{
  display:inline-flex;align-items:center;padding:1px 7px;border-radius:5px;
  font:500 11px var(--mono);background:var(--surface-2);color:var(--text-2);border:1px solid var(--border);
}
.tag.warn{background:var(--warn-bg);color:var(--warn);border-color:transparent}
.tag.ok{background:var(--ok-bg);color:var(--ok);border-color:transparent}
.tag.err{background:var(--err-bg);color:var(--err);border-color:transparent}

.switch{
  position:relative;width:40px;height:22px;border-radius:999px;border:0;padding:0;flex:none;
  background:var(--surface-3);cursor:pointer;transition:background .18s;
}
.switch::after{
  content:"";position:absolute;top:2px;left:2px;width:18px;height:18px;border-radius:50%;
  background:#ffffff;box-shadow:0 1px 3px rgba(0,0,0,.22);transition:transform .18s;
}
.switch[aria-checked="true"]{background:var(--ok)}
.switch[aria-checked="true"]::after{transform:translateX(18px)}

/* Engines Grid */
.engines-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(175px,1fr));gap:10px}
.engine-item{
  padding:10px 12px;border:1px solid var(--border);border-radius:var(--radius-sm);
  background:var(--bg);display:flex;align-items:center;justify-content:space-between;gap:8px;
}
.engine-name{font-size:13px;font-weight:500}

/* Tunnel Providers Grid */
.provider-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px}
@media(max-width:640px){.provider-grid{grid-template-columns:1fr}}
.provider-card{
  text-align:left;width:100%;padding:13px 14px;border:1px solid var(--border);border-radius:var(--radius-sm);
  background:var(--bg);color:var(--text);cursor:pointer;display:flex;flex-direction:column;gap:5px;
  transition:border-color .14s,background .14s,box-shadow .14s;
}
.provider-card:hover{border-color:var(--border-strong);background:var(--surface-2)}
.provider-card.selected{border-color:var(--focus);box-shadow:0 0 0 2px var(--ring);background:var(--surface)}
.provider-top{display:flex;align-items:center;justify-content:space-between;gap:8px}
.provider-name{font-size:13.5px;font-weight:600}
.provider-desc{font-size:12px;color:var(--text-3);line-height:1.45}
.form-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px;margin-top:14px}
@media(max-width:640px){.form-grid{grid-template-columns:1fr}}
.field-label{display:block;font-size:12.5px;font-weight:500;color:var(--text-2);margin-bottom:5px}
.spin{width:13px;height:13px;border:2px solid currentColor;border-right-color:transparent;border-radius:50%;animation:sp .6s linear infinite;display:inline-block}
@keyframes sp{to{transform:rotate(360deg)}}
.textarea{
  width:100%;min-height:180px;padding:12px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);
  background:var(--bg);color:var(--text);font:13px/1.6 var(--mono);resize:vertical;outline:none;
}
.textarea:focus{border-color:var(--focus);box-shadow:0 0 0 3px var(--ring)}
.preset-icons{display:flex;gap:10px;flex-wrap:wrap}
.preset-icon{
  padding:8px 12px;border:1px solid var(--border);border-radius:var(--radius-sm);background:var(--bg);
  color:var(--text);cursor:pointer;display:flex;align-items:center;gap:8px;font:500 12.5px var(--sans);
}
.preset-icon:hover{background:var(--surface-2)}
.preset-icon.active{border-color:var(--focus);box-shadow:0 0 0 2px var(--ring)}
.preset-icon img{width:20px;height:20px;border-radius:4px}
.skill-scroll{max-height:340px;overflow:auto}

/* Audit Table */
.toolbar{display:flex;align-items:center;gap:10px;flex-wrap:wrap;margin-bottom:14px}
.toolbar .input{flex:1;min-width:180px;max-width:300px;height:32px}
.table-wrap{border:1px solid var(--border);border-radius:var(--radius-sm);overflow:auto;max-height:460px}
table{width:100%;border-collapse:collapse;font-size:13px}
th{
  position:sticky;top:0;background:var(--surface-2);color:var(--text-3);
  font-weight:500;font-size:12px;text-align:left;padding:9px 12px;border-bottom:1px solid var(--border);
}
td{padding:9px 12px;border-bottom:1px solid var(--border);vertical-align:middle}
tr:last-child td{border-bottom:0}
tr:hover td{background:var(--surface-2)}
.empty{padding:36px 16px;text-align:center;color:var(--text-3);font-size:13px}

/* Toast */
.toasts{position:fixed;right:20px;bottom:20px;z-index:100;display:flex;flex-direction:column;gap:8px;pointer-events:none}
.toast{
  pointer-events:auto;padding:10px 14px;border-radius:var(--radius-sm);
  background:var(--accent);color:var(--accent-fg);font-size:13px;font-weight:500;
  box-shadow:var(--shadow-lg);display:flex;align-items:center;gap:8px;
  animation:fadeUp .18s ease-out;
}
.toast.err{background:var(--err);color:#fff}
@keyframes fadeUp{from{opacity:0;transform:translateY(8px)}to{opacity:1;transform:translateY(0)}}

/* Modal */
.modal-backdrop{
  position:fixed;inset:0;z-index:90;background:rgba(9,9,11,.55);
  backdrop-filter:blur(4px);display:none;align-items:center;justify-content:center;padding:20px;
}
.modal-backdrop.open{display:flex}
.modal{
  width:min(420px,100%);background:var(--surface);border:1px solid var(--border-strong);
  border-radius:var(--radius);box-shadow:var(--shadow-lg);overflow:hidden;
}
.modal-b{padding:20px}
.modal-b h3{margin:0 0 8px;font-size:16px;font-weight:600}
.modal-b p{margin:0;font-size:13.5px;color:var(--text-2);line-height:1.55}
.modal-f{
  padding:12px 20px;background:var(--surface-2);border-top:1px solid var(--border);
  display:flex;justify-content:flex-end;gap:8px;
}

/* Mobile */
.mobile-nav{display:none}
@media(max-width:860px){
  .app{grid-template-columns:1fr}
  .sidebar{display:none}
  .topbar{padding:0 16px}
  .content{padding:16px 16px 48px}
  .metrics{grid-template-columns:repeat(2,minmax(0,1fr))}
  .grid-2{grid-template-columns:1fr}
  .mobile-nav{
    display:flex;gap:4px;overflow-x:auto;padding:8px 16px;
    background:var(--surface);border-bottom:1px solid var(--border);
  }
  .mobile-nav .nav-btn{width:auto;flex:none;height:32px;padding:0 12px;font-size:13px}
}
</style>
</head>
<body>
<div class="app">
  <aside class="sidebar">
    <div class="brand">
      <div class="mark">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="14" rx="2"/><path d="M8 20h8"/><path d="M12 18v2"/><path d="m9 10 2 2-2 2"/><path d="M13 14h3"/></svg>
      </div>
      <div style="min-width:0">
        <div class="brand-title" id="sideName">__SERVER_NAME__</div>
        <div class="brand-ver">v__VERSION__</div>
      </div>
    </div>
    <nav class="nav" id="sideNav">
      <button class="nav-btn active" data-sec="overview">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="7" height="9" x="3" y="3" rx="1"/><rect width="7" height="5" x="14" y="3" rx="1"/><rect width="7" height="9" x="14" y="12" rx="1"/><rect width="7" height="5" x="3" y="16" rx="1"/></svg>
        <span>概览与接入</span>
      </button>
      <button class="nav-btn" data-sec="tunnel">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/></svg>
        <span>公网隧道</span>
        <span class="nav-badge" id="navTunnelBadge">本地</span>
      </button>
      <button class="nav-btn" data-sec="permissions">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10"/></svg>
        <span>权限控制</span>
        <span class="nav-badge tnum" id="navPermCount">-</span>
      </button>
      <button class="nav-btn" data-sec="roots">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>
        <span>授权目录</span>
        <span class="nav-badge tnum" id="navRootCount">-</span>
      </button>
      <button class="nav-btn" data-sec="skills">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"/></svg>
        <span>技能与规则</span>
        <span class="nav-badge tnum" id="navSkillCount">0</span>
      </button>
      <button class="nav-btn" data-sec="settings">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
        <span>服务与安全</span>
      </button>
      <button class="nav-btn" data-sec="logs">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="M16 13H8"/><path d="M16 17H8"/><path d="M10 9H8"/></svg>
        <span>审计日志</span>
        <span class="nav-badge tnum" id="navLogCount">0</span>
      </button>
    </nav>
    <div class="side-foot">
      <div class="theme-seg" id="themeSeg">
        <button data-theme="light">浅色</button>
        <button data-theme="auto">自动</button>
        <button data-theme="dark">深色</button>
      </div>
      <a class="btn primary" href="/remote/chat" style="width:100%">
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
        <span>打开远程工作台</span>
      </a>
    </div>
  </aside>

  <div class="main-wrap">
    <header class="topbar">
      <div class="topbar-left">
        <h1 class="page-title" id="topTitle">概览与接入</h1>
        <span class="status-pill"><span class="status-dot"></span><span>运行中</span></span>
      </div>
      <div class="topbar-right">
        <button class="btn sm" onclick="reloadCfg()" title="从 .env 重新加载配置">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"/><path d="M16 16h5v5"/></svg>
          <span>热重载</span>
        </button>
        <a class="btn primary sm" href="/remote/chat">工作台</a>
      </div>
    </header>

    <div class="mobile-nav" id="mobileNav">
      <button class="nav-btn active" data-sec="overview">概览</button>
      <button class="nav-btn" data-sec="tunnel">公网隧道</button>
      <button class="nav-btn" data-sec="permissions">权限</button>
      <button class="nav-btn" data-sec="roots">目录</button>
      <button class="nav-btn" data-sec="skills">技能</button>
      <button class="nav-btn" data-sec="settings">安全</button>
      <button class="nav-btn" data-sec="logs">日志</button>
    </div>

    <main class="content">
      <!-- 1. Overview -->
      <section class="section active" id="sec-overview">
        <div class="sec-head">
          <div>
            <h2>概览与接入</h2>
            <p>管理 MCP 接入地址、快速导出客户端配置，或扫码在手机上使用远程工作台。</p>
          </div>
          <span class="tag mono" id="deviceIdTag">device: ...</span>
        </div>

        <div class="metrics">
          <div class="metric">
            <div class="metric-k">运行时长</div>
            <div class="metric-v tnum" id="mUptime">--</div>
            <div class="metric-s" id="mPlatform">Go Runtime</div>
          </div>
          <div class="metric">
            <div class="metric-k">监听端口</div>
            <div class="metric-v tnum" id="mPort">--</div>
            <div class="metric-s" id="mMode">--</div>
          </div>
          <div class="metric">
            <div class="metric-k">授权目录</div>
            <div class="metric-v tnum" id="mRoots">--</div>
            <div class="metric-s">沙箱路径边界</div>
          </div>
          <div class="metric">
            <div class="metric-k">已开启权限</div>
            <div class="metric-v tnum" id="mPerms">--</div>
            <div class="metric-s">共 7 项可控能力</div>
          </div>
        </div>

        <div class="grid-2">
          <div>
            <div class="card">
              <div class="card-h">
                <h3>MCP 接入地址</h3>
                <span class="sub">Streamable HTTP · JSON-RPC 2.0</span>
              </div>
              <div class="card-b">
                <div class="endpoint-box">
                  <div class="endpoint-text" id="mcpUrlText">加载中...</div>
                  <button class="btn icon sm" id="revealBtn" onclick="toggleReveal()" title="显示或隐藏密钥">
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
                  </button>
                </div>
                <div class="btn-group" style="margin-top:12px">
                  <button class="btn primary" id="copyUrlBtn" onclick="copyMcpUrl()">复制连接地址</button>
                  <button class="btn" onclick="switchSection('tunnel')">配置公网隧道</button>
                  <button class="btn" onclick="openRotateModal()">重置密钥</button>
                </div>
              </div>
            </div>

            <div class="card">
              <div class="card-h">
                <h3>客户端配置片段</h3>
                <div class="tabs" id="snippetTabs">
                  <button class="tab active" data-snip="claude">Claude / Cursor</button>
                  <button class="tab" data-snip="generic">通用 MCP</button>
                  <button class="tab" data-snip="curl">curl 测试</button>
                </div>
              </div>
              <div class="card-b">
                <pre class="code-block" id="snippetCode">加载中...</pre>
                <div class="btn-group" style="margin-top:12px">
                  <button class="btn sm" onclick="copySnippet()">复制配置代码</button>
                </div>
              </div>
            </div>
          </div>

          <div class="card" style="align-self:start">
            <div class="card-h">
              <h3>移动端配对</h3>
              <span class="sub">扫码免密登录</span>
            </div>
            <div class="card-b">
              <div class="qr-wrap">
                <div class="qr-frame">
                  <img id="qrImg" alt="远程工作台二维码" src="/api/ui/qr" />
                </div>
                <div style="font-size:12.5px;color:var(--text-2);line-height:1.5">
                  使用手机相机扫描二维码，即可直接进入当前节点的远程工作台。
                </div>
                <a class="btn" href="/remote/chat" style="width:100%">在当前浏览器打开工作台</a>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 1.5 Public Tunnel -->
      <section class="section" id="sec-tunnel">
        <div class="sec-head">
          <div>
            <h2>公网隧道</h2>
            <p>将本机 MCP 服务与远程工作台安全暴露到公网 HTTPS，支持 8 种隧道模式在线切换。</p>
          </div>
          <span class="tag" id="tunnelStatusTag">仅本地模式</span>
        </div>

        <div class="card">
          <div class="card-h">
            <h3>当前隧道状态</h3>
            <span class="sub" id="tunnelProviderSub">未启用公网穿透</span>
          </div>
          <div class="card-b">
            <div id="tunnelConnectedBox" style="display:none">
              <div class="field-label">公网访问地址</div>
              <div class="endpoint-box">
                <div class="endpoint-text" id="tunnelPublicUrl">-</div>
                <button class="btn sm" onclick="copyText(state.data?.tunnel?.publicUrl || '', '已复制公网地址')">复制</button>
              </div>
              <div class="btn-group" style="margin-top:12px">
                <a class="btn primary" id="tunnelOpenWorkbench" href="#" target="_blank" rel="noopener">打开公网工作台</a>
                <button class="btn" onclick="copyMcpUrl()">复制公网 MCP 地址</button>
                <button class="btn danger" id="tunnelStopBtn" onclick="stopTunnel()">断开隧道</button>
              </div>
            </div>
            <div id="tunnelLocalHint" style="font-size:13.5px;color:var(--text-2);line-height:1.55">
              当前仅监听本机回环地址（127.0.0.1）。在下方选择任意隧道方式并点击「开启公网隧道」，即可获取 HTTPS 公网地址并自动更新手机配对二维码。
            </div>
            <div id="tunnelErrorBox" style="display:none;margin-top:12px;padding:10px 12px;border-radius:var(--radius-sm);border:1px solid var(--err-border);background:var(--err-bg);color:var(--err);font-size:13px"></div>
          </div>
        </div>

        <div class="card">
          <div class="card-h">
            <h3>选择隧道提供方</h3>
            <span class="sub">自动检测本机已安装的客户端</span>
          </div>
          <div class="card-b">
            <div class="provider-grid" id="tunnelProviderGrid"></div>

            <div id="tunnelParamsCF" class="form-grid" style="display:none">
              <div>
                <label class="field-label" for="cfTokenInput">Cloudflare Tunnel Token</label>
                <input id="cfTokenInput" class="input mono" type="password" placeholder="粘贴 eyJ... Token（留空保持已保存值）" autocomplete="off" />
              </div>
              <div>
                <label class="field-label" for="cfHostInput">自定义域名 (Hostname)</label>
                <input id="cfHostInput" class="input mono" type="text" placeholder="例如 mcp.example.com" />
              </div>
            </div>

            <div id="tunnelParamsFRP" class="form-grid" style="display:none">
              <div>
                <label class="field-label" for="frpServerInput">FRP 服务器地址</label>
                <input id="frpServerInput" class="input mono" type="text" placeholder="例如 frp.example.com" />
              </div>
              <div>
                <label class="field-label" for="frpPortInput">FRP 服务端口</label>
                <input id="frpPortInput" class="input mono" type="number" value="7000" />
              </div>
              <div>
                <label class="field-label" for="frpTokenInput">FRP 认证 Token</label>
                <input id="frpTokenInput" class="input mono" type="password" placeholder="留空保持已保存值" autocomplete="off" />
              </div>
              <div>
                <label class="field-label" for="frpDomainInput">绑定公网域名</label>
                <input id="frpDomainInput" class="input mono" type="text" placeholder="例如 mcp.example.com" />
              </div>
            </div>

            <div class="btn-group" style="margin-top:16px">
              <button class="btn primary" id="tunnelStartBtn" onclick="startSelectedTunnel()">开启公网隧道</button>
              <button class="btn" onclick="loadAll(true)">重新检测客户端</button>
            </div>
          </div>
        </div>
      </section>

      <!-- 2. Permissions -->
      <section class="section" id="sec-permissions">
        <div class="sec-head">
          <div>
            <h2>权限控制</h2>
            <p>所有开关实时生效，并会立即向已连接的 MCP 客户端广播工具列表变更。</p>
          </div>
          <div class="btn-group">
            <button class="btn sm" onclick="applyPreset('readonly')">仅只读</button>
            <button class="btn sm" onclick="applyPreset('dev')">开发模式</button>
            <button class="btn sm primary" onclick="applyPreset('full')">完全控制</button>
          </div>
        </div>

        <div class="card">
          <div class="card-h"><h3>文件与命令</h3><span class="sub">影响代码编辑与终端执行能力</span></div>
          <div class="card-b" id="permGroupCore"></div>
        </div>

        <div class="card">
          <div class="card-h"><h3>桌面与多智能体</h3><span class="sub">屏幕视觉、键鼠自动化与本地 Agent 编排</span></div>
          <div class="card-b" id="permGroupDesktop"></div>
        </div>
      </section>

      <!-- 3. Allowed Roots -->
      <section class="section" id="sec-roots">
        <div class="sec-head">
          <div>
            <h2>授权目录</h2>
            <p>所有文件读写、搜索和终端工作目录均被严格限制在以下白名单路径内。</p>
          </div>
        </div>

        <div class="card">
          <div class="card-h"><h3>添加目录</h3><span class="sub">支持绝对路径，立即生效</span></div>
          <div class="card-b">
            <form id="addRootForm" class="input-row">
              <input id="newRoot" class="input mono" type="text" placeholder="例如 E:\work 或 /Users/name/projects" autocomplete="off" />
              <button class="btn primary" type="submit">添加目录</button>
            </form>
          </div>
        </div>

        <div class="card">
          <div class="card-h"><h3>已授权路径</h3><span class="sub tnum" id="rootsCountLabel">0 个目录</span></div>
          <div class="card-b" id="rootsList"></div>
        </div>
      </section>

      <!-- 3.5 Skills & GUIDE -->
      <section class="section" id="sec-skills">
        <div class="sec-head">
          <div>
            <h2>技能与规则</h2>
            <p>管理本机发现的 Agent Skills、Mesh 跨工具同步，以及全局 GUIDE.md 行为规则。</p>
          </div>
        </div>

        <div class="card">
          <div class="card-h">
            <h3>Mesh 技能同步</h3>
            <span class="sub">同步 localmcp-mesh 到 28 个主流 Agent 工具目录</span>
          </div>
          <div class="card-b">
            <div class="btn-group">
              <button class="btn primary" onclick="runMesh('install')">一键安装 Mesh 技能</button>
              <button class="btn" onclick="runMesh('uninstall')">卸载 Mesh 技能</button>
            </div>
            <div id="meshResultText" class="row-desc" style="margin-top:10px"></div>
          </div>
        </div>

        <div class="card">
          <div class="card-h">
            <h3>本地 Skills</h3>
            <span class="sub tnum" id="skillsCountLabel">0 项</span>
          </div>
          <div class="card-b">
            <div class="toolbar">
              <input id="skillSearch" class="input" type="text" placeholder="按名称筛选技能..." oninput="renderSkills()" />
            </div>
            <div class="skill-scroll" id="skillsList"></div>
          </div>
        </div>

        <div class="card">
          <div class="card-h">
            <h3>全局规则 (GUIDE.md)</h3>
            <span class="sub mono" id="guidePathLabel">-</span>
          </div>
          <div class="card-b">
            <textarea id="guideEditor" class="textarea" placeholder="编写全局协作规范或路径约定，MCP 客户端连接时会自动读取..."></textarea>
            <div class="btn-group" style="margin-top:12px">
              <button class="btn primary" onclick="saveGuide()">保存 GUIDE.md</button>
            </div>
          </div>
        </div>
      </section>

      <!-- 4. Server & Security -->
      <section class="section" id="sec-settings">
        <div class="sec-head">
          <div>
            <h2>服务与安全</h2>
            <p>管理节点名称、二次验证 Control PIN，以及查看本机已发现的智能体引擎。</p>
          </div>
        </div>

        <div class="card">
          <div class="card-h"><h3>节点标识与图标</h3><span class="sub">显示在 MCP 客户端与工作台顶部，修改自动持久化到 .env</span></div>
          <div class="card-b">
            <form id="serverNameForm" class="input-row">
              <input id="serverNameInput" class="input" type="text" maxlength="80" placeholder="例如 LocalMCP (Workstation)" />
              <button class="btn primary" type="submit">保存名称</button>
            </form>
            <div style="margin-top:14px">
              <div class="field-label">设备图标预设</div>
              <div class="preset-icons" id="presetIcons"></div>
            </div>
          </div>
        </div>

        <div class="card">
          <div class="card-h">
            <h3>Control PIN 二次保护</h3>
            <span class="tag" id="pinStatusTag">未设置</span>
          </div>
          <div class="card-b">
            <p style="margin:0 0 12px;font-size:13px;color:var(--text-2)">启用后，执行写入、Shell 或桌面控制等敏感工具时需提供此 PIN 码。留空保存可清除 PIN。</p>
            <form id="pinForm" class="input-row">
              <input id="pinInput" class="input mono" type="password" placeholder="输入新 Control PIN（留空即清除）" autocomplete="new-password" />
              <button class="btn primary" type="submit">更新 PIN</button>
            </form>
          </div>
        </div>

        <div class="card">
          <div class="card-h"><h3>本机智能体引擎与配额</h3><span class="sub tnum" id="quotaSummarySub">自动检测本地 CLI 与任务统计</span></div>
          <div class="card-b">
            <div class="engines-grid" id="enginesGrid"></div>
          </div>
        </div>

        <div class="card">
          <div class="card-h"><h3>协作节点 (Collab Nodes)</h3><span class="sub">记录局域网或公网中的其他 LocalMCP 节点</span></div>
          <div class="card-b">
            <form id="addCollabForm" class="form-grid" style="margin-top:0;margin-bottom:14px">
              <input id="collabName" class="input" type="text" placeholder="节点名称，如 Mac Studio" />
              <div class="input-row">
                <input id="collabUrl" class="input mono" type="text" placeholder="https://... 或 http://192.168.x.x:8787" />
                <button class="btn primary" type="submit">添加</button>
              </div>
            </form>
            <div id="collabList"></div>
          </div>
        </div>

        <div class="card">
          <div class="card-h"><h3>系统服务与版本检查</h3><span class="tag" id="autostartTag">未安装</span></div>
          <div class="card-b">
            <div class="row">
              <div>
                <div class="row-title">开机自动启动</div>
                <div class="row-desc mono" id="autostartPath">注册当前可执行文件随系统登录自动启动</div>
              </div>
              <div class="btn-group">
                <button class="btn sm primary" id="autostartInstallBtn" onclick="toggleAutostart('install')">安装自启</button>
                <button class="btn sm" id="autostartUninstallBtn" onclick="toggleAutostart('uninstall')">卸载自启</button>
              </div>
            </div>
            <div class="row">
              <div>
                <div class="row-title">上游版本检查</div>
                <div class="row-desc" id="updateCheckText">当前版本 v__VERSION__</div>
              </div>
              <button class="btn sm" onclick="checkUpdates()">检查更新</button>
            </div>
          </div>
        </div>

        <div class="card danger">
          <div class="card-h"><h3>凭据与配置维护</h3><span class="sub">敏感操作</span></div>
          <div class="card-b">
            <div class="row">
              <div>
                <div class="row-title">热重载 .env 配置文件</div>
                <div class="row-desc mono" id="envPathText">从磁盘重新读取环境变量配置</div>
              </div>
              <button class="btn" onclick="reloadCfg()">立即重载</button>
            </div>
            <div class="row">
              <div>
                <div class="row-title">重置 Secret Key</div>
                <div class="row-desc">生成新的 48 位随机密钥，旧的连接地址与外部客户端会话将立即失效。</div>
              </div>
              <button class="btn danger" onclick="openRotateModal()">重置密钥</button>
            </div>
          </div>
        </div>
      </section>

      <!-- 5. Audit Logs -->
      <section class="section" id="sec-logs">
        <div class="sec-head">
          <div>
            <h2>审计日志</h2>
            <p>记录每一次 MCP 工具调用的时间、执行状态与耗时，便于排查和追溯。</p>
          </div>
          <div class="btn-group">
            <label style="display:inline-flex;align-items:center;gap:8px;font-size:13px;color:var(--text-2);cursor:pointer">
              <span>自动刷新</span>
              <button type="button" class="switch" id="autoRefreshSwitch" role="switch" aria-checked="false" onclick="toggleAutoRefresh()"></button>
            </label>
            <button class="btn sm" onclick="loadAll(true)">立即刷新</button>
          </div>
        </div>

        <div class="card">
          <div class="card-b">
            <div class="toolbar">
              <input id="logSearch" class="input" type="text" placeholder="按工具名或错误信息筛选..." oninput="renderLogs()" />
              <div class="tabs" id="logStatusTabs">
                <button class="tab active" data-st="all">全部</button>
                <button class="tab" data-st="ok">成功</button>
                <button class="tab" data-st="err">失败</button>
              </div>
            </div>
            <div class="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th style="width:165px">时间</th>
                    <th style="width:74px">状态</th>
                    <th>工具名称</th>
                    <th style="width:90px;text-align:right">耗时</th>
                  </tr>
                </thead>
                <tbody id="logsBody">
                  <tr><td colspan="4" class="empty">加载中...</td></tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </section>
    </main>
  </div>
</div>

<!-- Confirm Modal -->
<div class="modal-backdrop" id="confirmModal" role="dialog" aria-modal="true">
  <div class="modal">
    <div class="modal-b">
      <h3 id="modalTitle">确认操作</h3>
      <p id="modalDesc"></p>
    </div>
    <div class="modal-f">
      <button class="btn" onclick="closeModal()">取消</button>
      <button class="btn danger" id="modalConfirmBtn">确认</button>
    </div>
  </div>
</div>

<div class="toasts" id="toasts"></div>

<script>
const state = {
  data: null,
  revealed: false,
  snippet: 'claude',
  logFilter: 'all',
  selectedTunnelMode: 'auto',
  tunnelBusy: false,
  autoRefresh: false,
  autoTimer: null,
  uptimeBase: 0,
  uptimeFetchedAt: Date.now()
};

const permGroups = {
  core: [
    { key: 'allowWrites', title: '文件写入与编辑', env: 'ALLOW_WRITES', desc: '允许创建、修改、补丁和传输授权目录内的文件。' },
    { key: 'allowShell', title: '终端与命令执行', env: 'ALLOW_SHELL', desc: '允许在受限安全命令集下执行 Shell / PowerShell 命令。' },
    { key: 'allowUnsafeShell', title: '无限制命令执行', env: 'ALLOW_UNSAFE_SHELL', desc: '解除安全命令白名单限制，允许执行任意本机命令。', risk: true },
    { key: 'allowOpen', title: '打开本地应用与链接', env: 'ALLOW_OPEN', desc: '允许通过系统默认程序打开文件、目录或网页 URL。' }
  ],
  desktop: [
    { key: 'allowScreenshot', title: '屏幕截图', env: 'ALLOW_SCREENSHOT', desc: '允许截取当前桌面画面供客户端分析。' },
    { key: 'allowGui', title: '键鼠与桌面控制', env: 'ALLOW_GUI', desc: '允许移动鼠标、点击、输入文本及后台窗口自动化。' },
    { key: 'allowAgents', title: '多智能体调度', env: 'ALLOW_AGENTS', desc: '允许发现本机会话并向 Claude / Codex / Gemini 等引擎分发任务。' }
  ]
};

const sectionTitles = {
  overview: '概览与接入',
  tunnel: '公网隧道',
  permissions: '权限控制',
  roots: '授权目录',
  skills: '技能与规则',
  settings: '服务与安全',
  logs: '审计日志'
};

const tunnelDescriptions = {
  auto: '自动优先使用 Cloudflare Quick，否则回退到 localhost.run SSH 隧道。',
  cloudflare_quick: '零配置免费临时公网 HTTPS（trycloudflare.com），首次使用自动下载 cloudflared。',
  cloudflare_auth: '使用自有 Cloudflare Zero Trust Token 绑定固定自定义域名，首次使用自动下载 cloudflared。',
  tunnl_gg: '基于系统自带 SSH 的轻量公网反向隧道（tunnl.gg），无需安装额外客户端。',
  localhost_run: '基于系统自带 SSH 的即时 HTTPS 隧道（lhr.life），无需安装额外客户端。',
  frp_custom: '连接到自建 FRP 服务端并绑定自定义域名，自动复用已有 frpc 或首次自动下载。',
  tailscale_funnel: '通过 Tailscale Funnel 直接暴露公网 HTTPS，优先使用本机 Tailscale 或自动下载免装版 tsfunnel。',
  local: '关闭公网穿透，仅允许本机 127.0.0.1 回环访问。'
};

function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

function toast(msg, isErr) {
  const el = document.createElement('div');
  el.className = 'toast' + (isErr ? ' err' : '');
  el.textContent = msg;
  document.getElementById('toasts').appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .2s'; setTimeout(() => el.remove(), 220); }, 2400);
}

async function api(path, opts) {
  const res = await fetch(path, opts);
  if (res.status === 401) { location.href = '/admin'; return null; }
  const data = await res.json().catch(() => ({ ok: false, error: '响应解析失败' }));
  if (!res.ok || data.ok === false) throw new Error(data.error || ('HTTP ' + res.status));
  return data;
}

function maskUrl(url) {
  if (!url) return '';
  return url.replace(/([?&]secret-key=)([^&]+)/i, '$1••••••••••••••••');
}

function formatUptime(sec) {
  sec = Math.max(0, Math.floor(sec));
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = sec % 60;
  if (d > 0) return d + 'd ' + h + 'h ' + m + 'm';
  if (h > 0) return h + 'h ' + m + 'm ' + s + 's';
  if (m > 0) return m + 'm ' + s + 's';
  return s + 's';
}

function formatTime(iso) {
  if (!iso) return '-';
  const d = new Date(iso);
  if (isNaN(d.getTime())) return iso;
  return d.toLocaleTimeString('zh-CN', { hour12: false }) + '.' + String(d.getMilliseconds()).padStart(3, '0');
}

function buildSnippet(type) {
  const d = state.data;
  if (!d) return '';
  const url = state.revealed ? d.mcpUrl : maskUrl(d.mcpUrl);
  const slug = (d.serverName || 'localmcp').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'localmcp';
  if (type === 'claude') {
    return JSON.stringify({ mcpServers: { [slug]: { url } } }, null, 2);
  }
  if (type === 'generic') {
    return JSON.stringify({ name: d.serverName, transport: 'streamable-http', url }, null, 2);
  }
  return 'curl -s -X POST \\\n  -H "Content-Type: application/json" \\\n  -d \'{"jsonrpc":"2.0","id":1,"method":"tools/list"}\' \\\n  "' + url + '"';
}

function renderOverview() {
  const d = state.data;
  if (!d) return;
  document.getElementById('sideName').textContent = d.serverName || 'LocalMCP';
  document.title = (d.serverName || 'LocalMCP') + ' · 控制台';
  document.getElementById('deviceIdTag').textContent = d.deviceId || '-';
  document.getElementById('mPlatform').textContent = (d.platform || 'go') + ' · v' + (d.version || '');
  document.getElementById('mPort').textContent = ':' + (d.port || 8787);
  document.getElementById('mMode').textContent = (d.tunnel?.status === 'connected' ? ('公网 · ' + (d.tunnel.resolvedProvider || d.tunnel.mode)) : (d.connectionMode === 'local' ? '仅本地回环' : ('隧道 · ' + (d.tunnelMode || 'auto'))));
  const tb = document.getElementById('navTunnelBadge');
  if (d.tunnel?.status === 'connected') {
    tb.textContent = '已连接';
    tb.style.background = 'var(--ok-bg)';
    tb.style.color = 'var(--ok)';
  } else if (d.tunnel?.status === 'error') {
    tb.textContent = '异常';
    tb.style.background = 'var(--err-bg)';
    tb.style.color = 'var(--err)';
  } else {
    tb.textContent = '本地';
    tb.style.background = '';
    tb.style.color = '';
  }
  document.getElementById('mRoots').textContent = String((d.allowedRoots || []).length);
  const enabledPerms = Object.values(d.permissions || {}).filter(Boolean).length;
  document.getElementById('mPerms').textContent = enabledPerms + ' / 7';
  document.getElementById('navPermCount').textContent = enabledPerms + '/7';
  document.getElementById('navRootCount').textContent = String((d.allowedRoots || []).length);
  document.getElementById('navLogCount').textContent = String((d.recentEvents || []).length);

  document.getElementById('mcpUrlText').textContent = state.revealed ? (d.mcpUrl || '') : maskUrl(d.mcpUrl || '');
  document.getElementById('snippetCode').textContent = buildSnippet(state.snippet);
}

const defaultTunnelProviders = [
  { id: 'auto', name: '自动选择', available: true, autoDownload: false },
  { id: 'cloudflare_quick', name: 'Cloudflare Quick', available: true, autoDownload: true },
  { id: 'cloudflare_auth', name: 'Cloudflare Tunnel', available: true, autoDownload: true },
  { id: 'tunnl_gg', name: 'Tunnl.gg (SSH)', available: true, autoDownload: false },
  { id: 'localhost_run', name: 'localhost.run (SSH)', available: true, autoDownload: false },
  { id: 'frp_custom', name: '自定义 FRP', available: true, autoDownload: false },
  { id: 'tailscale_funnel', name: 'Tailscale Funnel', available: true, autoDownload: true },
  { id: 'local', name: '仅本地回环', available: true, autoDownload: false }
];

function renderTunnel() {
  const t = state.data?.tunnel || { status: 'local', mode: 'auto', providers: defaultTunnelProviders };
  if (!state._tunnelInit) {
    state.selectedTunnelMode = (t.mode && t.mode !== 'local') ? t.mode : 'auto';
    state._tunnelInit = true;
  }
  const tag = document.getElementById('tunnelStatusTag');
  const sub = document.getElementById('tunnelProviderSub');
  const connBox = document.getElementById('tunnelConnectedBox');
  const localHint = document.getElementById('tunnelLocalHint');
  const errBox = document.getElementById('tunnelErrorBox');

  if (t.status === 'connected' && t.publicUrl) {
    tag.textContent = '公网已连接';
    tag.className = 'tag ok';
    sub.textContent = '当前通道：' + (t.resolvedProvider || t.mode);
    connBox.style.display = '';
    localHint.style.display = 'none';
    document.getElementById('tunnelPublicUrl').textContent = t.publicUrl;
    document.getElementById('tunnelOpenWorkbench').href = t.publicUrl + '/remote/chat';
  } else if (t.status === 'connecting') {
    tag.textContent = '连接中...';
    tag.className = 'tag warn';
    sub.textContent = '正在建立通道：' + (t.resolvedProvider || t.mode);
    connBox.style.display = 'none';
    localHint.style.display = '';
  } else if (t.status === 'error') {
    tag.textContent = '连接失败';
    tag.className = 'tag err';
    sub.textContent = '最近尝试：' + (t.resolvedProvider || t.mode);
    connBox.style.display = 'none';
    localHint.style.display = '';
  } else {
    tag.textContent = '仅本地模式';
    tag.className = 'tag';
    sub.textContent = '未启用公网穿透';
    connBox.style.display = 'none';
    localHint.style.display = '';
  }

  if (t.lastError) {
    errBox.style.display = '';
    errBox.textContent = t.lastError;
  } else {
    errBox.style.display = 'none';
  }

  const cfHost = document.getElementById('cfHostInput');
  if (document.activeElement !== cfHost && t.cfHostname) cfHost.value = t.cfHostname;
  const frpSrv = document.getElementById('frpServerInput');
  if (document.activeElement !== frpSrv && t.frpServer) frpSrv.value = t.frpServer;
  const frpPort = document.getElementById('frpPortInput');
  if (document.activeElement !== frpPort && t.frpPort) frpPort.value = t.frpPort;
  const frpDom = document.getElementById('frpDomainInput');
  if (document.activeElement !== frpDom && t.frpDomain) frpDom.value = t.frpDomain;

  const providers = (Array.isArray(t.providers) && t.providers.length) ? t.providers : defaultTunnelProviders;
  document.getElementById('tunnelProviderGrid').innerHTML = providers.map(p => {
    const sel = state.selectedTunnelMode === p.id;
    const isActive = t.status === 'connected' && (t.resolvedProvider === p.id || t.mode === p.id);
    const badge = isActive
      ? '<span class="tag ok">运行中</span>'
      : (p.available && !p.autoDownload
          ? '<span class="tag ok">可用</span>'
          : (p.autoDownload
              ? '<span class="tag" style="background:rgba(37,99,235,0.08);color:#2563eb;border-color:rgba(37,99,235,0.22)">首次自动下载</span>'
              : '<span class="tag">缺少 ' + esc(p.binary || '客户端') + '</span>'));
    return '<button type="button" class="provider-card' + (sel ? ' selected' : '') + '" onclick="selectTunnelMode(\'' + p.id + '\')">' +
      '<div class="provider-top"><span class="provider-name">' + esc(p.name) + '</span>' + badge + '</div>' +
      '<div class="provider-desc">' + esc(tunnelDescriptions[p.id] || '') + '</div>' +
    '</button>';
  }).join('');

  document.getElementById('tunnelParamsCF').style.display = state.selectedTunnelMode === 'cloudflare_auth' ? '' : 'none';
  document.getElementById('tunnelParamsFRP').style.display = state.selectedTunnelMode === 'frp_custom' ? '' : 'none';

  const startBtn = document.getElementById('tunnelStartBtn');
  if (!state.tunnelBusy) {
    startBtn.disabled = false;
    startBtn.textContent = state.selectedTunnelMode === 'local' ? '切换为仅本地模式' : (t.status === 'connected' ? '切换并重启隧道' : '开启公网隧道');
  }
}

function selectTunnelMode(mode) {
  state.selectedTunnelMode = mode;
  renderTunnel();
}

async function startSelectedTunnel() {
  if (state.tunnelBusy) return;
  const mode = state.selectedTunnelMode;
  if (mode === 'local') {
    await stopTunnel();
    return;
  }
  state.tunnelBusy = true;
  const btn = document.getElementById('tunnelStartBtn');
  btn.disabled = true;
  btn.innerHTML = '<span class="spin"></span><span>正在建立公网隧道（最多 15 秒）...</span>';
  try {
    const payload = {
      mode,
      cfToken: document.getElementById('cfTokenInput').value.trim(),
      cfHostname: document.getElementById('cfHostInput').value.trim(),
      frpServer: document.getElementById('frpServerInput').value.trim(),
      frpPort: Number(document.getElementById('frpPortInput').value || 7000),
      frpToken: document.getElementById('frpTokenInput').value.trim(),
      frpDomain: document.getElementById('frpDomainInput').value.trim()
    };
    await api('/api/ui/admin/tunnel/start', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    document.getElementById('qrImg').src = '/api/ui/qr?t=' + Date.now();
    await loadAll(false);
    toast(state.data?.tunnel?.publicUrl ? '公网隧道已建立' : '隧道进程已启动');
  } catch (err) {
    await loadAll(false);
    toast(err.message || '开启隧道失败', true);
  } finally {
    state.tunnelBusy = false;
    renderTunnel();
  }
}

async function stopTunnel() {
  if (state.tunnelBusy) return;
  state.tunnelBusy = true;
  try {
    await api('/api/ui/admin/tunnel/stop', { method: 'POST' });
    document.getElementById('qrImg').src = '/api/ui/qr?t=' + Date.now();
    await loadAll(false);
    toast('已断开公网隧道，切回本地模式');
  } catch (err) {
    toast(err.message || '断开失败', true);
  } finally {
    state.tunnelBusy = false;
    renderTunnel();
  }
}

function renderPermissions() {
  const perms = state.data?.permissions || {};
  const renderList = (items) => items.map(item => {
    const on = !!perms[item.key];
    return '<div class="row">' +
      '<div>' +
        '<div class="row-title"><span>' + esc(item.title) + '</span>' +
        '<span class="tag">' + esc(item.env) + '</span>' +
        (item.risk ? '<span class="tag warn">高权限</span>' : '') +
        '</div>' +
        '<div class="row-desc">' + esc(item.desc) + '</div>' +
      '</div>' +
      '<button type="button" class="switch" role="switch" aria-checked="' + (on ? 'true' : 'false') + '" onclick="togglePerm(\'' + item.key + '\',' + (!on) + ')"></button>' +
    '</div>';
  }).join('');
  document.getElementById('permGroupCore').innerHTML = renderList(permGroups.core);
  document.getElementById('permGroupDesktop').innerHTML = renderList(permGroups.desktop);
}

function renderRoots() {
  const roots = state.data?.allowedRoots || [];
  document.getElementById('rootsCountLabel').textContent = roots.length + ' 个目录';
  if (!roots.length) {
    document.getElementById('rootsList').innerHTML = '<div class="empty">尚未配置授权目录</div>';
    return;
  }
  document.getElementById('rootsList').innerHTML = roots.map((r, i) =>
    '<div class="row">' +
      '<div style="min-width:0;display:flex;align-items:center;gap:10px">' +
        '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="flex:none;color:var(--text-3)"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>' +
        '<span class="mono" style="word-break:break-all;font-size:13px">' + esc(r) + '</span>' +
      '</div>' +
      '<div class="btn-group" style="flex:none">' +
        '<button class="btn sm" onclick="copyText(' + JSON.stringify(r) + ', \'已复制路径\')">复制</button>' +
        '<button class="btn sm danger" ' + (roots.length <= 1 ? 'disabled title="至少保留一个授权目录"' : 'onclick="removeRoot(' + i + ')"') + '>移除</button>' +
      '</div>' +
    '</div>'
  ).join('');
}

function renderSettings() {
  const d = state.data;
  if (!d) return;
  const nameEl = document.getElementById('serverNameInput');
  if (document.activeElement !== nameEl) nameEl.value = d.serverName || '';
  const pinTag = document.getElementById('pinStatusTag');
  pinTag.textContent = d.hasControlPin ? '已启用' : '未设置';
  pinTag.className = 'tag ' + (d.hasControlPin ? 'ok' : '');
  document.getElementById('envPathText').textContent = d.envFilePath || '从磁盘重新读取环境变量配置';

  const engines = Array.isArray(d.engines) ? d.engines : [];
  const q = d.quota || {};
  document.getElementById('quotaSummarySub').textContent = '总任务 ' + (q.totalTasks ?? 0) + ' · 运行中 ' + (q.runningTasks ?? 0) + ' · 已注册 Agent ' + (q.registeredAgents ?? 0);
  if (!engines.length) {
    document.getElementById('enginesGrid').innerHTML = '<div class="empty" style="grid-column:1/-1;padding:16px">未检测到本地 CLI 引擎</div>';
  } else {
    document.getElementById('enginesGrid').innerHTML = engines.map(e => {
      const ok = !!e.available;
      return '<div class="engine-item">' +
        '<span class="engine-name">' + esc(e.name || e.id) + '</span>' +
        '<span class="tag ' + (ok ? 'ok' : '') + '">' + (ok ? '可用' : '未安装') + '</span>' +
      '</div>';
    }).join('');
  }

  // Preset icons
  const presets = ['windows', 'mac', 'linux', 'server', 'cloud'];
  const curPreset = d.iconPreset || '';
  document.getElementById('presetIcons').innerHTML = presets.map(p =>
    '<button type="button" class="preset-icon' + (curPreset === p ? ' active' : '') + '" onclick="setIconPreset(\'' + p + '\')">' +
      '<img src="/assets/presets/' + p + '.png" alt="' + p + '" /><span>' + p + '</span>' +
    '</button>'
  ).join('');

  // Autostart
  const as = d.autostart || {};
  const asTag = document.getElementById('autostartTag');
  asTag.textContent = as.installed ? '已安装' : '未安装';
  asTag.className = 'tag ' + (as.installed ? 'ok' : '');
  document.getElementById('autostartPath').textContent = as.path || '注册当前可执行文件随系统登录自动启动';
  document.getElementById('autostartInstallBtn').style.display = as.installed ? 'none' : '';
  document.getElementById('autostartUninstallBtn').style.display = as.installed ? '' : 'none';

  // Collab nodes
  const nodes = Array.isArray(d.collabNodes) ? d.collabNodes : [];
  if (!nodes.length) {
    document.getElementById('collabList').innerHTML = '<div class="empty" style="padding:16px">尚未添加协作节点</div>';
  } else {
    document.getElementById('collabList').innerHTML = nodes.map((n, i) =>
      '<div class="row">' +
        '<div style="min-width:0"><div class="row-title">' + esc(n.name) + '</div><div class="row-desc mono">' + esc(n.url) + '</div></div>' +
        '<div class="btn-group">' +
          '<a class="btn sm" href="' + esc(n.url) + '" target="_blank" rel="noopener">打开</a>' +
          '<button class="btn sm danger" onclick="removeCollab(' + i + ')">移除</button>' +
        '</div>' +
      '</div>'
    ).join('');
  }
}

function renderSkills() {
  const d = state.data;
  if (!d) return;
  const all = Array.isArray(d.skills) ? d.skills : [];
  document.getElementById('navSkillCount').textContent = String(all.length);
  document.getElementById('skillsCountLabel').textContent = all.length + ' 项技能';
  document.getElementById('guidePathLabel').textContent = d.guidePath || 'GUIDE.md';
  const ge = document.getElementById('guideEditor');
  if (document.activeElement !== ge && !state._guideDirty) {
    ge.value = d.guideContent || '';
  }

  const disabled = new Set((d.disabledSkills || []).map(x => String(x)));
  const pinned = new Set((d.pinnedSkills || []).map(x => String(x)));
  const q = (document.getElementById('skillSearch')?.value || '').trim().toLowerCase();
  const filtered = all.filter(s => !q || String(s.name || '').toLowerCase().includes(q) || String(s.description || '').toLowerCase().includes(q));
  if (!filtered.length) {
    document.getElementById('skillsList').innerHTML = '<div class="empty" style="padding:20px">未发现匹配的技能</div>';
    return;
  }
  document.getElementById('skillsList').innerHTML = filtered.map(s => {
    const name = String(s.name || '');
    const isOff = disabled.has(name);
    const isPin = pinned.has(name);
    return '<div class="row">' +
      '<div style="min-width:0">' +
        '<div class="row-title"><span class="mono">' + esc(name) + '</span>' + (isPin ? '<span class="tag ok">已置顶</span>' : '') + '</div>' +
        '<div class="row-desc">' + esc(s.description || s.path || '') + '</div>' +
      '</div>' +
      '<div class="btn-group" style="flex:none">' +
        '<button class="btn sm' + (isPin ? ' primary' : '') + '" onclick="toggleSkillPin(' + JSON.stringify(name) + ')">' + (isPin ? '取消置顶' : '置顶') + '</button>' +
        '<button type="button" class="switch" role="switch" aria-checked="' + (!isOff ? 'true' : 'false') + '" onclick="toggleSkillEnable(' + JSON.stringify(name) + ')"></button>' +
      '</div>' +
    '</div>';
  }).join('');
}

document.getElementById('guideEditor').addEventListener('input', () => { state._guideDirty = true; });

async function saveGuide() {
  try {
    await api('/api/ui/admin/guide', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ content: document.getElementById('guideEditor').value })
    });
    state._guideDirty = false;
    toast('已保存 GUIDE.md');
  } catch (err) {
    toast(err.message || '保存失败', true);
  }
}

async function toggleSkillEnable(name) {
  const disabled = new Set(state.data?.disabledSkills || []);
  if (disabled.has(name)) disabled.delete(name); else disabled.add(name);
  try {
    await api('/api/ui/admin/skills', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ disabledSkills: Array.from(disabled), pinnedSkills: state.data?.pinnedSkills || [] })
    });
    await loadAll(false);
    toast(disabled.has(name) ? '已禁用技能 ' + name : '已启用技能 ' + name);
  } catch (err) { toast(err.message || '更新失败', true); }
}

async function toggleSkillPin(name) {
  const pinned = new Set(state.data?.pinnedSkills || []);
  if (pinned.has(name)) pinned.delete(name); else pinned.add(name);
  try {
    await api('/api/ui/admin/skills', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ disabledSkills: state.data?.disabledSkills || [], pinnedSkills: Array.from(pinned) })
    });
    await loadAll(false);
    toast(pinned.has(name) ? '已置顶 ' + name : '已取消置顶');
  } catch (err) { toast(err.message || '更新失败', true); }
}

async function runMesh(action) {
  try {
    const res = await api('/api/ui/admin/mesh', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action })
    });
    const r = res.result || {};
    document.getElementById('meshResultText').textContent = (action === 'install' ? '安装完成：' : '卸载完成：') + JSON.stringify(r);
    toast(action === 'install' ? 'Mesh 技能已同步' : 'Mesh 技能已卸载');
    loadAll(false);
  } catch (err) { toast(err.message || '操作失败', true); }
}

async function setIconPreset(preset) {
  try {
    await api('/api/ui/admin/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ iconPreset: preset })
    });
    await loadAll(false);
    toast('已更新设备图标预设');
  } catch (err) { toast(err.message || '更新失败', true); }
}

document.getElementById('addCollabForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const name = document.getElementById('collabName').value.trim();
  const url = document.getElementById('collabUrl').value.trim();
  if (!name || !url) return;
  const cur = (state.data?.collabNodes || []).slice();
  cur.push({ id: 'node_' + Date.now(), name, url, addedAt: new Date().toISOString() });
  try {
    await api('/api/ui/admin/collab', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ nodes: cur }) });
    document.getElementById('collabName').value = '';
    document.getElementById('collabUrl').value = '';
    await loadAll(false);
    toast('已添加协作节点');
  } catch (err) { toast(err.message || '添加失败', true); }
});

async function removeCollab(idx) {
  const cur = (state.data?.collabNodes || []).slice();
  cur.splice(idx, 1);
  try {
    await api('/api/ui/admin/collab', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ nodes: cur }) });
    await loadAll(false);
    toast('已移除协作节点');
  } catch (err) { toast(err.message || '移除失败', true); }
}

async function toggleAutostart(action) {
  try {
    const res = await api('/api/ui/admin/service', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action }) });
    await loadAll(false);
    toast(res.message || '操作成功');
  } catch (err) { toast(err.message || '操作失败', true); }
}

async function checkUpdates() {
  const el = document.getElementById('updateCheckText');
  el.textContent = '正在检查上游版本...';
  try {
    const res = await api('/api/ui/admin/update-check');
    if (res.hasUpdate) {
      el.innerHTML = '发现新版本 <span class="mono">v' + esc(res.latestUpstream) + '</span>（当前 v' + esc(res.currentVersion) + '）';
    } else {
      el.textContent = '已是最新上游基线（v' + (res.latestUpstream || res.currentVersion) + '）';
    }
  } catch (err) {
    el.textContent = err.message || '检查更新失败';
  }
}

function renderLogs() {
  const events = (state.data?.recentEvents || []).slice().reverse();
  const q = (document.getElementById('logSearch').value || '').trim().toLowerCase();
  const filtered = events.filter(e => {
    if (state.logFilter === 'ok' && !e.ok) return false;
    if (state.logFilter === 'err' && e.ok) return false;
    if (q) {
      const hay = ((e.tool || '') + ' ' + (e.error || '')).toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
  const tbody = document.getElementById('logsBody');
  if (!filtered.length) {
    tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无匹配的审计记录</td></tr>';
    return;
  }
  tbody.innerHTML = filtered.map(e =>
    '<tr>' +
      '<td class="mono tnum" style="color:var(--text-3);font-size:12px">' + esc(formatTime(e.time)) + '</td>' +
      '<td><span class="tag ' + (e.ok ? 'ok' : 'err') + '">' + (e.ok ? 'OK' : 'ERR') + '</span></td>' +
      '<td><div class="mono" style="font-size:12.5px">' + esc(e.tool || '-') + '</div>' +
        (e.error ? '<div style="font-size:12px;color:var(--err);margin-top:2px">' + esc(e.error) + '</div>' : '') +
      '</td>' +
      '<td class="mono tnum" style="text-align:right;color:var(--text-2);font-size:12.5px">' + esc(e.durationMs ?? 0) + ' ms</td>' +
    '</tr>'
  ).join('');
}

async function loadAll(showToast) {
  try {
    const data = await api('/api/ui/admin/state');
    if (!data) return;
    state.data = data;
    state.uptimeBase = Number(data.uptimeSeconds || 0);
    state.uptimeFetchedAt = Date.now();
    renderOverview();
    renderTunnel();
    renderPermissions();
    renderRoots();
    renderSkills();
    renderSettings();
    renderLogs();
    if (showToast) toast('已刷新状态');
  } catch (err) {
    toast(err.message || '加载失败', true);
  }
}

async function togglePerm(key, val) {
  if (!state.data) return;
  const prev = !!state.data.permissions[key];
  state.data.permissions[key] = val;
  renderPermissions();
  renderOverview();
  try {
    await api('/api/ui/admin/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ permissions: { [key]: val } })
    });
    toast(val ? '权限已开启' : '权限已关闭');
  } catch (err) {
    state.data.permissions[key] = prev;
    renderPermissions();
    renderOverview();
    toast(err.message || '更新失败', true);
  }
}

async function applyPreset(mode) {
  const presets = {
    readonly: { allowWrites: false, allowShell: false, allowUnsafeShell: false, allowScreenshot: false, allowOpen: false, allowGui: false, allowAgents: true },
    dev: { allowWrites: true, allowShell: true, allowUnsafeShell: false, allowScreenshot: true, allowOpen: true, allowGui: false, allowAgents: true },
    full: { allowWrites: true, allowShell: true, allowUnsafeShell: true, allowScreenshot: true, allowOpen: true, allowGui: true, allowAgents: true }
  };
  const next = presets[mode];
  if (!next) return;
  try {
    await api('/api/ui/admin/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ permissions: next })
    });
    await loadAll(false);
    toast('已切换权限预设');
  } catch (err) {
    toast(err.message || '切换失败', true);
  }
}

document.getElementById('addRootForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const input = document.getElementById('newRoot');
  const val = input.value.trim();
  if (!val || !state.data) return;
  const cur = state.data.allowedRoots || [];
  if (cur.some(x => x.toLowerCase() === val.toLowerCase())) {
    toast('该目录已在白名单中', true);
    return;
  }
  try {
    await api('/api/ui/admin/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ allowedRoots: [...cur, val] })
    });
    input.value = '';
    await loadAll(false);
    toast('已添加授权目录');
  } catch (err) {
    toast(err.message || '添加失败', true);
  }
});

async function removeRoot(idx) {
  const cur = (state.data?.allowedRoots || []).slice();
  if (cur.length <= 1) return;
  cur.splice(idx, 1);
  try {
    await api('/api/ui/admin/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ allowedRoots: cur })
    });
    await loadAll(false);
    toast('已移除授权目录');
  } catch (err) {
    toast(err.message || '移除失败', true);
  }
}

document.getElementById('serverNameForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const val = document.getElementById('serverNameInput').value.trim();
  if (!val) return;
  try {
    await api('/api/ui/admin/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ serverName: val })
    });
    await loadAll(false);
    toast('已保存节点名称');
  } catch (err) {
    toast(err.message || '保存失败', true);
  }
});

document.getElementById('pinForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const input = document.getElementById('pinInput');
  const val = input.value.trim();
  try {
    await api('/api/ui/admin/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ controlPin: val })
    });
    input.value = '';
    await loadAll(false);
    toast(val ? '已更新 Control PIN' : '已清除 Control PIN');
  } catch (err) {
    toast(err.message || '更新失败', true);
  }
});

async function reloadCfg() {
  try {
    await api('/api/ui/admin/reload', { method: 'POST' });
    await loadAll(false);
    toast('配置已热重载');
  } catch (err) {
    toast(err.message || '重载失败', true);
  }
}

function toggleReveal() {
  state.revealed = !state.revealed;
  renderOverview();
}

function copyText(text, okMsg) {
  if (!text) return;
  navigator.clipboard.writeText(text).then(() => toast(okMsg || '已复制')).catch(() => toast('复制失败，请手动选择', true));
}

function copyMcpUrl() {
  if (!state.data?.mcpUrl) return;
  copyText(state.data.mcpUrl, '已复制完整 MCP 连接地址');
}

function copySnippet() {
  const prev = state.revealed;
  state.revealed = true;
  const code = buildSnippet(state.snippet);
  state.revealed = prev;
  copyText(code, '已复制配置代码（含完整密钥）');
}

function openRotateModal() {
  document.getElementById('modalTitle').textContent = '重置 Secret Key？';
  document.getElementById('modalDesc').textContent = '重置后将立即生成新的随机密钥，所有使用旧地址的 MCP 客户端需要更新配置才能继续连接。当前浏览器会话会自动保持登录。';
  const btn = document.getElementById('modalConfirmBtn');
  btn.textContent = '确认重置';
  btn.onclick = async () => {
    closeModal();
    try {
      await api('/api/ui/admin/rotate-key', { method: 'POST' });
      document.getElementById('qrImg').src = '/api/ui/qr?t=' + Date.now();
      await loadAll(false);
      toast('已生成新 Secret Key');
    } catch (err) {
      toast(err.message || '重置失败', true);
    }
  };
  document.getElementById('confirmModal').classList.add('open');
}

function closeModal() {
  document.getElementById('confirmModal').classList.remove('open');
}
document.getElementById('confirmModal').addEventListener('click', (e) => {
  if (e.target.id === 'confirmModal') closeModal();
});
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeModal(); });

function toggleAutoRefresh() {
  state.autoRefresh = !state.autoRefresh;
  document.getElementById('autoRefreshSwitch').setAttribute('aria-checked', state.autoRefresh ? 'true' : 'false');
  clearInterval(state.autoTimer);
  if (state.autoRefresh) {
    state.autoTimer = setInterval(() => loadAll(false), 3000);
    toast('已开启 3 秒自动刷新');
  }
}

function switchSection(sec) {
  document.querySelectorAll('.section').forEach(el => el.classList.toggle('active', el.id === 'sec-' + sec));
  document.querySelectorAll('.nav-btn[data-sec]').forEach(el => el.classList.toggle('active', el.dataset.sec === sec));
  document.getElementById('topTitle').textContent = sectionTitles[sec] || '控制台';
}
document.querySelectorAll('.nav-btn[data-sec]').forEach(btn => {
  btn.addEventListener('click', () => switchSection(btn.dataset.sec));
});

document.querySelectorAll('#snippetTabs .tab').forEach(tab => {
  tab.addEventListener('click', () => {
    state.snippet = tab.dataset.snip;
    document.querySelectorAll('#snippetTabs .tab').forEach(t => t.classList.toggle('active', t === tab));
    renderOverview();
  });
});

document.querySelectorAll('#logStatusTabs .tab').forEach(tab => {
  tab.addEventListener('click', () => {
    state.logFilter = tab.dataset.st;
    document.querySelectorAll('#logStatusTabs .tab').forEach(t => t.classList.toggle('active', t === tab));
    renderLogs();
  });
});

function setTheme(mode) {
  localStorage.setItem('localmcp-admin-theme', mode);
  if (mode === 'auto') document.documentElement.removeAttribute('data-theme');
  else document.documentElement.setAttribute('data-theme', mode);
  document.querySelectorAll('#themeSeg button').forEach(b => b.classList.toggle('active', b.dataset.theme === mode));
}
document.querySelectorAll('#themeSeg button').forEach(b => b.addEventListener('click', () => setTheme(b.dataset.theme)));
setTheme(localStorage.getItem('localmcp-admin-theme') || 'auto');

setInterval(() => {
  if (!state.data) return;
  const elapsed = (Date.now() - state.uptimeFetchedAt) / 1000;
  document.getElementById('mUptime').textContent = formatUptime(state.uptimeBase + elapsed);
}, 1000);

renderTunnel();
loadAll(false);
</script>
</body>
</html>`
