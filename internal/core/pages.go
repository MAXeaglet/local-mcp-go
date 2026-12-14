package core

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

// AssetLinksPath is the Android App Links declaration endpoint.
const AssetLinksPath = "/.well-known/assetlinks.json"

// HandleAssetLinks serves /.well-known/assetlinks.json for Android App Links.
func HandleAssetLinks(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != AssetLinksPath {
		return false
	}
	SendJSON(w, http.StatusOK, []map[string]any{
		{
			"relation": []string{"delegate_permission/common.handle_all_urls"},
			"target": map[string]any{
				"namespace":                "android_app",
				"package_name":             "net.localmcp.mobile",
				"sha256_cert_fingerprints": []string{},
			},
		},
	}, nil)
	return true
}

const sharedThemeInitScript = `<script>
(function(){
  try {
    var m = localStorage.getItem('localmcp-admin-theme') || localStorage.getItem('lmcp_ui_theme') || 'auto';
    if (m === 'dark' || m === 'light') document.documentElement.setAttribute('data-theme', m);
  } catch (e) {}
})();
</script>`

const sharedAuthCSS = `
:root{
  color-scheme:light dark;
  --bg:#f8f9fa;--surface:#ffffff;--surface-2:#f1f3f5;--surface-3:#e2e8f0;
  --border:rgba(15,23,42,.08);--border-strong:rgba(15,23,42,.15);
  --text:#0f172a;--text-2:#475569;--text-3:#64748b;
  --accent:#0f172a;--accent-hover:#1e293b;--accent-fg:#ffffff;
  --primary:#2563eb;--primary-hover:#1d4ed8;--primary-soft:rgba(37,99,235,.09);
  --ring:rgba(37,99,235,.22);--focus:#2563eb;
  --ok:#15803d;--ok-bg:rgba(22,163,74,.10);
  --err:#dc2626;--err-bg:rgba(220,38,38,.08);--err-border:rgba(220,38,38,.22);
  --shadow:0 1px 2px rgba(15,23,42,.04),0 12px 32px -12px rgba(15,23,42,.10);
  --radius:14px;--radius-sm:8px;
  --sans:"Inter","Segoe UI Variable","SF Pro Text","PingFang SC","Hiragino Sans GB","Microsoft YaHei UI",-apple-system,BlinkMacSystemFont,sans-serif;
  --mono:"JetBrains Mono","Cascadia Code","SFMono-Regular",ui-monospace,Consolas,monospace;
}
@media(prefers-color-scheme:dark){
  :root:not([data-theme="light"]){
    --bg:#0b0d10;--surface:#12161c;--surface-2:#191f28;--surface-3:#262f3d;
    --border:rgba(241,245,249,.08);--border-strong:rgba(241,245,249,.16);
    --text:#f1f5f9;--text-2:#94a3b8;--text-3:#64748b;
    --accent:#f8fafc;--accent-hover:#e2e8f0;--accent-fg:#0f172a;
    --primary:#3b82f6;--primary-hover:#60a5fa;--primary-soft:rgba(59,130,246,.14);
    --ring:rgba(59,130,246,.28);--focus:#3b82f6;
    --ok:#4ade80;--ok-bg:rgba(34,197,94,.14);
    --err:#f87171;--err-bg:rgba(248,113,113,.12);--err-border:rgba(248,113,113,.26);
    --shadow:0 1px 2px rgba(0,0,0,.35),0 18px 44px -14px rgba(0,0,0,.62);
  }
}
:root[data-theme="dark"]{
  color-scheme:dark;
  --bg:#0b0d10;--surface:#12161c;--surface-2:#191f28;--surface-3:#262f3d;
  --border:rgba(241,245,249,.08);--border-strong:rgba(241,245,249,.16);
  --text:#f1f5f9;--text-2:#94a3b8;--text-3:#64748b;
  --accent:#f8fafc;--accent-hover:#e2e8f0;--accent-fg:#0f172a;
  --primary:#3b82f6;--primary-hover:#60a5fa;--primary-soft:rgba(59,130,246,.14);
  --ring:rgba(59,130,246,.28);--focus:#3b82f6;
  --ok:#4ade80;--ok-bg:rgba(34,197,94,.14);
  --err:#f87171;--err-bg:rgba(248,113,113,.12);--err-border:rgba(248,113,113,.26);
  --shadow:0 1px 2px rgba(0,0,0,.35),0 18px 44px -14px rgba(0,0,0,.62);
}
:root[data-theme="light"]{color-scheme:light}
*{box-sizing:border-box}
html,body{min-height:100%}
body{
  margin:0;background:var(--bg);color:var(--text);
  font:14px/1.55 var(--sans);
  -webkit-font-smoothing:antialiased;-moz-osx-font-smoothing:grayscale;text-rendering:optimizeLegibility;
  display:flex;align-items:center;justify-content:center;padding:28px 20px;
}
.shell{width:min(436px,100%)}
.shell.wide{width:min(640px,100%)}
.brand{display:flex;align-items:center;gap:12px;margin-bottom:20px}
.mark{
  width:36px;height:36px;border-radius:10px;background:var(--accent);color:var(--accent-fg);
  display:grid;place-items:center;flex:none;box-shadow:0 2px 6px rgba(15,23,42,.12);
}
.brand-name{font-size:15.5px;font-weight:600;letter-spacing:-.02em;line-height:1.25}
.brand-sub{font-size:12.5px;color:var(--text-3);margin-top:1px}
.card{
  background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);
  box-shadow:var(--shadow);overflow:hidden;
}
.card-body{padding:26px}
.card-foot{
  padding:13px 26px;background:var(--surface-2);border-top:1px solid var(--border);
  display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;
  font-size:12px;color:var(--text-3);
}
.card-foot a{color:var(--text-2);text-decoration:none;font-weight:500;transition:color .14s}
.card-foot a:hover{color:var(--text)}
h1{margin:0 0 6px;font-size:20px;font-weight:600;letter-spacing:-.025em;line-height:1.3}
.desc{margin:0 0 22px;font-size:13.5px;color:var(--text-2);line-height:1.55}
.field{margin-bottom:16px}
label{display:block;font-size:13px;font-weight:500;color:var(--text);margin-bottom:6px}
.input-wrap{position:relative;display:flex;align-items:center}
input{
  width:100%;height:42px;padding:0 13px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);
  background:var(--bg);color:var(--text);font:13.5px var(--mono);
  outline:none;transition:border-color .15s,box-shadow .15s,background-color .15s;
}
input.has-btn{padding-right:42px}
input::placeholder{font-family:var(--sans);color:var(--text-3)}
input:focus{border-color:var(--focus);box-shadow:0 0 0 3px var(--ring);background:var(--surface)}
.eye{
  position:absolute;right:6px;width:30px;height:30px;border:0;border-radius:6px;
  background:transparent;color:var(--text-3);cursor:pointer;display:grid;place-items:center;
  transition:background-color .14s,color .14s;
}
.eye:hover{background:var(--surface-2);color:var(--text)}
.eye:focus-visible{outline:2px solid var(--focus);outline-offset:1px}
.hint-pill{
  display:none;align-items:center;gap:6px;margin-top:8px;padding:6px 10px;border-radius:7px;
  background:var(--primary-soft);color:var(--primary);font-size:12px;font-weight:500;
}
.hint-pill.show{display:inline-flex}
.btn{
  width:100%;height:42px;padding:0 16px;border:1px solid transparent;border-radius:var(--radius-sm);
  background:var(--accent);color:var(--accent-fg);font:500 14px/1 var(--sans);
  cursor:pointer;display:inline-flex;align-items:center;justify-content:center;gap:8px;
  text-decoration:none;transition:background-color .14s,opacity .14s,border-color .14s,transform .1s;
}
.btn:hover:not(:disabled){background:var(--accent-hover)}
.btn:active:not(:disabled){transform:translateY(.5px)}
.btn:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
.btn:disabled{opacity:.58;cursor:not-allowed}
.btn.secondary{background:var(--surface);color:var(--text);border-color:var(--border-strong)}
.btn.secondary:hover:not(:disabled){background:var(--surface-2)}
.btn-row{display:flex;gap:10px;margin-top:20px}
.alert{
  margin-top:14px;padding:10px 12px;border-radius:var(--radius-sm);
  border:1px solid var(--err-border);background:var(--err-bg);color:var(--err);
  font-size:13px;line-height:1.45;
}
.meta-box{
  margin:0 0 18px;padding:12px 14px;border-radius:10px;
  background:var(--surface-2);border:1px solid var(--border);font-size:12.5px;
}
.meta-row{display:flex;justify-content:space-between;align-items:baseline;gap:14px;padding:4px 0}
.meta-row+.meta-row{border-top:1px solid var(--border)}
.meta-k{color:var(--text-3);flex:none;font-weight:500}
.meta-v{color:var(--text);font-family:var(--mono);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pill{
  display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;
  font-size:12px;font-weight:500;background:var(--ok-bg);color:var(--ok);
}
.dot{width:6px;height:6px;border-radius:50%;background:currentColor}
.tiles{display:grid;grid-template-columns:1fr 1fr;gap:12px}
@media(max-width:560px){.tiles{grid-template-columns:1fr}.card-body{padding:20px}.card-foot{padding:12px 20px}}
a.tile{
  position:relative;display:flex;flex-direction:column;gap:12px;padding:18px;text-decoration:none;color:var(--text);
  background:var(--bg);border:1px solid var(--border);border-radius:11px;
  transition:border-color .15s,background-color .15s,transform .15s,box-shadow .15s;
}
a.tile:hover{border-color:var(--border-strong);background:var(--surface);transform:translateY(-1px);box-shadow:0 8px 20px -12px rgba(15,23,42,.18)}
a.tile:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
.tile-head{display:flex;align-items:center;justify-content:space-between;gap:10px}
.tile-ico{
  width:36px;height:36px;border-radius:9px;background:var(--surface);border:1px solid var(--border);
  display:grid;place-items:center;color:var(--text);transition:border-color .15s,color .15s,background-color .15s;
}
a.tile:hover .tile-ico{border-color:var(--primary);color:var(--primary);background:var(--primary-soft)}
.tile-arr{color:var(--text-3);font-size:15px;transition:transform .15s,color .15s}
a.tile:hover .tile-arr{color:var(--text);transform:translateX(2px)}
.tile-title{font-size:15px;font-weight:600;letter-spacing:-.015em;margin-bottom:4px}
.tile-desc{font-size:12.5px;color:var(--text-2);line-height:1.5}
.mono{font-family:var(--mono);font-variant-numeric:tabular-nums}
.spin{width:14px;height:14px;border:2px solid currentColor;border-right-color:transparent;border-radius:50%;animation:sp .6s linear infinite}
@keyframes sp{to{transform:rotate(360deg)}}
`

const brandLogoSVG = `<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="14" rx="2"/><path d="M8 20h8"/><path d="M12 18v2"/><path d="m9 10 2 2-2 2"/><path d="M13 14h3"/></svg>`

const eyeToggleScript = `
function bindEyeToggle(btnId, inputId) {
  const btn = document.getElementById(btnId);
  const inp = document.getElementById(inputId);
  if (!btn || !inp) return;
  const eyeOpen = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>';
  const eyeOff = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.88 9.88a3 3 0 1 0 4.24 4.24"/><path d="M10.73 5.08A10.43 10.43 0 0 1 12 5c7 0 10 7 10 7a13.16 13.16 0 0 1-1.67 2.68"/><path d="M6.61 6.61A13.526 13.526 0 0 0 2 12s3 7 10 7a9.74 9.74 0 0 0 5.39-1.61"/><line x1="2" x2="22" y1="2" y2="22"/></svg>';
  btn.addEventListener('click', () => {
    const show = inp.type === 'password';
    inp.type = show ? 'text' : 'password';
    btn.setAttribute('aria-pressed', show ? 'true' : 'false');
    btn.innerHTML = show ? eyeOff : eyeOpen;
    inp.focus();
  });
}
`

// RenderAuthLoginPage renders a clean, modern login page for Remote Workbench and Admin Console.
func RenderAuthLoginPage(serverName, nextPath, errorMsg string) string {
	escServer := html.EscapeString(serverName)
	escNext := html.EscapeString(nextPath)
	errBlock := ""
	if errorMsg != "" {
		errBlock = fmt.Sprintf(`<div class="alert">%s</div>`, html.EscapeString(errorMsg))
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>验证身份 · %s</title>
%s
<style>%s</style>
</head>
<body>
<div class="shell">
  <div class="brand">
    <div class="mark">%s</div>
    <div>
      <div class="brand-name">%s</div>
      <div class="brand-sub">LocalMCP 安全访问验证</div>
    </div>
  </div>
  <div class="card">
    <div class="card-body">
      <h1>连接到本机节点</h1>
      <p class="desc">请输入 Secret Key，或直接粘贴完整的 MCP 连接地址，系统将自动提取密钥并建立 30 天安全会话。</p>
      <form id="f">
        <div class="field">
          <label for="key">Secret Key</label>
          <div class="input-wrap">
            <input id="key" class="has-btn" name="key" type="password" autocomplete="current-password" placeholder="粘贴 secret-key 或完整连接地址" required autofocus />
            <button type="button" class="eye" id="toggleEye" aria-label="显示或隐藏密钥" aria-pressed="false">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
            </button>
          </div>
          <div class="hint-pill" id="urlHint">已识别连接地址，提交时自动提取密钥</div>
        </div>
        <button id="submitBtn" class="btn" type="submit">继续</button>
        <div id="err" aria-live="polite">%s</div>
      </form>
    </div>
    <div class="card-foot">
      <span>HttpOnly 签名会话保护</span>
      <a href="/">返回入口</a>
    </div>
  </div>
</div>
<script>
%s
const f = document.getElementById('f');
const keyEl = document.getElementById('key');
const errEl = document.getElementById('err');
const btn = document.getElementById('submitBtn');
const urlHint = document.getElementById('urlHint');
bindEyeToggle('toggleEye', 'key');
keyEl.addEventListener('input', () => {
  const v = keyEl.value.trim();
  urlHint.classList.toggle('show', /^https?:\/\//i.test(v) && /secret-key=/i.test(v));
});
if (location.hash && location.hash.startsWith('#k=')) {
  keyEl.value = decodeURIComponent(location.hash.slice(3));
  setTimeout(() => f.requestSubmit(), 10);
}
f.addEventListener('submit', async (e) => {
  e.preventDefault();
  errEl.innerHTML = '';
  const key = keyEl.value.trim();
  if (!key) return;
  btn.disabled = true;
  btn.innerHTML = '<span class="spin"></span><span>验证中...</span>';
  try {
    const res = await fetch('/api/ui/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ key })
    });
    const data = await res.json().catch(() => ({}));
    if (res.ok && data.ok) {
      location.replace(%q || '/remote/chat');
      return;
    }
    errEl.innerHTML = '<div class="alert">' + (data.error || '密钥无效，请检查后重试') + '</div>';
  } catch {
    errEl.innerHTML = '<div class="alert">无法连接到本地服务，请确认进程仍在运行</div>';
  }
  btn.disabled = false;
  btn.textContent = '继续';
});
</script>
</body>
</html>`, escServer, sharedThemeInitScript, sharedAuthCSS, brandLogoSVG, escServer, errBlock, eyeToggleScript, escNext)
}

// RenderOAuthAuthorizePage renders the OAuth 2.1 consent page.
func RenderOAuthAuthorizePage(serverName, clientID, redirectURI, state, codeChallenge, codeChallengeMethod, errMsg string) string {
	escServer := html.EscapeString(serverName)
	errBlock := ""
	if errMsg != "" {
		errBlock = fmt.Sprintf(`<div class="alert" style="margin:0 0 16px">%s</div>`, html.EscapeString(errMsg))
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>授权确认 · %s</title>
%s
<style>%s</style>
</head>
<body>
<div class="shell">
  <div class="brand">
    <div class="mark">%s</div>
    <div>
      <div class="brand-name">%s</div>
      <div class="brand-sub">OAuth 2.1 · PKCE 授权确认</div>
    </div>
  </div>
  <div class="card">
    <div class="card-body">
      <h1>允许客户端接入本机？</h1>
      <p class="desc">外部 MCP 客户端正在请求访问此节点的工具能力。请核对以下应用信息并输入密钥确认授权。</p>
      <div class="meta-box">
        <div class="meta-row"><span class="meta-k">客户端 ID</span><span class="meta-v" title="%s">%s</span></div>
        <div class="meta-row"><span class="meta-k">回调地址</span><span class="meta-v" title="%s">%s</span></div>
        <div class="meta-row"><span class="meta-k">校验方式</span><span class="meta-v">%s</span></div>
      </div>
      %s
      <form id="oauthForm" method="POST" action="/oauth/authorize">
        <input type="hidden" name="client_id" value="%s"/>
        <input type="hidden" name="redirect_uri" value="%s"/>
        <input type="hidden" name="state" value="%s"/>
        <input type="hidden" name="code_challenge" value="%s"/>
        <input type="hidden" name="code_challenge_method" value="%s"/>
        <div class="field">
          <label for="sk">Secret Key</label>
          <div class="input-wrap">
            <input id="sk" class="has-btn" type="password" name="secret_key" placeholder="输入本机 Secret Key" required autofocus/>
            <button type="button" class="eye" id="toggleSk" aria-label="显示或隐藏密钥" aria-pressed="false">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
            </button>
          </div>
        </div>
        <div class="field">
          <label for="pin">Control PIN <span style="font-weight:400;color:var(--text-3)">(如已启用)</span></label>
          <div class="input-wrap">
            <input id="pin" class="has-btn" type="password" name="control_pin" placeholder="可选"/>
            <button type="button" class="eye" id="togglePin" aria-label="显示或隐藏 PIN" aria-pressed="false">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
            </button>
          </div>
        </div>
        <div class="btn-row">
          <a class="btn secondary" href="/" style="flex:1">取消</a>
          <button id="oauthSubmit" class="btn" type="submit" style="flex:2">批准并连接</button>
        </div>
      </form>
    </div>
  </div>
</div>
<script>
%s
bindEyeToggle('toggleSk', 'sk');
bindEyeToggle('togglePin', 'pin');
document.getElementById('oauthForm').addEventListener('submit', () => {
  const b = document.getElementById('oauthSubmit');
  b.disabled = true;
  b.innerHTML = '<span class="spin"></span><span>正在授权...</span>';
});
</script>
</body>
</html>`,
		escServer, sharedThemeInitScript, sharedAuthCSS, brandLogoSVG, escServer,
		html.EscapeString(clientID), html.EscapeString(clientID),
		html.EscapeString(redirectURI), html.EscapeString(redirectURI),
		html.EscapeString(codeChallengeMethod),
		errBlock,
		html.EscapeString(clientID),
		html.EscapeString(redirectURI),
		html.EscapeString(state),
		html.EscapeString(codeChallenge),
		html.EscapeString(codeChallengeMethod),
		eyeToggleScript,
	)
}

// RenderPortalPage renders the root browser landing page linking to Remote Workbench & Management Console.
func RenderPortalPage(serverName, deviceID, version string) string {
	escServer := html.EscapeString(serverName)
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>%s</title>
%s
<style>%s</style>
</head>
<body>
<div class="shell wide">
  <div class="card">
    <div class="card-body">
      <div style="display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:22px;flex-wrap:wrap">
        <div class="brand" style="margin:0">
          <div class="mark">%s</div>
          <div>
            <div class="brand-name">%s</div>
            <div class="brand-sub">纯 Go 本地代理与远程工作台节点</div>
          </div>
        </div>
        <span class="pill"><span class="dot"></span>运行中</span>
      </div>
      <div class="tiles">
        <a class="tile" href="/remote/chat">
          <div class="tile-head">
            <div class="tile-ico">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
            </div>
            <span class="tile-arr" aria-hidden="true">→</span>
          </div>
          <div>
            <div class="tile-title">远程工作台</div>
            <div class="tile-desc">浏览本地会话、管理文件、调用终端并与多智能体协作。</div>
          </div>
        </a>
        <a class="tile" href="/admin">
          <div class="tile-head">
            <div class="tile-ico">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg>
            </div>
            <span class="tile-arr" aria-hidden="true">→</span>
          </div>
          <div>
            <div class="tile-title">管理控制台</div>
            <div class="tile-desc">配置 MCP 接入地址、公网隧道、权限开关、授权目录与审计日志。</div>
          </div>
        </a>
      </div>
    </div>
    <div class="card-foot">
      <span class="mono">%s</span>
      <span class="mono">v%s</span>
    </div>
  </div>
</div>
</body>
</html>`, escServer, sharedThemeInitScript, sharedAuthCSS, brandLogoSVG, escServer, html.EscapeString(deviceID), html.EscapeString(version))
}

// RenderNotFoundPage renders a clean 404 HTML page for browser requests.
func RenderNotFoundPage(serverName, reqPath string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>404 · %s</title>
%s
<style>%s</style>
</head>
<body>
<div class="shell">
  <div class="card">
    <div class="card-body">
      <div class="mono" style="font-size:12px;color:var(--text-3);margin-bottom:8px;letter-spacing:.04em">HTTP 404</div>
      <h1>找不到请求的页面</h1>
      <p class="desc">路径 <span class="mono" style="color:var(--text)">%s</span> 在当前节点上不存在。</p>
      <div class="btn-row">
        <a class="btn secondary" href="/">返回入口</a>
        <a class="btn" href="/admin">打开控制台</a>
      </div>
    </div>
  </div>
</div>
</body>
</html>`, html.EscapeString(serverName), sharedThemeInitScript, sharedAuthCSS, html.EscapeString(reqPath))
}

// IsBrowserHTMLRequest returns true if the client accepts text/html on GET/HEAD.
func IsBrowserHTMLRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/html") || strings.Contains(accept, "application/xhtml+xml")
}
