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

const sharedAuthCSS = `
:root{
  color-scheme:light dark;
  --bg:#fafafa;--surface:#ffffff;--surface-2:#f4f4f5;
  --border:rgba(9,9,11,.10);--border-strong:rgba(9,9,11,.18);
  --text:#09090b;--text-2:#52525b;--text-3:#71717a;
  --accent:#18181b;--accent-hover:#27272a;--accent-fg:#fafafa;
  --ring:rgba(37,99,235,.22);--focus:#2563eb;
  --ok:#16a34a;--ok-bg:rgba(22,163,74,.10);
  --err:#dc2626;--err-bg:rgba(220,38,38,.08);--err-border:rgba(220,38,38,.22);
  --shadow:0 1px 2px rgba(9,9,11,.04),0 8px 24px -8px rgba(9,9,11,.08);
  --radius:12px;--radius-sm:8px;
}
@media(prefers-color-scheme:dark){
  :root{
    --bg:#09090b;--surface:#111113;--surface-2:#18181b;
    --border:rgba(255,255,255,.09);--border-strong:rgba(255,255,255,.16);
    --text:#fafafa;--text-2:#a1a1aa;--text-3:#71717a;
    --accent:#fafafa;--accent-hover:#e4e4e7;--accent-fg:#09090b;
    --ring:rgba(96,165,250,.25);--focus:#60a5fa;
    --ok:#22c55e;--ok-bg:rgba(34,197,94,.14);
    --err:#f87171;--err-bg:rgba(248,113,113,.12);--err-border:rgba(248,113,113,.26);
    --shadow:0 1px 2px rgba(0,0,0,.35),0 14px 36px -12px rgba(0,0,0,.55);
  }
}
*{box-sizing:border-box}
html,body{height:100%}
body{
  margin:0;background:var(--bg);color:var(--text);
  font:14px/1.55 "Inter","Segoe UI Variable","PingFang SC",-apple-system,BlinkMacSystemFont,sans-serif;
  -webkit-font-smoothing:antialiased;text-rendering:optimizeLegibility;
  display:flex;align-items:center;justify-content:center;padding:24px;
}
.shell{width:min(420px,100%)}
.shell.wide{width:min(600px,100%)}
.brand{display:flex;align-items:center;gap:10px;margin-bottom:20px}
.mark{
  width:32px;height:32px;border-radius:8px;background:var(--accent);color:var(--accent-fg);
  display:grid;place-items:center;flex:none;
}
.brand-name{font-size:15px;font-weight:600;letter-spacing:-.015em}
.brand-sub{font-size:12px;color:var(--text-3)}
.card{
  background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);
  box-shadow:var(--shadow);overflow:hidden;
}
.card-body{padding:24px}
.card-foot{
  padding:12px 24px;background:var(--surface-2);border-top:1px solid var(--border);
  display:flex;align-items:center;justify-content:space-between;gap:12px;
  font-size:12px;color:var(--text-3);
}
h1{margin:0 0 6px;font-size:19px;font-weight:600;letter-spacing:-.02em;line-height:1.3}
.desc{margin:0 0 20px;font-size:13.5px;color:var(--text-2);line-height:1.5}
.field{margin-bottom:14px}
label{display:block;font-size:13px;font-weight:500;color:var(--text);margin-bottom:6px}
.input-wrap{position:relative;display:flex;align-items:center}
input{
  width:100%;height:40px;padding:0 12px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);
  background:var(--bg);color:var(--text);font:13.5px "JetBrains Mono","Cascadia Code",ui-monospace,SFMono-Regular,monospace;
  outline:none;transition:border-color .15s,box-shadow .15s;
}
input.has-btn{padding-right:40px}
input::placeholder{font-family:inherit;color:var(--text-3);font-family:"Inter","Segoe UI Variable","PingFang SC",system-ui,sans-serif}
input:focus{border-color:var(--focus);box-shadow:0 0 0 3px var(--ring)}
.eye{
  position:absolute;right:6px;width:30px;height:30px;border:0;border-radius:6px;
  background:transparent;color:var(--text-3);cursor:pointer;display:grid;place-items:center;
}
.eye:hover{background:var(--surface-2);color:var(--text)}
.btn{
  width:100%;height:40px;padding:0 16px;border:1px solid transparent;border-radius:var(--radius-sm);
  background:var(--accent);color:var(--accent-fg);font:500 14px/1 inherit;
  cursor:pointer;display:inline-flex;align-items:center;justify-content:center;gap:8px;
  text-decoration:none;transition:background .15s,opacity .15s,border-color .15s;
}
.btn:hover{background:var(--accent-hover)}
.btn:disabled{opacity:.6;cursor:not-allowed}
.btn.secondary{background:transparent;color:var(--text);border-color:var(--border-strong)}
.btn.secondary:hover{background:var(--surface-2)}
.btn-row{display:flex;gap:10px;margin-top:18px}
.alert{
  margin-top:14px;padding:10px 12px;border-radius:var(--radius-sm);
  border:1px solid var(--err-border);background:var(--err-bg);color:var(--err);
  font-size:13px;line-height:1.45;
}
.meta-box{
  margin:0 0 18px;padding:12px 14px;border-radius:var(--radius-sm);
  background:var(--surface-2);border:1px solid var(--border);font-size:12.5px;
}
.meta-row{display:flex;justify-content:space-between;gap:12px;padding:3px 0}
.meta-k{color:var(--text-3);flex:none}
.meta-v{color:var(--text);font-family:"JetBrains Mono","Cascadia Code",ui-monospace,monospace;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pill{
  display:inline-flex;align-items:center;gap:6px;padding:3px 9px;border-radius:999px;
  font-size:12px;font-weight:500;background:var(--ok-bg);color:var(--ok);
}
.dot{width:6px;height:6px;border-radius:50%;background:currentColor}
.tiles{display:grid;grid-template-columns:1fr 1fr;gap:12px}
@media(max-width:540px){.tiles{grid-template-columns:1fr}}
a.tile{
  display:flex;flex-direction:column;gap:10px;padding:18px;text-decoration:none;color:var(--text);
  background:var(--surface);border:1px solid var(--border);border-radius:10px;
  transition:border-color .15s,background .15s,transform .15s;
}
a.tile:hover{border-color:var(--border-strong);background:var(--surface-2);transform:translateY(-1px)}
.tile-ico{
  width:34px;height:34px;border-radius:8px;background:var(--surface-2);border:1px solid var(--border);
  display:grid;place-items:center;color:var(--text);
}
.tile-title{font-size:15px;font-weight:600;letter-spacing:-.01em}
.tile-desc{font-size:12.5px;color:var(--text-2);line-height:1.45}
.mono{font-family:"JetBrains Mono","Cascadia Code",ui-monospace,monospace}
.spin{width:14px;height:14px;border:2px solid currentColor;border-right-color:transparent;border-radius:50%;animation:sp .6s linear infinite}
@keyframes sp{to{transform:rotate(360deg)}}
`

const brandLogoSVG = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="14" rx="2"/><path d="M8 20h8"/><path d="M12 18v2"/><path d="m9 10 2 2-2 2"/><path d="M13 14h3"/></svg>`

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
            <button type="button" class="eye" id="toggleEye" aria-label="显示或隐藏密钥">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
            </button>
          </div>
        </div>
        <button id="submitBtn" class="btn" type="submit">继续</button>
        <div id="err">%s</div>
      </form>
    </div>
    <div class="card-foot">
      <span>HttpOnly 签名会话保护</span>
      <a href="/" style="color:var(--text-2);text-decoration:none">返回入口</a>
    </div>
  </div>
</div>
<script>
const f = document.getElementById('f');
const keyEl = document.getElementById('key');
const errEl = document.getElementById('err');
const btn = document.getElementById('submitBtn');
document.getElementById('toggleEye').addEventListener('click', () => {
  keyEl.type = keyEl.type === 'password' ? 'text' : 'password';
  keyEl.focus();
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
</html>`, escServer, sharedAuthCSS, brandLogoSVG, escServer, errBlock, escNext)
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
        <div class="meta-row"><span class="meta-k">客户端 ID</span><span class="meta-v">%s</span></div>
        <div class="meta-row"><span class="meta-k">回调地址</span><span class="meta-v">%s</span></div>
        <div class="meta-row"><span class="meta-k">校验方式</span><span class="meta-v">%s</span></div>
      </div>
      %s
      <form method="POST" action="/oauth/authorize">
        <input type="hidden" name="client_id" value="%s"/>
        <input type="hidden" name="redirect_uri" value="%s"/>
        <input type="hidden" name="state" value="%s"/>
        <input type="hidden" name="code_challenge" value="%s"/>
        <input type="hidden" name="code_challenge_method" value="%s"/>
        <div class="field">
          <label for="sk">Secret Key</label>
          <input id="sk" type="password" name="secret_key" placeholder="输入本机 Secret Key" required autofocus/>
        </div>
        <div class="field">
          <label for="pin">Control PIN <span style="font-weight:400;color:var(--text-3)">(如已启用)</span></label>
          <input id="pin" type="password" name="control_pin" placeholder="可选"/>
        </div>
        <div class="btn-row">
          <a class="btn secondary" href="/" style="flex:1">取消</a>
          <button class="btn" type="submit" style="flex:2">批准并连接</button>
        </div>
      </form>
    </div>
  </div>
</div>
</body>
</html>`,
		escServer, sharedAuthCSS, brandLogoSVG, escServer,
		html.EscapeString(clientID),
		html.EscapeString(redirectURI),
		html.EscapeString(codeChallengeMethod),
		errBlock,
		html.EscapeString(clientID),
		html.EscapeString(redirectURI),
		html.EscapeString(state),
		html.EscapeString(codeChallenge),
		html.EscapeString(codeChallengeMethod),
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
<style>%s</style>
</head>
<body>
<div class="shell wide">
  <div class="card">
    <div class="card-body">
      <div style="display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:20px;flex-wrap:wrap">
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
          <div class="tile-ico">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
          </div>
          <div>
            <div class="tile-title">远程工作台</div>
            <div class="tile-desc">浏览本地会话、管理文件、调用终端并与多智能体协作。</div>
          </div>
        </a>
        <a class="tile" href="/admin">
          <div class="tile-ico">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg>
          </div>
          <div>
            <div class="tile-title">管理控制台</div>
            <div class="tile-desc">配置 MCP 接入地址、权限开关、授权目录与审计日志。</div>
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
</html>`, escServer, sharedAuthCSS, brandLogoSVG, escServer, html.EscapeString(deviceID), html.EscapeString(version))
}

// RenderNotFoundPage renders a clean 404 HTML page for browser requests.
func RenderNotFoundPage(serverName, reqPath string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>404 · %s</title>
<style>%s</style>
</head>
<body>
<div class="shell">
  <div class="card">
    <div class="card-body">
      <div class="mono" style="font-size:12px;color:var(--text-3);margin-bottom:8px">HTTP 404</div>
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
</html>`, html.EscapeString(serverName), sharedAuthCSS, html.EscapeString(reqPath))
}

// IsBrowserHTMLRequest returns true if the client accepts text/html on GET/HEAD.
func IsBrowserHTMLRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/html") || strings.Contains(accept, "application/xhtml+xml")
}
