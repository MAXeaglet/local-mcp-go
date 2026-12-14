import { escHtml, highlightCode, resolveLanguageFromPath } from "/assets/syntax-highlight.js";

export const EDITOR_HIGHLIGHT_MAX_LINES = 10000;
export const EDITOR_HIGHLIGHT_MAX_BYTES = 500 * 1024;
export const EDITOR_HIGHLIGHT_MAX_LINE_LENGTH = 5000;
export const EDITOR_HIGHLIGHT_DEBOUNCE_LINES = 1500;
export const EDITOR_HIGHLIGHT_DEBOUNCE_MS = 120;
export const EDITOR_TAB_SPACES = "  ";

const utf8Encoder = typeof TextEncoder !== "undefined" ? new TextEncoder() : null;

export function normalizeCodeNewlines(text) {
  return String(text ?? "").replace(/\r\n?/g, "\n");
}

export function getUtf8ByteLength(text) {
  const raw = String(text ?? "");
  if (!raw) return 0;
  if (utf8Encoder) {
    return utf8Encoder.encode(raw).length;
  }
  return Buffer.byteLength(raw, "utf8");
}

export function countCodeLines(text) {
  const raw = String(text ?? "");
  if (!raw) return 1;
  let lines = 1;
  for (let i = 0; i < raw.length; i += 1) {
    const code = raw.charCodeAt(i);
    if (code === 10) {
      lines += 1;
    } else if (code === 13) {
      lines += 1;
      if (raw.charCodeAt(i + 1) === 10) i += 1;
    }
  }
  return lines;
}

export function buildLineNumbersText(lineCount) {
  const count = Math.max(1, Number.isFinite(Number(lineCount)) ? Math.floor(Number(lineCount)) : 1);
  const lines = new Array(count);
  for (let i = 0; i < count; i += 1) {
    lines[i] = String(i + 1);
  }
  return lines.join("\n");
}

export function getGutterDigitWidth(lineCount) {
  const count = Math.max(1, Number.isFinite(Number(lineCount)) ? Math.floor(Number(lineCount)) : 1);
  return Math.max(2, String(count).length);
}

export function shouldUsePlainTextEditor(
  text,
  {
    maxLines = EDITOR_HIGHLIGHT_MAX_LINES,
    maxBytes = EDITOR_HIGHLIGHT_MAX_BYTES,
    maxLineLength = EDITOR_HIGHLIGHT_MAX_LINE_LENGTH,
  } = {}
) {
  const raw = String(text ?? "");
  if (!raw) return false;
  if (raw.length > maxBytes) return true;
  if (getUtf8ByteLength(raw) > maxBytes) return true;

  let lines = 1;
  let curLineLen = 0;
  for (let i = 0; i < raw.length; i += 1) {
    const code = raw.charCodeAt(i);
    if (code === 10) {
      lines += 1;
      curLineLen = 0;
      if (lines > maxLines) return true;
    } else if (code === 13) {
      lines += 1;
      curLineLen = 0;
      if (lines > maxLines) return true;
      if (raw.charCodeAt(i + 1) === 10) i += 1;
    } else {
      curLineLen += 1;
      if (curLineLen > maxLineLength) return true;
    }
  }
  return false;
}

export function renderEditorHighlightHtml(
  text,
  { lang = "", filePath = "", maxLines = EDITOR_HIGHLIGHT_MAX_LINES, maxBytes = EDITOR_HIGHLIGHT_MAX_BYTES } = {}
) {
  const normalized = normalizeCodeNewlines(text);
  const lineCount = countCodeLines(normalized);
  if (shouldUsePlainTextEditor(normalized, { maxLines, maxBytes })) {
    return {
      html: "",
      degraded: true,
      lineCount,
      lang: "",
    };
  }
  const resolvedLang = lang || resolveLanguageFromPath(filePath, normalized);
  const baseHtml = resolvedLang
    ? highlightCode(normalized, { lang: resolvedLang, filePath })
    : escHtml(normalized);
  // Pad trailing newline (or empty doc) with a single space inside <pre> so its last empty line keeps full height.
  const needsTrailingLineSpacer = normalized.length === 0 || normalized.endsWith("\n");
  const html = needsTrailingLineSpacer ? `${baseHtml} ` : baseHtml;
  return {
    html,
    degraded: false,
    lineCount,
    lang: resolvedLang,
  };
}

export function annotateHighlightedLines(html, startLine = 0, endLine = 0) {
  const lines = String(html || "").split("\n");
  const openTags = [];
  const out = [];
  for (let i = 0; i < lines.length; i += 1) {
    const ln = i + 1;
    const isTarget = startLine > 0 && ln >= startLine && ln <= (endLine >= startLine ? endLine : startLine);
    const prefix = openTags.join("");
    const lineBody = lines[i];
    const tagRe = /<\/?span\b[^>]*>/gi;
    let m;
    while ((m = tagRe.exec(lineBody)) !== null) {
      if (m[0].startsWith("</")) {
        openTags.pop();
      } else {
        openTags.push(m[0]);
      }
    }
    const suffix = openTags.map(() => "</span>").join("");
    const cls = isTarget ? "wb-code-line is-target" : "wb-code-line";
    out.push(`<span class="${cls}" data-line="${ln}">${prefix}${lineBody}${suffix}</span>`);
  }
  return out.join("\n");
}

export function renderCodePreviewMarkup(
  text,
  { lang = "", filePath = "", highlightLine = 0, highlightEndLine = 0 } = {}
) {
  const normalized = normalizeCodeNewlines(text);
  const lineCount = countCodeLines(normalized);
  const digitWidth = getGutterDigitWidth(lineCount);
  const gutterText = buildLineNumbersText(lineCount);
  const resolvedLang = lang || resolveLanguageFromPath(filePath, normalized);
  const rawHl = resolvedLang
    ? highlightCode(normalized, { lang: resolvedLang, filePath })
    : escHtml(normalized);
  const hasLineHighlight = Number(highlightLine) > 0;
  let codeHtml = hasLineHighlight
    ? annotateHighlightedLines(rawHl, Number(highlightLine), Number(highlightEndLine))
    : rawHl;
  if (!hasLineHighlight && (normalized.length === 0 || normalized.endsWith("\n"))) {
    codeHtml = `${codeHtml}<span class="wb-code-eol" aria-hidden="true"></span>`;
  }
  return {
    lineCount,
    digitWidth,
    gutterText,
    codeHtml,
    markup:
      `<div class="wb-file-preview" style="--wb-gutter-digits:${digitWidth};">` +
      `<div class="wb-file-gutter" aria-hidden="true">${gutterText}</div>` +
      `<pre class="wb-file-preview-pre"><code>${codeHtml}</code></pre>` +
      `</div>`,
  };
}

export function renderCodeEditorMarkup(
  text,
  { lang = "", filePath = "", maxLines = EDITOR_HIGHLIGHT_MAX_LINES, maxBytes = EDITOR_HIGHLIGHT_MAX_BYTES } = {}
) {
  const raw = String(text ?? "");
  const state = renderEditorHighlightHtml(raw, { lang, filePath, maxLines, maxBytes });
  const digitWidth = getGutterDigitWidth(state.lineCount);
  const gutterText = buildLineNumbersText(state.lineCount);
  const cls = state.degraded ? "wb-code-editor is-plain-fallback" : "wb-code-editor";
  const mode = state.degraded ? "plain" : "syntax";
  return {
    ...state,
    digitWidth,
    gutterText,
    markup:
      `<div class="${cls}" data-highlight-mode="${mode}" data-lang="${escHtml(state.lang)}" style="--wb-gutter-digits:${digitWidth};">` +
      `<div class="wb-code-gutter" aria-hidden="true">${gutterText}</div>` +
      `<div class="wb-code-stage">` +
      `<pre class="wb-code-highlight" aria-hidden="true"><code>${state.html}</code></pre>` +
      `<textarea id="file-editor-input" class="wb-file-editor" spellcheck="false" wrap="off">${escHtml(raw)}</textarea>` +
      `</div>` +
      `</div>`,
  };
}

export function applyEditorTabIndent(value, selectionStart, selectionEnd, indent = EDITOR_TAB_SPACES) {
  const str = String(value ?? "");
  const start = Math.max(0, Math.min(str.length, Number(selectionStart) || 0));
  const end = Math.max(start, Math.min(str.length, Number(selectionEnd) || start));
  const nextValue = `${str.slice(0, start)}${indent}${str.slice(end)}`;
  const nextPos = start + indent.length;
  return {
    value: nextValue,
    selectionStart: nextPos,
    selectionEnd: nextPos,
  };
}

const ENTER_BRACKET_PAIRS = {
  "{": "}",
  "[": "]",
  "(": ")",
};

export function applyEditorEnterIndent(value, selectionStart, selectionEnd, indent = EDITOR_TAB_SPACES) {
  const str = String(value ?? "");
  const start = Math.max(0, Math.min(str.length, Number(selectionStart) || 0));
  const end = Math.max(start, Math.min(str.length, Number(selectionEnd) || start));
  const indentUnit = String(indent ?? EDITOR_TAB_SPACES);

  const lineStart = str.lastIndexOf("\n", start - 1) + 1;
  const lineBefore = str.slice(lineStart, start);
  const baseIndent = lineBefore.match(/^[ \t]*/)?.[0] || "";

  const prevChar = start > 0 ? str[start - 1] : "";
  const nextChar = end < str.length ? str[end] : "";
  if (prevChar && ENTER_BRACKET_PAIRS[prevChar] === nextChar) {
    const innerIndent = `${baseIndent}${indentUnit}`;
    const inserted = `\n${innerIndent}\n${baseIndent}`;
    const nextValue = `${str.slice(0, start)}${inserted}${str.slice(end)}`;
    const nextPos = start + 1 + innerIndent.length;
    return {
      value: nextValue,
      selectionStart: nextPos,
      selectionEnd: nextPos,
    };
  }

  const trimmedBefore = lineBefore.replace(/[ \t]+$/, "");
  const lastChar = trimmedBefore.slice(-1);
  const extraIndent =
    lastChar === "{" || lastChar === "[" || lastChar === "(" || lastChar === ":"
      ? indentUnit
      : "";
  const nextIndent = `${baseIndent}${extraIndent}`;
  const inserted = `\n${nextIndent}`;
  const nextValue = `${str.slice(0, start)}${inserted}${str.slice(end)}`;
  const nextPos = start + inserted.length;
  return {
    value: nextValue,
    selectionStart: nextPos,
    selectionEnd: nextPos,
  };
}

export function applyEditorShiftTabOutdent(value, selectionStart, selectionEnd, indent = EDITOR_TAB_SPACES) {
  const str = String(value ?? "");
  const start = Math.max(0, Math.min(str.length, Number(selectionStart) || 0));
  const end = Math.max(start, Math.min(str.length, Number(selectionEnd) || start));
  const unitWidth = Math.max(1, String(indent ?? EDITOR_TAB_SPACES).length);

  const blockStart = str.lastIndexOf("\n", start - 1) + 1;
  const effectiveEnd = end > start && str[end - 1] === "\n" ? end - 1 : end;
  const nextNl = str.indexOf("\n", effectiveEnd);
  const blockEnd = nextNl === -1 ? str.length : nextNl;

  const removals = [];
  let cursor = blockStart;
  const outLines = [];

  while (cursor <= blockEnd) {
    const lineEndIdx = str.indexOf("\n", cursor);
    const lineEnd = lineEndIdx === -1 || lineEndIdx > blockEnd ? blockEnd : lineEndIdx;
    const line = str.slice(cursor, lineEnd);

    let removeCount = 0;
    if (line.startsWith("\t")) {
      removeCount = 1;
    } else {
      while (removeCount < unitWidth && removeCount < line.length && line[removeCount] === " ") {
        removeCount += 1;
      }
    }

    if (removeCount > 0) {
      removals.push({ start: cursor, end: cursor + removeCount, len: removeCount });
    }
    outLines.push(line.slice(removeCount));

    if (lineEnd >= blockEnd) break;
    cursor = lineEnd + 1;
  }

  const nextValue = `${str.slice(0, blockStart)}${outLines.join("\n")}${str.slice(blockEnd)}`;
  const shiftOffset = (pos) => {
    let delta = 0;
    for (const r of removals) {
      if (pos <= r.start) break;
      if (pos >= r.end) {
        delta += r.len;
      } else {
        delta += pos - r.start;
        break;
      }
    }
    return Math.max(0, pos - delta);
  };

  return {
    value: nextValue,
    selectionStart: shiftOffset(start),
    selectionEnd: shiftOffset(end),
  };
}
