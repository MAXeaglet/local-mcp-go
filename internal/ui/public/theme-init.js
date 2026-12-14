(() => {
  try {
    var raw = localStorage.getItem("lmcp_ui_theme") || localStorage.getItem("localmcp-admin-theme");
    var mode = raw === "auto" || raw === "light" || raw === "dark" ? raw : "auto";
    var mq = typeof window.matchMedia === "function" ? window.matchMedia("(prefers-color-scheme: dark)") : null;
    var isDark = mode === "dark" || (mode === "auto" && Boolean(mq && mq.matches));
    var root = document.documentElement;
    root.classList.toggle("dark", isDark);
    root.dataset.themeMode = mode;
    root.style.colorScheme = isDark ? "dark" : "light";
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      meta.setAttribute("content", isDark ? "#0b0d10" : "#ffffff");
    }
  } catch {}
})();
