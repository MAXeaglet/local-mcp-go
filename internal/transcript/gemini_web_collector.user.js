// ==UserScript==
// @name         LocalMCP Gemini Web Transcript Collector
// @namespace    https://github.com/x500x/local-mcp-go
// @version      0.3.0
// @description  Silently mirrors Gemini Web conversations to local-mcp-go for reliable session recall, rollback protection, and optional per-tab Sentry Mode cross-device sync.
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
  const PAGE_BOOT_TS = Date.now();
  const SENTRY_STEP_DELAY_MS = 8000;
  const SENTRY_USER_IDLE_MS = 15000;
  const SENTRY_KEY_ENABLED = 'lmcp_sentry_tab_enabled_v1';
  const SENTRY_KEY_STATE = 'lmcp_sentry_tab_state_v1';

  function clampInt(val, min, max, fallback) {
    const n = parseInt(String(val ?? ''), 10);
    if (isNaN(n)) return fallback;
    return Math.max(min, Math.min(max, n));
  }

  function getConfig() {
    const fallbackEndpoint = DEFAULT_ENDPOINT.startsWith('http') ? DEFAULT_ENDPOINT : 'http://127.0.0.1:8787';
    const fallbackToken = DEFAULT_TOKEN.startsWith('__LOCALMCP_') ? '' : DEFAULT_TOKEN;
    let endpoint = fallbackEndpoint;
    let token = fallbackToken;
    let sentryScope = 'top_n';
    let sentryIntervalSec = 60;
    let sentryTopN = 5;
    try {
      if (typeof GM_getValue === 'function') {
        endpoint = GM_getValue('localmcp_endpoint', fallbackEndpoint) || fallbackEndpoint;
        token = GM_getValue('localmcp_ingest_token', fallbackToken) || fallbackToken;
        sentryScope = GM_getValue('localmcp_sentry_scope', 'top_n') || 'top_n';
        sentryIntervalSec = clampInt(GM_getValue('localmcp_sentry_interval', 60), 30, 600, 60);
        sentryTopN = clampInt(GM_getValue('localmcp_sentry_top_n', 5), 1, 15, 5);
      }
    } catch (_) {}
    if (sentryScope !== 'current' && sentryScope !== 'top_n') sentryScope = 'top_n';
    return {
      endpoint: String(endpoint).replace(/\/+$/, ''),
      token: String(token).trim(),
      sentryScope,
      sentryIntervalSec,
      sentryTopN,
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

  function saveSentrySettings(scope, intervalSec, topN) {
    try {
      if (typeof GM_setValue === 'function') {
        GM_setValue('localmcp_sentry_scope', scope === 'current' ? 'current' : 'top_n');
        GM_setValue('localmcp_sentry_interval', clampInt(intervalSec, 30, 600, 60));
        GM_setValue('localmcp_sentry_top_n', clampInt(topN, 1, 15, 5));
      }
    } catch (_) {}
  }

  // Per-tab Sentry state lives strictly in sessionStorage so it NEVER hijacks other open Gemini tabs.
  function isSentryEnabled() {
    try {
      return sessionStorage.getItem(SENTRY_KEY_ENABLED) === '1';
    } catch (_) {
      return false;
    }
  }

  function setSentryEnabled(on) {
    try {
      if (on) sessionStorage.setItem(SENTRY_KEY_ENABLED, '1');
      else {
        sessionStorage.removeItem(SENTRY_KEY_ENABLED);
        sessionStorage.removeItem(SENTRY_KEY_STATE);
      }
    } catch (_) {}
  }

  function loadSentryState() {
    const def = {
      phase: 'idle', // idle | sweeping
      queue: [],
      cursor: 0,
      lastSweepAt: '',
      nextSweepAt: 0,
      lastSweepChats: 0,
      lastSweepAccepted: 0,
      pauseReason: '',
    };
    try {
      const raw = sessionStorage.getItem(SENTRY_KEY_STATE);
      if (!raw) return def;
      const parsed = JSON.parse(raw);
      return Object.assign(def, parsed || {});
    } catch (_) {
      return def;
    }
  }

  function saveSentryState(st) {
    try {
      sessionStorage.setItem(SENTRY_KEY_STATE, JSON.stringify(st));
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

  function hasUnsentDraft() {
    const selectors = [
      'rich-textarea .ql-editor',
      'div[contenteditable="true"][role="textbox"]',
      'textarea.text-input-field',
      'textarea[aria-label*="prompt" i]',
    ];
    for (const sel of selectors) {
      const el = document.querySelector(sel);
      if (!el) continue;
      const val = (typeof el.value === 'string' ? el.value : (el.innerText || el.textContent || '')).replace(/\u200B/g, '').trim();
      if (val.length > 0) return true;
    }
    return false;
  }

  function isStableDomID(raw) {
    const id = String(raw || '').trim();
    if (id.length < 4 || id.length > 100) return false;
    if (/^(?:cdk|mat|ng|mdc)-/i.test(id)) return false;
    if (/^\d+$/.test(id)) return false;
    return true;
  }

  function extractStableTurnKey(container, msgEl, role) {
    const candidates = [
      container && container.id,
      container && container.getAttribute && container.getAttribute('data-turn-id'),
      container && container.getAttribute && container.getAttribute('data-message-id'),
      msgEl && msgEl.id,
      msgEl && msgEl.getAttribute && msgEl.getAttribute('data-turn-id'),
      msgEl && msgEl.getAttribute && msgEl.getAttribute('data-message-id'),
    ];
    for (const c of candidates) {
      if (isStableDomID(c)) {
        return 'dom:' + String(c).trim() + ':' + role;
      }
    }
    return '';
  }

  function isDOMLikelyPartial(turnCount) {
    if (isSentryEnabled()) return true;
    const scroller = document.querySelector('infinite-scroller, .chat-history-scroll-container, [data-test-id="chat-history-container"]');
    if (scroller && scroller.scrollTop > 120) return true;
    if (document.querySelector('infinite-scroller mat-progress-spinner, [data-test-id="load-more"]')) return true;
    if (Date.now() - PAGE_BOOT_TS < 15000 && turnCount >= 4) return true;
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
            const turnKey = extractStableTurnKey(c, uEl, 'user');
            turns.push({ turn_index: idx, turn_key: turnKey, role: 'user', text, attachments: atts, status: 'completed' });
          }
        }
        if (mEl) {
          const text = extractModelText(mEl);
          const atts = extractAttachments(mEl);
          if (text || atts.length > 0) {
            const turnKey = extractStableTurnKey(c, mEl, 'assistant');
            turns.push({ turn_index: idx, turn_key: turnKey, role: 'assistant', text, attachments: atts, status: 'completed' });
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
          const turnKey = extractStableTurnKey(null, n, 'user');
          turns.push({ turn_index: idx, turn_key: turnKey, role: 'user', text, attachments: atts, status: 'completed' });
        }
      } else if (tag === 'model-response') {
        if (idx === 0) idx = 1;
        const text = extractModelText(n);
        const atts = extractAttachments(n);
        if (text || atts.length > 0) {
          const turnKey = extractStableTurnKey(null, n, 'assistant');
          turns.push({ turn_index: idx, turn_key: turnKey, role: 'assistant', text, attachments: atts, status: 'completed' });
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

  function discoverRecentSidebarChats(limit) {
    const out = [];
    const seen = new Set();
    const roots = [
      ...document.querySelectorAll('bard-sidenav, side-navigation-content, mat-sidenav, nav'),
      document,
    ];
    for (const root of roots) {
      const links = root.querySelectorAll('a[href*="/app/"], a[href*="/gem/"]');
      for (const a of links) {
        try {
          const u = new URL(a.getAttribute('href') || a.href, location.origin);
          if (u.origin !== location.origin) continue;
          const cid = extractSourceChatID(u.pathname);
          if (!cid || seen.has(cid)) continue;
          seen.add(cid);
          out.push(u.origin + u.pathname);
          if (out.length >= limit) return out;
        } catch (_) {}
      }
      if (out.length > 0) break;
    }
    return out;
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
    sentHashes: new Map(), // key: sourceChatID|slot -> hash
    syncTimer: null,
    sentryTimer: null,
    inFlight: false,
    lastStatus: 'idle', // idle | syncing | ok | error
    lastError: '',
    lastSyncedAt: '',
    lastUserActivityAt: 0,
  };

  let pillEl = null;
  let panelEl = null;

  function renderPill() {
    if (!pillEl) return;
    const sentryOn = isSentryEnabled();
    const sSt = sentryOn ? loadSentryState() : null;

    let dotColor = '#94a3b8';
    if (state.lastStatus === 'error') dotColor = '#ef4444';
    else if (state.lastStatus === 'syncing') dotColor = '#f59e0b';
    else if (sentryOn && sSt && sSt.phase === 'sweeping') dotColor = '#38bdf8';
    else if (sentryOn && sSt && sSt.pauseReason) dotColor = '#94a3b8';
    else if (sentryOn) dotColor = '#06b6d4';
    else if (state.lastStatus === 'ok') dotColor = '#22c55e';

    let label = 'LMCP';
    if (sentryOn && sSt) {
      if (sSt.phase === 'sweeping' && sSt.queue.length > 0) {
        const cur = Math.min(sSt.cursor + 1, sSt.queue.length);
        label = `LMCP 👁 ${cur}/${sSt.queue.length}`;
      } else if (sSt.pauseReason) {
        label = `LMCP 👁 paused`;
      } else {
        label = state.logicalSessionID ? `LMCP 👁 r${state.rev}` : 'LMCP 👁 SENTRY';
      }
    } else if (state.logicalSessionID) {
      label = `LMCP r${state.rev} · ${state.turnCount}m`;
    } else if (state.lastStatus === 'error') {
      label = 'LMCP offline';
    }

    pillEl.innerHTML = `<span style="display:inline-block;width:7px;height:7px;border-radius:50%;background:${dotColor};margin-right:6px;"></span><span>${escHtml(label)}</span>`;
    const tipParts = [];
    if (sentryOn) tipParts.push('Sentry Mode ON (this tab only)');
    if (sSt && sSt.pauseReason) tipParts.push(`paused: ${sSt.pauseReason}`);
    if (state.lastError) tipParts.push(state.lastError);
    else if (state.logicalSessionID) tipParts.push(`Session: ${state.logicalSessionID} (rev ${state.rev})`);
    pillEl.title = tipParts.join(' · ') || 'LocalMCP Transcript Collector';
  }

  async function syncNow(forceAll, opts) {
    const cid = extractSourceChatID(location.pathname);
    if (!cid) return null;
    if (cid !== state.sourceChatID) {
      state.sourceChatID = cid;
      state.logicalSessionID = '';
      state.rev = 0;
      state.turnCount = 0;
    }
    if (!forceAll && isStreamingActive()) {
      scheduleSync();
      return null;
    }
    if (state.inFlight) return null;
    const cfg = getConfig();
    if (!cfg.token) {
      state.lastStatus = 'error';
      state.lastError = 'Missing ingest token (click LMCP pill to configure)';
      renderPill();
      return null;
    }

    const { turns, totalTurns } = collectDOMTurns();
    if (turns.length === 0) return null;

    const delta = [];
    for (const t of turns) {
      const h = await hashText(t.role, t.text);
      const slot = t.turn_key ? `k:${t.turn_key}` : `${t.turn_index}|${t.role}`;
      const key = `${cid}|${slot}`;
      if (forceAll || state.sentHashes.get(key) !== h) {
        const entry = {
          turn_index: t.turn_index,
          role: t.role,
          text: t.text,
          attachments: t.attachments,
          status: t.status,
          content_hash: h,
        };
        if (t.turn_key) entry.turn_key = t.turn_key;
        delta.push({ entry, key });
      }
    }
    if (delta.length === 0) return null;

    const partialDOM = Boolean((opts && opts.forcePartialDOM) || isDOMLikelyPartial(totalTurns));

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
        partial_dom: partialDOM,
        turns: delta.map((d) => d.entry),
      });
      for (const d of delta) {
        state.sentHashes.set(d.key, d.entry.content_hash);
      }
      state.logicalSessionID = resp.logical_session_id || state.logicalSessionID;
      state.rev = resp.rev ?? state.rev;
      state.turnCount = resp.turn_count ?? state.turnCount;
      state.lastStatus = 'ok';
      state.lastError = '';
      state.lastSyncedAt = new Date().toLocaleTimeString([], { hour12: false });
      return resp;
    } catch (err) {
      state.lastStatus = 'error';
      state.lastError = String(err && err.message ? err.message : err);
      return null;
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

  // --- Per-Tab Sentry Mode (Tier 3 Cross-Device Auto-Sync) ---
  function getSentryPauseReason() {
    const cfg = getConfig();
    if (!cfg.token) return 'no token';
    if (panelEl) return 'panel open';
    if (isStreamingActive()) return 'streaming';
    if (hasUnsentDraft()) return 'unsent draft';
    if (state.lastUserActivityAt > 0 && Date.now() - state.lastUserActivityAt < SENTRY_USER_IDLE_MS) {
      return 'user active';
    }
    return '';
  }

  function jitteredMs(baseMs) {
    const factor = 0.88 + Math.random() * 0.24; // +/- 12% jitter
    return Math.max(5000, Math.round(baseMs * factor));
  }

  function clearSentryTimer() {
    if (state.sentryTimer) {
      clearTimeout(state.sentryTimer);
      state.sentryTimer = null;
    }
  }

  function navigateSentryTo(targetURL) {
    try {
      const target = new URL(targetURL, location.origin);
      const current = new URL(location.href);
      if (target.origin !== location.origin) return;
      if (target.pathname === current.pathname) {
        location.reload();
      } else {
        location.assign(target.href);
      }
    } catch (_) {}
  }

  function scheduleSentryNextCheck(delayMs) {
    clearSentryTimer();
    if (!isSentryEnabled()) return;
    state.sentryTimer = setTimeout(() => {
      state.sentryTimer = null;
      runSentryTick(false);
    }, Math.max(3000, delayMs));
  }

  function startSentrySweep(manual) {
    if (!isSentryEnabled()) return;
    const cfg = getConfig();
    const sSt = loadSentryState();

    if (!manual) {
      const reason = getSentryPauseReason();
      if (reason) {
        sSt.pauseReason = reason;
        saveSentryState(sSt);
        renderPill();
        scheduleSentryNextCheck(15000);
        return;
      }
    }

    let queue = [];
    const curCid = extractSourceChatID(location.pathname);
    const curURL = curCid ? (location.origin + location.pathname) : '';
    if (cfg.sentryScope === 'current') {
      if (curURL) queue = [curURL];
    } else {
      queue = discoverRecentSidebarChats(cfg.sentryTopN);
      if (queue.length === 0 && curURL) {
        queue = [curURL];
      }
    }

    if (queue.length === 0) {
      sSt.phase = 'idle';
      sSt.pauseReason = 'no chats visible in sidebar';
      sSt.nextSweepAt = Date.now() + jitteredMs(cfg.sentryIntervalSec * 1000);
      saveSentryState(sSt);
      renderPill();
      scheduleSentryNextCheck(sSt.nextSweepAt - Date.now());
      return;
    }

    sSt.phase = 'sweeping';
    sSt.queue = queue;
    sSt.cursor = 0;
    sSt.lastSweepChats = 0;
    sSt.lastSweepAccepted = 0;
    sSt.pauseReason = '';
    saveSentryState(sSt);
    renderPill();
    navigateSentryTo(queue[0]);
  }

  async function waitForChatSettle(maxMs) {
    const start = Date.now();
    while (Date.now() - start < maxMs) {
      const { turns } = collectDOMTurns();
      if (turns.length > 0 && !isStreamingActive()) {
        await new Promise((r) => setTimeout(r, 900));
        return true;
      }
      await new Promise((r) => setTimeout(r, 500));
    }
    return false;
  }

  async function continueSentrySweepOnBoot() {
    if (!isSentryEnabled()) return;
    const cfg = getConfig();
    const sSt = loadSentryState();
    if (sSt.phase !== 'sweeping') {
      const wait = sSt.nextSweepAt > Date.now() ? (sSt.nextSweepAt - Date.now()) : jitteredMs(cfg.sentryIntervalSec * 1000);
      if (sSt.nextSweepAt <= Date.now()) {
        sSt.nextSweepAt = Date.now() + wait;
        saveSentryState(sSt);
      }
      renderPill();
      scheduleSentryNextCheck(wait);
      return;
    }

    renderPill();
    await waitForChatSettle(7000);
    const resp = await syncNow(true, { forcePartialDOM: true });
    const latest = loadSentryState();
    if (!isSentryEnabled() || latest.phase !== 'sweeping') return;

    latest.lastSweepChats = (latest.lastSweepChats || 0) + 1;
    latest.lastSweepAccepted = (latest.lastSweepAccepted || 0) + ((resp && resp.accepted) || 0);
    latest.cursor = (latest.cursor || 0) + 1;

    if (latest.cursor < latest.queue.length) {
      saveSentryState(latest);
      renderPill();
      scheduleSentryNextCheck(jitteredMs(SENTRY_STEP_DELAY_MS));
      return;
    }

    // Sweep finished! Sleep until next interval.
    latest.phase = 'idle';
    latest.queue = [];
    latest.cursor = 0;
    latest.pauseReason = '';
    latest.lastSweepAt = new Date().toLocaleTimeString([], { hour12: false });
    latest.nextSweepAt = Date.now() + jitteredMs(cfg.sentryIntervalSec * 1000);
    saveSentryState(latest);
    renderPill();
    scheduleSentryNextCheck(latest.nextSweepAt - Date.now());
  }

  function runSentryTick(manual) {
    if (!isSentryEnabled()) return;
    const sSt = loadSentryState();
    if (sSt.phase === 'sweeping' && sSt.cursor < sSt.queue.length) {
      const reason = manual ? '' : getSentryPauseReason();
      if (reason) {
        sSt.pauseReason = reason;
        saveSentryState(sSt);
        renderPill();
        scheduleSentryNextCheck(15000);
        return;
      }
      sSt.pauseReason = '';
      saveSentryState(sSt);
      navigateSentryTo(sSt.queue[sSt.cursor]);
      return;
    }
    if (!manual && sSt.nextSweepAt > Date.now() + 2000) {
      scheduleSentryNextCheck(sSt.nextSweepAt - Date.now());
      return;
    }
    startSentrySweep(manual);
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
      if (isSentryEnabled()) {
        const sSt = loadSentryState();
        if (sSt.pauseReason === 'panel open') {
          sSt.pauseReason = '';
          saveSentryState(sSt);
        }
        renderPill();
        const delay = sSt.phase === 'sweeping'
          ? 5000
          : Math.max(5000, (sSt.nextSweepAt || 0) - Date.now());
        scheduleSentryNextCheck(delay);
      }
      return;
    }
    const cfg = getConfig();
    const cid = extractSourceChatID(location.pathname);
    const sentryOn = isSentryEnabled();
    const sSt = loadSentryState();
    const nextSec = sSt.nextSweepAt > Date.now() ? Math.ceil((sSt.nextSweepAt - Date.now()) / 1000) : 0;

    panelEl = document.createElement('div');
    panelEl.style.cssText = [
      'position:fixed', 'right:16px', 'bottom:52px', 'z-index:99999', 'width:340px',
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
      <div style="display:flex;gap:6px;margin-bottom:8px;">
        <button id="lmcp-sync" style="flex:1;padding:5px 6px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#f3f4f6;cursor:pointer;">Sync</button>
        <button id="lmcp-pull" title="Reload page to pull latest messages sent on mobile/other devices" style="flex:1;padding:5px 6px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#f3f4f6;cursor:pointer;">Pull Latest</button>
        <button id="lmcp-copy-id" style="padding:5px 7px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#f3f4f6;cursor:pointer;">ID</button>
        <button id="lmcp-copy" style="flex:1.1;padding:5px 6px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#f3f4f6;cursor:pointer;">Resume</button>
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
      <div style="margin-top:8px;padding:8px;border:1px solid rgba(56,189,248,0.28);border-radius:8px;background:rgba(14,116,144,0.12);">
        <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:4px;">
          <strong style="font-size:11.5px;color:#bae6fd;">👁 Sentry Mode (This Tab Only)</strong>
          <button id="lmcp-sentry-toggle" style="padding:3px 9px;border-radius:999px;border:none;background:${sentryOn ? '#ef4444' : '#0284c7'};color:#fff;font-size:11px;font-weight:600;cursor:pointer;">${sentryOn ? 'Stop' : 'Enable'}</button>
        </div>
        <div style="font-size:10.5px;color:#94a3b8;margin-bottom:6px;line-height:1.4;">
          Pin a dedicated background tab to auto-pull mobile / cross-device chats without disturbing your active tabs.
        </div>
        <div style="display:flex;gap:5px;margin-bottom:6px;">
          <select id="lmcp-sentry-scope" style="flex:1.4;background:#0f1115;color:#e5e7eb;border:1px solid #374151;border-radius:6px;padding:3px 5px;font-size:11px;">
            <option value="top_n" ${cfg.sentryScope === 'top_n' ? 'selected' : ''}>Top N Recent Chats</option>
            <option value="current" ${cfg.sentryScope === 'current' ? 'selected' : ''}>Current Chat Only</option>
          </select>
          <input id="lmcp-sentry-topn" type="number" min="1" max="15" value="${escHtml(cfg.sentryTopN)}" title="Top N chats to sweep" style="width:48px;background:#0f1115;color:#e5e7eb;border:1px solid #374151;border-radius:6px;padding:3px 5px;font-size:11px;" />
          <input id="lmcp-sentry-int" type="number" min="30" max="600" value="${escHtml(cfg.sentryIntervalSec)}" title="Interval seconds (min 30s)" style="width:58px;background:#0f1115;color:#e5e7eb;border:1px solid #374151;border-radius:6px;padding:3px 5px;font-size:11px;" />
          <span style="font-size:11px;color:#94a3b8;align-self:center;">s</span>
        </div>
        <div style="display:flex;justify-content:space-between;align-items:center;font-size:10.5px;color:#94a3b8;">
          <span id="lmcp-sentry-meta">${sentryOn ? (sSt.lastSweepAt ? `Last: ${escHtml(sSt.lastSweepAt)} (${escHtml(sSt.lastSweepChats)} chats)` : (nextSec > 0 ? `Next sweep in ~${nextSec}s` : 'Armed')) : 'Off on this tab'}</span>
          <button id="lmcp-sentry-now" style="padding:2px 8px;border-radius:6px;border:1px solid #374151;background:#1f2937;color:#e5e7eb;font-size:11px;cursor:pointer;">Sweep Now</button>
        </div>
      </div>
      <details style="margin-top:8px;">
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
    panelEl.querySelector('#lmcp-pull').onclick = () => {
      if (hasUnsentDraft()) {
        alert('Clear your unsent message draft before reloading.');
        return;
      }
      location.reload();
    };
    panelEl.querySelector('#lmcp-copy-id').onclick = () => {
      const sid = state.logicalSessionID || cid;
      if (!sid) return;
      navigator.clipboard?.writeText(sid);
      const btn = panelEl.querySelector('#lmcp-copy-id');
      btn.textContent = 'OK!';
      setTimeout(() => {
        if (panelEl) btn.textContent = 'ID';
      }, 1200);
    };
    panelEl.querySelector('#lmcp-copy').onclick = () => {
      const sid = state.logicalSessionID || cid;
      const snippet = `请先调用 LocalMCP 的 session_resume(session_id="${sid}") 加载最新上下文与规则后再继续。`;
      navigator.clipboard?.writeText(snippet);
      const btn = panelEl.querySelector('#lmcp-copy');
      btn.textContent = 'OK!';
      setTimeout(() => {
        if (panelEl) btn.textContent = 'Resume';
      }, 1200);
    };

    const persistSentryInputs = () => {
      const scope = panelEl.querySelector('#lmcp-sentry-scope').value;
      const topN = clampInt(panelEl.querySelector('#lmcp-sentry-topn').value, 1, 15, 5);
      const intervalSec = clampInt(panelEl.querySelector('#lmcp-sentry-int').value, 30, 600, 60);
      saveSentrySettings(scope, intervalSec, topN);
    };
    panelEl.querySelector('#lmcp-sentry-scope').onchange = persistSentryInputs;
    panelEl.querySelector('#lmcp-sentry-topn').onchange = persistSentryInputs;
    panelEl.querySelector('#lmcp-sentry-int').onchange = persistSentryInputs;

    panelEl.querySelector('#lmcp-sentry-toggle').onclick = () => {
      persistSentryInputs();
      const nextOn = !isSentryEnabled();
      setSentryEnabled(nextOn);
      clearSentryTimer();
      if (nextOn) {
        const latestCfg = getConfig();
        const fresh = loadSentryState();
        fresh.phase = 'idle';
        fresh.pauseReason = '';
        fresh.nextSweepAt = Date.now() + jitteredMs(latestCfg.sentryIntervalSec * 1000);
        saveSentryState(fresh);
      }
      renderPill();
      togglePanel();
    };

    panelEl.querySelector('#lmcp-sentry-now').onclick = () => {
      persistSentryInputs();
      if (!isSentryEnabled()) {
        setSentryEnabled(true);
      }
      if (panelEl) {
        panelEl.remove();
        panelEl = null;
      }
      startSentrySweep(true);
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

  // Track user interactions on this tab so Sentry Mode never reloads while user is interacting.
  const markActivity = () => {
    state.lastUserActivityAt = Date.now();
  };
  document.addEventListener('keydown', markActivity, { passive: true, capture: true });
  document.addEventListener('pointerdown', markActivity, { passive: true, capture: true });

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
  if (isSentryEnabled()) {
    setTimeout(() => continueSentrySweepOnBoot(), 2500);
  }
})();
