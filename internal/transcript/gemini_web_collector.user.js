// ==UserScript==
// @name         LocalMCP Gemini Web Transcript Collector
// @namespace    https://github.com/x500x/local-mcp-go
// @version      0.2.0
// @description  Silently mirrors Gemini Web conversations to local-mcp-go for reliable session recall and rollback protection without interfering with the AI.
// @author       LocalMCP Go
// @match        https://gemini.google.com/*
// @grant        GM_xmlhttpRequest
// @grant        GM_getValue
// @grant        GM_setValue
// @connect      127.0.0.1
// @connect      localhost
// @run-at       document-idle
// ==/UserScript==

(function () {
  'use strict';

  const DEFAULT_ENDPOINT = '__LOCALMCP_ENDPOINT__';
  const DEFAULT_TOKEN = '__LOCALMCP_INGEST_TOKEN__';
  const DEBOUNCE_MS = 1500;
  const URL_POLL_MS = 1000;

  function getConfig() {
    const fallbackEndpoint = DEFAULT_ENDPOINT.startsWith('http') ? DEFAULT_ENDPOINT : 'http://127.0.0.1:8787';
    const fallbackToken = DEFAULT_TOKEN.startsWith('__LOCALMCP_') ? '' : DEFAULT_TOKEN;
    let endpoint = fallbackEndpoint;
    let token = fallbackToken;
    try {
      if (typeof GM_getValue === 'function') {
        endpoint = GM_getValue('localmcp_endpoint', fallbackEndpoint) || fallbackEndpoint;
        token = GM_getValue('localmcp_ingest_token', fallbackToken) || fallbackToken;
      }
    } catch (_) {}
    return {
      endpoint: String(endpoint).replace(/\/+$/, ''),
      token: String(token).trim(),
    };
  }

  function saveConfig(endpoint, token) {
    try {
      if (typeof GM_setValue === 'function') {
        GM_setValue('localmcp_endpoint', String(endpoint || '').replace(/\/+$/, ''));
        GM_setValue('localmcp_ingest_token', String(token || '').trim());
      }
    } catch (_) {}
  }

  function extractSourceChatID(pathname) {
    const clean = String(pathname || location.pathname || '').replace(/\/+$/, '');
    // Matches /app/<cid>, /u/0/app/<cid>, /gem/<gemId>/<cid>, /u/1/gem/<gemId>/<cid>
    let m = clean.match(/\/app\/([a-zA-Z0-9_-]{6,})$/);
    if (m) return 'web:' + m[1];
    m = clean.match(/\/gem\/[^/]+\/([a-zA-Z0-9_-]{6,})$/);
    if (m) return 'web:' + m[1];
    return '';
  }

  function escHtml(s) {
    return String(s ?? '').replace(/[&<>"']/g, (c) => ({
      '&': '&amp;',
      '<': '&lt;',
      '>': '&gt;',
      '"': '&quot;',
      "'": '&#39;',
    }[c]));
  }

  function scrubText(raw) {
    if (!raw) return '';
    return String(raw)
      .replace(/data:([a-zA-Z0-9.+-]+\/[a-zA-Z0-9.+-]+);base64,[A-Za-z0-9+/=\s]{256,}/g, (_, mime) => `[inline-blob:${mime}]`)
      .replace(/\u200B/g, '')
      .replace(/\r\n/g, '\n')
      .trim();
  }

  function cleanUserText(raw) {
    return scrubText(raw).replace(/^(?:You said|你说|你說)\s*\n+/i, '').trim();
  }

  function cleanModelText(raw) {
    return scrubText(raw)
      .replace(/^(?:Gemini said|Gemini 说|Gemini 說|Show thinking|Hide thinking|显示思路|隐藏思路|顯示思路|隱藏思路)\s*\n+/i, '')
      .trim();
  }

  async function hashText(role, text) {
    const input = role + '\u0000' + text;
    try {
      if (crypto && crypto.subtle) {
        const buf = new TextEncoder().encode(input);
        const digest = await crypto.subtle.digest('SHA-256', buf);
        const arr = Array.from(new Uint8Array(digest));
        return 'sha256:' + arr.map((b) => b.toString(16).padStart(2, '0')).join('');
      }
    } catch (_) {}
    let h = 2166136261;
    for (let i = 0; i < input.length; i++) {
      h ^= input.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return 'fnv1a:' + (h >>> 0).toString(16);
  }

  function isStreamingActive() {
    const stopSelectors = [
      'button[aria-label*="Stop generating" i]',
      'button[aria-label*="Stop response" i]',
      'button[aria-label*="停止回答"]',
      'button[aria-label*="停止生成"]',
      'mat-icon[fonticon="stop"]',
      '.stop-icon',
      'model-response [aria-busy="true"]',
    ];
    for (const sel of stopSelectors) {
      const el = document.querySelector(sel);
      if (el && el.offsetParent !== null) {
        return true;
      }
    }
    return false;
  }

  function extractUserText(el) {
    if (!el) return '';
    const candidates = [
      '.query-text',
      '.query-text-line',
      '.user-query-bubble-with-background',
      '[data-test-id="user-query"]',
    ];
    for (const sel of candidates) {
      const nodes = el.querySelectorAll(sel);
      if (nodes.length > 0) {
        const joined = Array.from(nodes)
          .map((n) => cleanUserText(n.innerText || n.textContent || ''))
          .filter(Boolean)
          .join('\n');
        if (joined) return joined;
      }
    }
    return cleanUserText(el.innerText || el.textContent || '');
  }

  function extractModelText(el) {
    if (!el) return '';
    const ignoreAncestors = 'model-thoughts, .thoughts-container, [data-test-id="thoughts-content"], message-actions, .response-footer';
    const candidates = [
      'message-content .markdown',
      'message-content',
      '.model-response-text .markdown',
      '.model-response-text',
      '.response-content .markdown',
    ];
    for (const sel of candidates) {
      const nodes = el.querySelectorAll(sel);
      if (nodes.length > 0) {
        const joined = Array.from(nodes)
          .filter((n) => !n.closest(ignoreAncestors))
          .map((n) => cleanModelText(n.innerText || n.textContent || ''))
          .filter(Boolean)
          .join('\n\n');
        if (joined) return joined;
      }
    }
    return cleanModelText(el.innerText || el.textContent || '');
  }

  function extractAttachments(el) {
    if (!el) return [];
    const out = [];
    const imgs = el.querySelectorAll('img');
    let imgCount = 0;
    for (const img of imgs) {
      const w = img.naturalWidth || img.width || 0;
      const h = img.naturalHeight || img.height || 0;
      if (w >= 48 || h >= 48) imgCount++;
    }
    if (imgCount > 0) out.push({ kind: 'image', count: imgCount });
    const canvasNodes = el.querySelectorAll('immersive-entry-chip, [data-test-id*="immersive"], iframe');
    if (canvasNodes.length > 0) out.push({ kind: 'canvas', count: canvasNodes.length });
    return out;
  }

  function collectDOMTurns() {
    const turns = [];
    const containers = document.querySelectorAll('div.conversation-container');
    if (containers.length > 0) {
      let idx = 0;
      for (const c of containers) {
        idx++;
        const uEl = c.querySelector('user-query');
        const mEl = c.querySelector('model-response');
        if (uEl) {
          const text = extractUserText(uEl);
          const atts = extractAttachments(uEl);
          if (text || atts.length > 0) {
            turns.push({ turn_index: idx, role: 'user', text, attachments: atts, status: 'completed' });
          }
        }
        if (mEl) {
          const text = extractModelText(mEl);
          const atts = extractAttachments(mEl);
          if (text || atts.length > 0) {
            turns.push({ turn_index: idx, role: 'assistant', text, attachments: atts, status: 'completed' });
          }
        }
      }
      return { turns, totalTurns: idx };
    }

    // Fallback: pair top-level user-query and model-response nodes in DOM order
    const nodes = document.querySelectorAll('user-query, model-response');
    let idx = 0;
    for (const n of nodes) {
      const tag = n.tagName.toLowerCase();
      if (tag === 'user-query') {
        idx++;
        const text = extractUserText(n);
        const atts = extractAttachments(n);
        if (text || atts.length > 0) {
          turns.push({ turn_index: idx, role: 'user', text, attachments: atts, status: 'completed' });
        }
      } else if (tag === 'model-response') {
        if (idx === 0) idx = 1;
        const text = extractModelText(n);
        const atts = extractAttachments(n);
        if (text || atts.length > 0) {
          turns.push({ turn_index: idx, role: 'assistant', text, attachments: atts, status: 'completed' });
        }
      }
    }
    return { turns, totalTurns: idx };
  }

  function extractChatTitle() {
    const activeNav = document.querySelector('.conversation.selected, [aria-current="page"]');
    if (activeNav && activeNav.innerText && activeNav.innerText.trim()) {
      return activeNav.innerText.trim().split('\n')[0].slice(0, 120);
    }
    return String(document.title || '').replace(/\s*[-–—|]\s*Google Gemini\s*$/i, '').trim().slice(0, 120);
  }

  function httpJSON(method, url, token, bodyObj) {
    return new Promise((resolve, reject) => {
      const headers = { 'Content-Type': 'application/json' };
      if (token) headers['X-LocalMCP-Ingest-Token'] = token;
      const payload = bodyObj ? JSON.stringify(bodyObj) : undefined;

      if (typeof GM_xmlhttpRequest === 'function') {
        GM_xmlhttpRequest({
          method,
          url,
          headers,
          data: payload,
          timeout: 8000,
          onload: (res) => {
            try {
              const parsed = JSON.parse(res.responseText || '{}');
              if (res.status >= 200 && res.status < 300) resolve(parsed);
              else reject(new Error(parsed.error || `HTTP ${res.status}`));
            } catch (e) {
              reject(new Error(`HTTP ${res.status}: invalid JSON`));
            }
          },
          onerror: () => reject(new Error('Network error (is localmcp running?)')),
          ontimeout: () => reject(new Error('Request timed out')),
        });
        return;
      }

      fetch(url, { method, headers, body: payload })
        .then(async (r) => {
          const data = await r.json().catch(() => ({}));
          if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`);
          return data;
        })
        .then(resolve)
        .catch(reject);
    });
  }

  // --- Runtime state & subtle floating pill UI ---
  const state = {
    sourceChatID: '',
    logicalSessionID: '',
    rev: 0,
    turnCount: 0,
    sentHashes: new Map(), // key: sourceChatID|turn_index|role -> hash
    syncTimer: null,
    inFlight: false,
    lastStatus: 'idle', // idle | syncing | ok | error
    lastError: '',
    lastSyncedAt: '',
  };

  let pillEl = null;
  let panelEl = null;

  function renderPill() {
    if (!pillEl) return;
    const dotColor =
      state.lastStatus === 'ok'
        ? '#22c55e'
        : state.lastStatus === 'syncing'
        ? '#f59e0b'
        : state.lastStatus === 'error'
        ? '#ef4444'
        : '#94a3b8';
    const label = state.logicalSessionID
      ? `LMCP r${state.rev} · ${state.turnCount}m`
      : state.lastStatus === 'error'
      ? 'LMCP offline'
      : 'LMCP';
    pillEl.innerHTML = `<span style="display:inline-block;width:7px;height:7px;border-radius:50%;background:${dotColor};margin-right:6px;"></span><span>${label}</span>`;
    pillEl.title = state.lastError || (state.logicalSessionID ? `Session: ${state.logicalSessionID} (rev ${state.rev})` : 'LocalMCP Transcript Collector');
  }

  async function syncNow(forceAll) {
    const cid = extractSourceChatID(location.pathname);
    if (!cid) return;
    if (cid !== state.sourceChatID) {
      state.sourceChatID = cid;
      state.logicalSessionID = '';
      state.rev = 0;
      state.turnCount = 0;
    }
    if (!forceAll && isStreamingActive()) {
      scheduleSync();
      return;
    }
    if (state.inFlight) return;
    const cfg = getConfig();
    if (!cfg.token) {
      state.lastStatus = 'error';
      state.lastError = 'Missing ingest token (click LMCP pill to configure)';
      renderPill();
      return;
    }

    const { turns, totalTurns } = collectDOMTurns();
    if (turns.length === 0) return;

    const delta = [];
    for (const t of turns) {
      const h = await hashText(t.role, t.text);
      const key = `${cid}|${t.turn_index}|${t.role}`;
      if (forceAll || state.sentHashes.get(key) !== h) {
        delta.push({ ...t, content_hash: h });
      }
    }
    if (delta.length === 0) return;

    state.inFlight = true;
    state.lastStatus = 'syncing';
    state.lastError = '';
    renderPill();

    try {
      const resp = await httpJSON('POST', `${cfg.endpoint}/api/transcript/sync`, cfg.token, {
        source: 'gemini_web',
        source_chat_id: cid,
        title: extractChatTitle(),
        captured_at: new Date().toISOString(),
        total_turns_in_dom: totalTurns,
        turns: delta,
      });
      for (const d of delta) {
        state.sentHashes.set(`${cid}|${d.turn_index}|${d.role}`, d.content_hash);
      }
      state.logicalSessionID = resp.logical_session_id || state.logicalSessionID;
      state.rev = resp.rev ?? state.rev;
      state.turnCount = resp.turn_count ?? state.turnCount;
      state.lastStatus = 'ok';
      state.lastError = '';
      state.lastSyncedAt = new Date().toLocaleTimeString([], { hour12: false });
    } catch (err) {
      state.lastStatus = 'error';
      state.lastError = String(err && err.message ? err.message : err);
    } finally {
      state.inFlight = false;
      renderPill();
    }
  }

  function scheduleSync() {
    if (state.syncTimer) clearTimeout(state.syncTimer);
    state.syncTimer = setTimeout(() => {
      state.syncTimer = null;
      syncNow(false);
    }, DEBOUNCE_MS);
  }

  function mountUI() {
    if (pillEl) return;
    pillEl = document.createElement('button');
    pillEl.type = 'button';
    pillEl.style.cssText = [
      'position:fixed', 'right:16px', 'bottom:16px', 'z-index:99999',
      'background:rgba(20,22,26,0.88)', 'color:#e5e7eb', 'border:1px solid rgba(255,255,255,0.14)',
      'border-radius:999px', 'padding:5px 11px', 'font:12px/1.2 -apple-system,BlinkMacSystemFont,sans-serif',
      'cursor:pointer', 'backdrop-filter:blur(8px)', 'box-shadow:0 4px 14px rgba(0,0,0,0.28)',
      'display:flex', 'align-items:center',
    ].join(';');
    pillEl.addEventListener('click', togglePanel);
    document.body.appendChild(pillEl);
    renderPill();
  }

  async function togglePanel() {
    if (panelEl) {
      panelEl.remove();
      panelEl = null;
      return;
    }
    const cfg = getConfig();
    const cid = extractSourceChatID(location.pathname);
    panelEl = document.createElement('div');
    panelEl.style.cssText = [
      'position:fixed', 'right:16px', 'bottom:52px', 'z-index:99999', 'width:320px',
      'background:#15181e', 'color:#e5e7eb', 'border:1px solid rgba(255,255,255,0.16)',
      'border-radius:12px', 'padding:12px', 'font:12px/1.45 -apple-system,BlinkMacSystemFont,sans-serif',
      'box-shadow:0 12px 32px rgba(0,0,0,0.45)',
    ].join(';');

    panelEl.innerHTML = `
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;">
        <strong>LocalMCP Transcript</strong>
        <button id="lmcp-close" style="background:none;border:none;color:#9ca3af;cursor:pointer;font-size:14px;">✕</button>
      </div>
      <div style="font-size:11px;color:#9ca3af;margin-bottom:8px;word-break:break-all;">
        Chat: <code>${escHtml(cid || '(none)')}</code><br/>
        Session: <code>${escHtml(state.logicalSessionID || '(not synced)')}</code> · rev <b>${escHtml(state.rev)}</b>
        ${state.lastSyncedAt ? ` · synced ${escHtml(state.lastSyncedAt)}` : ''}
        ${state.lastError ? `<div style="color:#f87171;margin-top:4px;">${escHtml(state.lastError)}</div>` : ''}
      </div>
      <div style="display:flex;gap:6px;margin-bottom:10px;">
        <button id="lmcp-sync" style="flex:1;padding:5px 8px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#f3f4f6;cursor:pointer;">Sync</button>
        <button id="lmcp-copy-id" style="padding:5px 8px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#f3f4f6;cursor:pointer;">Copy ID</button>
        <button id="lmcp-copy" style="flex:1.2;padding:5px 8px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#f3f4f6;cursor:pointer;">Resume Prompt</button>
      </div>
      <div style="margin-bottom:8px;">
        <div style="font-size:11px;color:#9ca3af;margin-bottom:3px;">Bind this chat to existing session:</div>
        <div style="display:flex;gap:6px;">
          <select id="lmcp-bind-select" style="flex:1;background:#0f1115;color:#e5e7eb;border:1px solid #374151;border-radius:6px;padding:4px 6px;font-size:11px;">
            <option value="">Loading sessions...</option>
          </select>
          <button id="lmcp-bind-btn" style="padding:4px 8px;border-radius:6px;border:1px solid #374151;background:#2563eb;color:#fff;cursor:pointer;">Bind</button>
        </div>
      </div>
      <details style="margin-top:6px;">
        <summary style="cursor:pointer;color:#9ca3af;font-size:11px;">Connection Settings</summary>
        <div style="margin-top:6px;display:flex;flex-direction:column;gap:5px;">
          <input id="lmcp-ep" value="${escHtml(cfg.endpoint)}" placeholder="http://127.0.0.1:8787" style="background:#0f1115;color:#e5e7eb;border:1px solid #374151;border-radius:6px;padding:4px 6px;font-size:11px;" />
          <input id="lmcp-tok" type="password" value="${escHtml(cfg.token)}" placeholder="X-LocalMCP-Ingest-Token" style="background:#0f1115;color:#e5e7eb;border:1px solid #374151;border-radius:6px;padding:4px 6px;font-size:11px;" />
          <button id="lmcp-save" style="padding:4px 8px;border-radius:6px;border:none;background:#10b981;color:#052e16;font-weight:600;cursor:pointer;">Save &amp; Sync</button>
        </div>
      </details>
    `;
    document.body.appendChild(panelEl);

    panelEl.querySelector('#lmcp-close').onclick = togglePanel;
    panelEl.querySelector('#lmcp-sync').onclick = () => syncNow(true);
    panelEl.querySelector('#lmcp-copy-id').onclick = () => {
      const sid = state.logicalSessionID || cid;
      if (!sid) return;
      navigator.clipboard?.writeText(sid);
      const btn = panelEl.querySelector('#lmcp-copy-id');
      btn.textContent = 'Copied!';
      setTimeout(() => {
        if (panelEl) btn.textContent = 'Copy ID';
      }, 1200);
    };
    panelEl.querySelector('#lmcp-copy').onclick = () => {
      const sid = state.logicalSessionID || cid;
      const snippet = `请先调用 LocalMCP 的 session_resume(session_id="${sid}") 加载最新上下文与规则后再继续。`;
      navigator.clipboard?.writeText(snippet);
      const btn = panelEl.querySelector('#lmcp-copy');
      btn.textContent = 'Copied!';
      setTimeout(() => {
        if (panelEl) btn.textContent = 'Resume Prompt';
      }, 1200);
    };
    panelEl.querySelector('#lmcp-save').onclick = () => {
      const ep = panelEl.querySelector('#lmcp-ep').value.trim();
      const tok = panelEl.querySelector('#lmcp-tok').value.trim();
      saveConfig(ep, tok);
      syncNow(true);
    };

    const sel = panelEl.querySelector('#lmcp-bind-select');
    if (cfg.token) {
      try {
        const list = await httpJSON('GET', `${cfg.endpoint}/api/transcript/sessions?limit=25`, cfg.token);
        const sessions = Array.isArray(list.sessions) ? list.sessions : [];
        sel.innerHTML = '<option value="">-- select session --</option>' +
          sessions.map((s) => `<option value="${escHtml(s.id)}">${escHtml(s.title || s.id)} (r${escHtml(s.rev)}, ${escHtml(s.turn_count)}m)</option>`).join('');
      } catch (e) {
        sel.innerHTML = `<option value="">Failed: ${escHtml(e.message)}</option>`;
      }
    } else {
      sel.innerHTML = '<option value="">Set ingest token first</option>';
    }

    panelEl.querySelector('#lmcp-bind-btn').onclick = async () => {
      const targetID = sel.value;
      if (!targetID || !cid) return;
      const latestCfg = getConfig();
      try {
        const res = await httpJSON('POST', `${latestCfg.endpoint}/api/transcript/bind`, latestCfg.token, {
          source_chat_id: cid,
          logical_session_id: targetID,
        });
        state.logicalSessionID = res.logical_session_id;
        state.rev = res.rev;
        state.sentHashes.clear();
        await syncNow(true);
        togglePanel();
      } catch (e) {
        state.lastStatus = 'error';
        state.lastError = String(e.message || e);
        renderPill();
      }
    };
  }

  // Observe DOM updates and SPA navigation
  const observer = new MutationObserver(() => {
    if (extractSourceChatID(location.pathname)) {
      scheduleSync();
    }
  });
  observer.observe(document.documentElement, { childList: true, subtree: true, characterData: true });

  let lastPath = location.pathname;
  setInterval(() => {
    if (location.pathname !== lastPath) {
      lastPath = location.pathname;
      scheduleSync();
    }
  }, URL_POLL_MS);

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') {
      syncNow(false);
    }
  });

  mountUI();
  scheduleSync();
})();
