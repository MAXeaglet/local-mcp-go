// Standard CommonMark + GFM + CJK-friendly + file:/// renderer for LocalMCP Remote Chat (/remote/chat).
import { isExplicitFilePath, normalizeUri, parseFileLink, parseMarkdown } from "./markdown-parser.js";
import { highlightCode } from "./syntax-highlight.js";

export { parseFileLink };

export function escHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

const IMAGE_EXTS = new Set([
  "png", "jpg", "jpeg", "gif", "webp", "bmp", "ico", "svg", "avif", "heic", "heif",
]);

const DOCUMENT_EXTS = new Set([
  "pdf", "doc", "docx", "xls", "xlsx", "csv", "tsv", "ppt", "pptx", "odt", "ods", "odp",
]);

const CODE_EXTS = new Set([
  "js", "mjs", "cjs", "jsx", "ts", "mts", "cts", "tsx",
  "py", "pyw", "pyi", "sh", "bash", "zsh", "fish", "ps1", "psm1", "bat", "cmd",
  "json", "jsonc", "json5", "yaml", "yml", "toml", "ini", "conf", "cfg", "env",
  "html", "htm", "xml", "css", "scss", "less", "sql", "go", "rs", "c", "h",
  "cpp", "cc", "cxx", "hpp", "java", "kt", "swift", "rb", "php", "vue", "svelte",
]);

function fileExtension(filePath) {
  const raw = String(filePath || "");
  const slash = Math.max(raw.lastIndexOf("/"), raw.lastIndexOf("\\"));
  const base = raw.slice(slash + 1);
  const dot = base.lastIndexOf(".");
  return dot <= 0 ? "" : base.slice(dot + 1).toLowerCase();
}

function classifyLinkPath(filePath) {
  const ext = fileExtension(filePath);
  if (!ext) return "file";
  if (IMAGE_EXTS.has(ext)) return "image";
  if (DOCUMENT_EXTS.has(ext)) return "document";
  if (CODE_EXTS.has(ext)) return "code";
  return "file";
}

const ICON_SVG_ATTR =
  'class="md-link-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"';

const LINK_ICONS = {
  code: `<svg ${ICON_SVG_ATTR}><path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2z"></path><polyline points="14 2 14 8 20 8"></polyline><path d="m10 13-2 2 2 2"></path><path d="m14 17 2-2-2-2"></path></svg>`,
  image: `<svg ${ICON_SVG_ATTR}><rect width="18" height="18" x="3" y="3" rx="2" ry="2"></rect><circle cx="9" cy="9" r="2"></circle><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"></path></svg>`,
  document: `<svg ${ICON_SVG_ATTR}><path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="16" x2="8" y1="13" y2="13"></line><line x1="16" x2="8" y1="17" y2="17"></line><line x1="10" x2="8" y1="9" y2="9"></line></svg>`,
  file: `<svg ${ICON_SVG_ATTR}><path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2z"></path><polyline points="14 2 14 8 20 8"></polyline></svg>`,
};

const TASK_CHECK_SVG =
  '<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"></polyline></svg>';

function sanitizeExternalUrl(rawUrl) {
  const normalized = normalizeUri(String(rawUrl || "").trim());
  if (!normalized || isExplicitFilePath(normalized)) return "";
  try {
    const protocol = new URL(normalized).protocol;
    if (protocol === "http:" || protocol === "https:" || protocol === "mailto:") {
      return normalized;
    }
    return "";
  } catch {
    return "";
  }
}

function safeRemoteImageUrl(rawUrl) {
  const normalized = normalizeUri(String(rawUrl || "").trim());
  if (!normalized || isExplicitFilePath(normalized)) return "";
  try {
    const protocol = new URL(normalized).protocol;
    return protocol === "http:" || protocol === "https:" ? normalized : "";
  } catch {
    return "";
  }
}

function collectReferenceTargets(nodes, targets) {
  if (!Array.isArray(nodes)) return;
  for (const node of nodes) {
    if (!node || typeof node !== "object") continue;
    if (node.type === "definition" && node.identifier) {
      const id = String(node.identifier).toUpperCase();
      if (!targets.definitions.has(id)) targets.definitions.set(id, node);
    } else if (node.type === "footnoteDefinition" && node.identifier) {
      const id = String(node.identifier).toUpperCase();
      if (!targets.footnotes.has(id)) targets.footnotes.set(id, node);
    }
    if (Array.isArray(node.children)) {
      collectReferenceTargets(node.children, targets);
    }
  }
}

function plainTextFromNodes(nodes) {
  if (!Array.isArray(nodes)) return "";
  let out = "";
  for (const n of nodes) {
    if (!n || typeof n !== "object") continue;
    if (typeof n.value === "string") out += n.value;
    else if (Array.isArray(n.children)) out += plainTextFromNodes(n.children);
  }
  return out;
}

function shortBaseName(filePath) {
  const clean = String(filePath || "").replace(/[\\/]+$/, "");
  const idx = Math.max(clean.lastIndexOf("/"), clean.lastIndexOf("\\"));
  return idx >= 0 ? clean.slice(idx + 1) || clean : clean;
}

function renderAnchor(url, childrenHtml, plainLabel, ctx) {
  const file = parseFileLink(url);
  if (file) {
    const kind = classifyLinkPath(file.path);
    const icon = LINK_ICONS[kind] || LINK_ICONS.file;
    const trimmedPlain = String(plainLabel || "").trim();
    const displayHtml =
      /^file:\/\//i.test(trimmedPlain) && file.path
        ? escHtml(shortBaseName(file.path))
        : childrenHtml || escHtml(shortBaseName(file.path));
    const lineRange = file.line
      ? file.endLine && file.endLine > file.line
        ? `L${file.line}-${file.endLine}`
        : `L${file.line}`
      : "";
    const alreadyHasLine =
      lineRange &&
      (trimmedPlain.includes(`#L${file.line}`) ||
        trimmedPlain.includes(`:${file.line}`) ||
        trimmedPlain.includes(lineRange));
    const lineBadge =
      lineRange && !alreadyHasLine ? `<span class="md-file-line">${escHtml(lineRange)}</span>` : "";
    const titleStr = file.line
      ? `${file.path}#L${file.line}${file.endLine && file.endLine > file.line ? `-L${file.endLine}` : ""}`
      : file.path;
    const lineAttr = file.line ? ` data-file-line="${file.line}"` : "";
    const endLineAttr = file.endLine ? ` data-file-end-line="${file.endLine}"` : "";
    return `<button type="button" class="md-file-link" data-testid="markdown-file-reference" data-action="open-file-link" data-file-path="${escHtml(file.path)}"${lineAttr}${endLineAttr} title="${escHtml(titleStr)}">${icon}<span class="md-file-link-text">${displayHtml}</span>${lineBadge}</button>`;
  }

  const safeHref = sanitizeExternalUrl(url);
  if (!safeHref) return childrenHtml || escHtml(plainLabel || "");
  return `<a class="md-link" href="${escHtml(safeHref)}" target="_blank" rel="noopener noreferrer">${childrenHtml}</a>`;
}

function renderImage(url, alt) {
  const safeSrc = safeRemoteImageUrl(url);
  const altText = String(alt || "");
  if (!safeSrc) {
    return altText ? `<span class="md-img-alt">${escHtml(altText)}</span>` : "";
  }
  return `<img class="md-img" src="${escHtml(safeSrc)}" alt="${escHtml(altText)}" loading="lazy" decoding="async" referrerpolicy="no-referrer" />`;
}

function listItemLoose(item) {
  if (typeof item.spread === "boolean") return item.spread;
  return Array.isArray(item.children) && item.children.length > 1;
}

function listLoose(list) {
  if (list.spread) return true;
  return Array.isArray(list.children) && list.children.some(listItemLoose);
}

function renderList(node, ctx) {
  const loose = listLoose(node);
  const items = Array.isArray(node.children) ? node.children : [];
  const hasTasks = items.some((item) => typeof item?.checked === "boolean");
  const tag = node.ordered ? "ol" : "ul";
  const startAttr = node.ordered && typeof node.start === "number" && node.start !== 1 ? ` start="${node.start}"` : "";
  const cls = `md-list${hasTasks ? " contains-task-list" : ""}`;
  const itemsHtml = items.map((item) => renderListItem(item, loose, ctx)).join("");
  return `<${tag} class="${cls}"${startAttr}>${itemsHtml}</${tag}>`;
}

function renderListItem(item, loose, ctx) {
  const children = Array.isArray(item.children) ? item.children : [];
  const isTask = typeof item.checked === "boolean";
  const parts = [];
  for (let i = 0; i < children.length; i += 1) {
    const child = children[i];
    if (child.type === "paragraph") {
      const inner = renderChildren(child.children, ctx);
      parts.push(loose ? `<p class="md-p">${inner}</p>` : i === 0 ? inner : `<p class="md-p">${inner}</p>`);
    } else {
      parts.push(renderNode(child, ctx));
    }
  }
  const bodyHtml = parts.join("");
  if (isTask) {
    const checked = item.checked === true;
    return `<li class="md-task-item"><span class="md-task-box${checked ? " is-checked" : ""}" aria-hidden="true">${checked ? TASK_CHECK_SVG : ""}</span><div class="md-task-content">${bodyHtml}</div></li>`;
  }
  return `<li>${bodyHtml}</li>`;
}

function renderTable(node, ctx) {
  const align = Array.isArray(node.align) ? node.align : null;
  const rows = Array.isArray(node.children) ? node.children : [];
  const [headRow, ...bodyRows] = rows;
  const columns = align ? align.length : headRow?.children?.length || 0;
  if (columns === 0) return "";
  const wide = columns >= 4 && !ctx.inBlockquote;

  const renderRow = (row, cellTag) => {
    const rowCells = Array.isArray(row?.children) ? row.children : [];
    const cellsHtml = [];
    for (let idx = 0; idx < columns; idx += 1) {
      const cell = rowCells[idx];
      const cellAlign = align?.[idx];
      const alignStyle = cellAlign ? ` style="text-align:${escHtml(cellAlign)}"` : "";
      const inner = cell ? renderChildren(cell.children, ctx) : "";
      cellsHtml.push(`<${cellTag}${alignStyle}>${inner}</${cellTag}>`);
    }
    return `<tr>${cellsHtml.join("")}</tr>`;
  };

  const thead = headRow ? `<thead>${renderRow(headRow, "th")}</thead>` : "";
  const tbody = bodyRows.length ? `<tbody>${bodyRows.map((r) => renderRow(r, "td")).join("")}</tbody>` : "";
  const wrapCls = `md-table-wrap${wide ? " md-table-wide" : " md-table-fill"}`;
  const tabIdx = wide ? ' tabindex="0"' : "";
  return `<div class="${wrapCls}"${tabIdx}><table class="md-table">${thead}${tbody}</table></div>`;
}

function renderCode(node, ctx) {
  const rawLang = String(node.lang || "").trim();
  const langMatch = /^[\w-]+/.exec(rawLang);
  const lang = langMatch ? langMatch[0].slice(0, 24) : "";
  const lowerLang = lang.toLowerCase();
  const codeText = String(node.value ?? "");
  const isDiff = lowerLang === "diff" || lowerLang === "patch";
  const bodyHtml = !codeText
    ? ""
    : isDiff
    ? renderDiffLines(codeText)
    : lang
    ? highlightCode(codeText, { lang })
    : escHtml(codeText);

  return `
    <div class="md-code-card">
      <div class="md-code-bar">
        <span class="md-code-lang">${escHtml(lang || "code")}</span>
        <button type="button" class="md-copy-btn" data-action="copy-raw" data-copy="${escHtml(codeText)}">${escHtml(ctx.copyCodeLabel)}</button>
      </div>
      <pre class="md-pre${isDiff ? " is-diff" : ""}"><code>${bodyHtml}</code></pre>
    </div>
  `;
}

function referenceSuffix(node) {
  if (node.referenceType === "collapsed") return "][]";
  if (node.referenceType === "full") return `][${node.label ?? node.identifier ?? ""}]`;
  return "]";
}

function renderChildren(nodes, ctx) {
  if (!Array.isArray(nodes)) return "";
  return nodes.map((child) => renderNode(child, ctx)).join("");
}

function renderNode(node, ctx) {
  if (!node || typeof node !== "object") return "";
  switch (node.type) {
    case "text":
      return escHtml(node.value);
    case "paragraph":
      return `<p class="md-p">${renderChildren(node.children, ctx)}</p>`;
    case "heading": {
      const depth = Math.min(6, Math.max(1, Number(node.depth) || 1));
      return `<h${depth} class="md-h md-h${depth}">${renderChildren(node.children, ctx)}</h${depth}>`;
    }
    case "blockquote":
      return `<blockquote class="md-quote">${renderChildren(node.children, { ...ctx, inBlockquote: true })}</blockquote>`;
    case "thematicBreak":
      return `<hr class="md-hr" />`;
    case "break":
      return "<br />";
    case "strong":
      return `<strong>${renderChildren(node.children, ctx)}</strong>`;
    case "emphasis":
      return `<em>${renderChildren(node.children, ctx)}</em>`;
    case "delete":
      return `<del>${renderChildren(node.children, ctx)}</del>`;
    case "inlineCode": {
      const normalized = String(node.value ?? "").replace(/\r?\n|\r/g, " ");
      return `<code class="md-inline-code">${escHtml(normalized)}</code>`;
    }
    case "html":
      return ctx.inInline ? escHtml(node.value) : `<p class="md-p md-raw-html">${escHtml(node.value)}</p>`;
    case "code":
      return renderCode(node, ctx);
    case "list":
      return renderList(node, ctx);
    case "listItem":
      return renderListItem(node, listItemLoose(node), ctx);
    case "table":
      return renderTable(node, ctx);
    case "link": {
      const childCtx = { ...ctx, inLink: true, inInline: true };
      return renderAnchor(node.url, renderChildren(node.children, childCtx), plainTextFromNodes(node.children), ctx);
    }
    case "linkReference": {
      const id = String(node.identifier || "").toUpperCase();
      const def = ctx.targets.definitions.get(id);
      const childCtx = { ...ctx, inInline: true };
      if (!def) {
        return `[${renderChildren(node.children, childCtx)}${escHtml(referenceSuffix(node))}`;
      }
      return renderAnchor(def.url, renderChildren(node.children, { ...childCtx, inLink: true }), plainTextFromNodes(node.children), ctx);
    }
    case "image":
      return renderImage(node.url, node.alt);
    case "imageReference": {
      const id = String(node.identifier || "").toUpperCase();
      const def = ctx.targets.definitions.get(id);
      if (!def) return escHtml(`![${node.alt ?? ""}${referenceSuffix(node)}`);
      return renderImage(def.url, node.alt);
    }
    case "footnoteReference": {
      const id = String(node.identifier || "").toUpperCase();
      if (!ctx.footnoteCounts.has(id)) ctx.footnoteOrder.push(id);
      ctx.footnoteCounts.set(id, (ctx.footnoteCounts.get(id) || 0) + 1);
      const num = ctx.footnoteOrder.indexOf(id) + 1;
      return `<sup class="md-fn-ref">[${num}]</sup>`;
    }
    case "definition":
    case "footnoteDefinition":
      return "";
    default:
      return Array.isArray(node.children) ? renderChildren(node.children, ctx) : "";
  }
}

function renderFootnoteSection(ctx) {
  if (ctx.footnoteOrder.length === 0) return "";
  const items = [];
  for (const id of ctx.footnoteOrder) {
    const def = ctx.targets.footnotes.get(id);
    if (!def) continue;
    const bodyHtml = renderChildren(def.children, ctx);
    items.push(`<li>${bodyHtml}</li>`);
  }
  if (items.length === 0) return "";
  return `<section class="md-footnotes" data-footnotes="1"><ol class="md-list">${items.join("")}</ol></section>`;
}

export function renderMarkdown(source, { copyCodeLabel = "复制代码" } = {}) {
  const raw = String(source ?? "").replace(/\r\n?/g, "\n").trim();
  if (!raw) return "";

  const ast = parseMarkdown(raw);
  const targets = { definitions: new Map(), footnotes: new Map() };
  collectReferenceTargets(ast.children, targets);

  const ctx = {
    copyCodeLabel,
    inBlockquote: false,
    inLink: false,
    inInline: false,
    targets,
    footnoteOrder: [],
    footnoteCounts: new Map(),
  };

  const bodyHtml = (ast.children || [])
    .map((node) => {
      if (node.type === "paragraph") {
        return `<p class="md-p">${renderChildren(node.children, { ...ctx, inInline: true })}</p>`;
      }
      if (node.type === "heading") {
        const depth = Math.min(6, Math.max(1, Number(node.depth) || 1));
        return `<h${depth} class="md-h md-h${depth}">${renderChildren(node.children, { ...ctx, inInline: true })}</h${depth}>`;
      }
      return renderNode(node, ctx);
    })
    .join("");

  const footnotesHtml = renderFootnoteSection(ctx);
  return `<div class="md-prose">${bodyHtml}${footnotesHtml}</div>`;
}

export function renderDiffLines(rawText) {
  const lines = String(rawText || "").replace(/\r\n?/g, "\n").split("\n");
  return lines
    .map((line) => {
      if (line.startsWith("+++") || line.startsWith("---") || line.startsWith("*** ")) {
        return `<span class="diff-ln diff-meta">${escHtml(line)}</span>`;
      }
      if (line.startsWith("@@")) {
        return `<span class="diff-ln diff-hunk">${escHtml(line)}</span>`;
      }
      if (line.startsWith("+")) {
        return `<span class="diff-ln diff-add">${escHtml(line)}</span>`;
      }
      if (line.startsWith("-")) {
        return `<span class="diff-ln diff-del">${escHtml(line)}</span>`;
      }
      return `<span class="diff-ln">${escHtml(line)}</span>`;
    })
    .join("\n");
}
