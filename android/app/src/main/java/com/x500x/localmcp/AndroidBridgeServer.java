package com.x500x.localmcp;

import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.net.Uri;
import android.util.Base64;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.IOException;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

public class AndroidBridgeServer {
    private final Context context;
    private final String authToken;
    private final AtomicBoolean running = new AtomicBoolean(false);
    private final ExecutorService pool = Executors.newCachedThreadPool();
    private ServerSocket serverSocket;

    public AndroidBridgeServer(Context context, String authToken) {
        this.context = context;
        this.authToken = authToken == null ? "" : authToken;
    }

    public int start() throws IOException {
        if (!running.compareAndSet(false, true)) {
            return serverSocket != null ? serverSocket.getLocalPort() : 0;
        }
        ServerSocket sock = new ServerSocket(0, 16, InetAddress.getByName("127.0.0.1"));
        serverSocket = sock;
        pool.execute(() -> {
            while (running.get() && !sock.isClosed()) {
                try {
                    Socket client = sock.accept();
                    pool.execute(() -> handleClient(client));
                } catch (IOException ignored) {
                    break;
                }
            }
        });
        return sock.getLocalPort();
    }

    public void stop() {
        if (!running.compareAndSet(true, false)) return;
        try {
            if (serverSocket != null) serverSocket.close();
        } catch (IOException ignored) {}
        serverSocket = null;
        pool.shutdownNow();
    }

    private void handleClient(Socket sock) {
        try (Socket s = sock) {
            s.setSoTimeout(20_000);
            BufferedInputStream input = new BufferedInputStream(s.getInputStream());
            OutputStream output = s.getOutputStream();

            byte[] headerBytes = readUntilHeaderEnd(input);
            if (headerBytes == null) return;
            String headerText = new String(headerBytes, StandardCharsets.ISO_8859_1);
            String[] lines = headerText.split("\r\n");
            if (lines.length == 0) return;

            String[] reqParts = lines[0].split(" ");
            if (reqParts.length < 2) {
                writeJson(output, 400, new JSONObject().put("error", "bad request"));
                return;
            }
            String method = reqParts[0].toUpperCase(Locale.ROOT);
            String rawPath = reqParts[1];
            int qIdx = rawPath.indexOf('?');
            String path = qIdx >= 0 ? rawPath.substring(0, qIdx) : rawPath;

            Map<String, String> headers = new HashMap<>();
            for (int i = 1; i < lines.length; i++) {
                int idx = lines[i].indexOf(':');
                if (idx > 0) {
                    headers.put(
                        lines[i].substring(0, idx).trim().toLowerCase(Locale.ROOT),
                        lines[i].substring(idx + 1).trim()
                    );
                }
            }

            if (!authToken.isEmpty() && !authToken.equals(headers.get("x-bridge-token"))) {
                writeJson(output, 401, new JSONObject().put("error", "unauthorized"));
                return;
            }

            int contentLength = 0;
            String clHeader = headers.get("content-length");
            if (clHeader != null) {
                try {
                    contentLength = Math.max(0, Math.min(2 * 1024 * 1024, Integer.parseInt(clHeader)));
                } catch (NumberFormatException ignored) {}
            }
            JSONObject bodyJson = new JSONObject();
            if (contentLength > 0) {
                byte[] bodyBytes = readExact(input, contentLength);
                try {
                    bodyJson = new JSONObject(new String(bodyBytes, StandardCharsets.UTF_8));
                } catch (Exception ignored) {}
            }

            if ("GET".equals(method) && "/health".equals(path)) {
                writeJson(output, 200, new JSONObject()
                    .put("ok", true)
                    .put("accessibility", LocalMcpAccessibilityService.getInstance() != null)
                    .put("floatingWindow", LocalMcpService.isOverlayShowing())
                    .put("batteryOptimizationIgnored", LocalMcpService.isIgnoringBatteryOptimizations(context))
                    .put("shizuku", ShizukuHelper.isAvailable())
                    .put("shizukuGranted", ShizukuHelper.hasPermission())
                    .put("shizukuUid", ShizukuHelper.getUid())
                    .put("micGranted", AudioCaptureHelper.hasMicPermission(context))
                    .put("playbackCaptureSupported", AudioCaptureHelper.isPlaybackCaptureSupported())
                    .put("playbackCaptureReady", AudioCaptureHelper.isPlaybackCaptureReady()));
            } else if ("POST".equals(method) && "/open".equals(path)) {
                handleOpen(output, bodyJson);
            } else if ("GET".equals(method) && "/screenshot".equals(path)) {
                handleScreenshot(output);
            } else if ("POST".equals(method) && "/screenshot/analyze".equals(path)) {
                s.setSoTimeout(30_000);
                handleScreenshotAnalyze(output, bodyJson);
            } else if ("POST".equals(method) && "/inspect".equals(path)) {
                handleInspect(output, bodyJson);
            } else if ("POST".equals(method) && "/act".equals(path)) {
                if (bodyJson.has("steps")) {
                    s.setSoTimeout(120_000);
                }
                handleAct(output, bodyJson);
            } else if ("POST".equals(method) && "/shizuku/exec".equals(path)) {
                int timeoutMs = Math.max(1_000, Math.min(120_000, bodyJson.optInt("timeoutMs", 30_000)));
                s.setSoTimeout(Math.max(15_000, timeoutMs + 5_000));
                handleShizukuExec(output, bodyJson, timeoutMs);
            } else if ("POST".equals(method) && "/audio/capture".equals(path)) {
                int durSec = Math.max(1, Math.min(60, bodyJson.optInt("durationSeconds", 5)));
                s.setSoTimeout(Math.max(15_000, durSec * 1_000 + 15_000));
                handleAudioCapture(output, bodyJson, durSec);
            } else if ("POST".equals(method) && "/install-apk".equals(path)) {
                s.setSoTimeout(120_000);
                handleInstallApk(output, bodyJson);
            } else {
                writeJson(output, 404, new JSONObject().put("error", "not found: " + path));
            }
        } catch (Exception ignored) {}
    }

    private void handleInstallApk(OutputStream output, JSONObject body) throws Exception {
        String rawPath = body.optString("path", "").trim();
        if (rawPath.isEmpty()) {
            writeJson(output, 400, new JSONObject().put("error", "path is required"));
            return;
        }
        File updatesDir = new File(context.getCacheDir(), "updates");
        File apkFile = new File(rawPath);
        String dirCanon = updatesDir.getCanonicalPath() + File.separator;
        String fileCanon = apkFile.getCanonicalPath();
        if (!fileCanon.startsWith(dirCanon) || !apkFile.getName().toLowerCase(Locale.ROOT).endsWith(".apk")) {
            writeJson(output, 403, new JSONObject().put("error", "APK must be inside app cache/updates directory"));
            return;
        }
        if (!apkFile.isFile() || apkFile.length() < 1024) {
            writeJson(output, 404, new JSONObject().put("error", "APK file not found or invalid"));
            return;
        }

        // Prefer silent install via Shizuku when authorized (streams APK over stdin so uid 2000 doesn't need cache read access).
        if (ShizukuHelper.hasPermission()) {
            try {
                JSONObject res = ShizukuHelper.installApk(apkFile);
                if (res.optBoolean("ok", false)) {
                    writeJson(output, 200, new JSONObject()
                        .put("ok", true)
                        .put("method", "shizuku")
                        .put("installed", true));
                    return;
                }
            } catch (Exception ignored) {
                // Fall through to system PackageInstaller UI.
            }
        }

        // Fallback: launch Android's native PackageInstaller via ApkFileProvider content:// URI.
        Uri apkUri = Uri.parse("content://" + context.getPackageName() + ".apkprovider/" + apkFile.getName());
        Intent intent = new Intent(Intent.ACTION_VIEW);
        intent.setDataAndType(apkUri, "application/vnd.android.package-archive");
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_GRANT_READ_URI_PERMISSION);
        try {
            context.startActivity(intent);
            writeJson(output, 200, new JSONObject()
                .put("ok", true)
                .put("method", "intent")
                .put("prompted", true));
        } catch (Exception e) {
            writeJson(output, 500, new JSONObject().put("error", "failed to launch APK installer: " + e.getMessage()));
        }
    }

    private void handleOpen(OutputStream output, JSONObject body) throws Exception {
        String target = body.optString("target", "").trim();
        if (target.isEmpty()) {
            writeJson(output, 400, new JSONObject().put("error", "target is required"));
            return;
        }
        Intent intent;
        String resolvedPackage = "";
        String resolvedLabel = "";
        if (target.contains("://")) {
            intent = new Intent(Intent.ACTION_VIEW, Uri.parse(target));
        } else {
            PackageManager pm = context.getPackageManager();
            intent = pm.getLaunchIntentForPackage(target);
            if (intent != null) {
                resolvedPackage = target;
            } else {
                String lower = target.toLowerCase(Locale.ROOT);
                Intent launcherQuery = new Intent(Intent.ACTION_MAIN);
                launcherQuery.addCategory(Intent.CATEGORY_LAUNCHER);
                List<ResolveInfo> apps = pm.queryIntentActivities(launcherQuery, 0);
                ResolveInfo exactMatch = null;
                ResolveInfo partialMatch = null;
                for (ResolveInfo info : apps) {
                    if (info == null || info.activityInfo == null) continue;
                    String pkg = info.activityInfo.packageName;
                    CharSequence labelCs = info.loadLabel(pm);
                    String label = labelCs != null ? labelCs.toString().trim() : "";
                    String labelLower = label.toLowerCase(Locale.ROOT);
                    if (labelLower.equals(lower) || (pkg != null && pkg.toLowerCase(Locale.ROOT).equals(lower))) {
                        exactMatch = info;
                        resolvedLabel = label;
                        break;
                    }
                    if (partialMatch == null && (labelLower.contains(lower) || (pkg != null && pkg.toLowerCase(Locale.ROOT).contains(lower)))) {
                        partialMatch = info;
                        resolvedLabel = label;
                    }
                }
                ResolveInfo chosen = exactMatch != null ? exactMatch : partialMatch;
                if (chosen != null && chosen.activityInfo != null) {
                    resolvedPackage = chosen.activityInfo.packageName;
                    intent = pm.getLaunchIntentForPackage(resolvedPackage);
                }
            }
            if (intent == null) {
                intent = new Intent(Intent.ACTION_VIEW, Uri.parse(target));
            }
        }
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        try {
            context.startActivity(intent);
            JSONObject out = new JSONObject().put("ok", true).put("opened", target);
            if (!resolvedPackage.isEmpty()) out.put("resolvedPackage", resolvedPackage);
            if (!resolvedLabel.isEmpty()) out.put("appName", resolvedLabel);
            writeJson(output, 200, out);
        } catch (Exception e) {
            writeJson(output, 500, new JSONObject().put("error", String.valueOf(e.getMessage())));
        }
    }

    private void handleScreenshot(OutputStream output) throws Exception {
        byte[] png = null;
        LocalMcpAccessibilityService svc = LocalMcpAccessibilityService.getInstance();
        if (svc != null) {
            png = svc.captureScreenshotPng();
        }
        if (png == null && ShizukuHelper.hasPermission()) {
            png = ShizukuHelper.captureScreenshotPng();
        }
        if (png == null) {
            writeJson(output, 503, new JSONObject().put("error", "screenshot failed (enable Accessibility Service or grant Shizuku)"));
            return;
        }
        writeBytes(output, 200, "image/png", png);
    }

    private void handleScreenshotAnalyze(OutputStream output, JSONObject body) throws Exception {
        boolean includeImage = body.optBoolean("includeImage", true);
        boolean includeUiTree = body.optBoolean("includeUiTree", true);
        int maxWidth = body.optInt("maxWidth", 0);

        Bitmap bmp = null;
        byte[] rawPng = null;
        String captureMethod = "";
        LocalMcpAccessibilityService svc = LocalMcpAccessibilityService.getInstance();

        if (svc != null) {
            bmp = svc.captureScreenshotBitmap();
            if (bmp != null) {
                captureMethod = "accessibility";
            }
        }
        if (bmp == null && ShizukuHelper.hasPermission()) {
            rawPng = ShizukuHelper.captureScreenshotPng();
            if (rawPng != null) {
                bmp = BitmapFactory.decodeByteArray(rawPng, 0, rawPng.length);
                captureMethod = "shizuku";
            }
        }
        if (bmp == null && rawPng == null) {
            writeJson(output, 503, new JSONObject().put("error", "screenshot failed (enable Accessibility Service or grant Shizuku)"));
            return;
        }

        try {
            int width = bmp != null ? bmp.getWidth() : 0;
            int height = bmp != null ? bmp.getHeight() : 0;

            JSONObject res = new JSONObject()
                .put("ok", true)
                .put("captureMethod", captureMethod)
                .put("width", width)
                .put("height", height);

            if (includeUiTree && svc != null) {
                try {
                    JSONObject ui = svc.captureUiElementsSummary(width, height);
                    res.put("ui", ui);
                    if (ui.optBoolean("ok", false)) {
                        res.put("package", ui.optString("package", ""));
                        res.put("windowTitle", ui.optString("windowTitle", ""));
                    }
                } catch (Throwable e) {
                    res.put("ui", new JSONObject().put("ok", false).put("error", String.valueOf(e.getMessage())));
                }
            }

            if (includeImage) {
                byte[] outPng = null;
                if (bmp != null) {
                    Bitmap encodeBmp = bmp;
                    boolean scaled = false;
                    if (maxWidth >= 320 && bmp.getWidth() > maxWidth) {
                        int scaledH = Math.max(1, Math.round((float) bmp.getHeight() * maxWidth / bmp.getWidth()));
                        encodeBmp = Bitmap.createScaledBitmap(bmp, maxWidth, scaledH, true);
                        scaled = true;
                    }
                    if (!scaled && rawPng != null) {
                        outPng = rawPng;
                    } else {
                        ByteArrayOutputStream baos = new ByteArrayOutputStream();
                        encodeBmp.compress(Bitmap.CompressFormat.PNG, 95, baos);
                        outPng = baos.toByteArray();
                    }
                    if (scaled) {
                        encodeBmp.recycle();
                    }
                } else {
                    outPng = rawPng;
                }
                if (outPng != null) {
                    res.put("mimeType", "image/png");
                    res.put("imageBytes", outPng.length);
                    res.put("imageBase64", Base64.encodeToString(outPng, Base64.NO_WRAP));
                }
            }

            writeJson(output, 200, res);
        } finally {
            if (bmp != null && !bmp.isRecycled()) {
                bmp.recycle();
            }
        }
    }

    private void handleShizukuExec(OutputStream output, JSONObject body, int timeoutMs) throws Exception {
        if (!ShizukuHelper.isAvailable()) {
            writeJson(output, 503, new JSONObject().put("error", "Shizuku service is not running"));
            return;
        }
        if (!ShizukuHelper.hasPermission()) {
            writeJson(output, 403, new JSONObject().put("error", "Shizuku permission not granted (tap Shizuku in LocalMCP app to authorize)"));
            return;
        }
        JSONArray cmdArr = body.optJSONArray("command");
        if (cmdArr == null || cmdArr.length() == 0) {
            writeJson(output, 400, new JSONObject().put("error", "command array is required"));
            return;
        }
        String[] argv = new String[cmdArr.length()];
        for (int i = 0; i < cmdArr.length(); i++) {
            argv[i] = cmdArr.optString(i, "");
        }
        String cwd = body.optString("cwd", "");
        try {
            JSONObject res = ShizukuHelper.exec(argv, cwd, timeoutMs);
            writeJson(output, 200, res);
        } catch (Exception e) {
            writeJson(output, 500, new JSONObject().put("error", String.valueOf(e.getMessage())));
        }
    }

    private void handleInspect(OutputStream output, JSONObject body) throws Exception {
        LocalMcpAccessibilityService svc = LocalMcpAccessibilityService.getInstance();
        if (svc == null) {
            writeJson(output, 503, new JSONObject().put("error", "LocalMCP Accessibility Service is not enabled"));
            return;
        }
        int maxDepth = Math.max(1, Math.min(32, body.optInt("maxDepth", 20)));
        int maxNodes = Math.max(10, Math.min(500, body.optInt("maxNodes", 150)));
        boolean includeEmpty = body.optBoolean("includeEmpty", false);
        JSONObject res = svc.inspectUi(
            body.optString("mode", "windows"),
            body.optString("app", ""),
            body.optString("query", ""),
            body.optString("controlType", ""),
            maxDepth,
            maxNodes,
            includeEmpty
        );
        writeJson(output, 200, res);
    }

    private static final int MAX_BATCH_STEPS = 50;
    private static final int MAX_DELAY_MS = 5000;

    private static int clampDelayMs(int ms) {
        return Math.max(0, Math.min(MAX_DELAY_MS, ms));
    }

    private static final class ActOutcome {
        final int status;
        final JSONObject body;

        ActOutcome(int status, JSONObject body) {
            this.status = status;
            this.body = body;
        }
    }

    private void handleAct(OutputStream output, JSONObject body) throws Exception {
        JSONArray steps = body.optJSONArray("steps");
        if (steps != null) {
            if (steps.length() == 0) {
                writeJson(output, 400, new JSONObject().put("ok", false).put("error", "steps must be a non-empty array"));
                return;
            }
            if (steps.length() > MAX_BATCH_STEPS) {
                writeJson(output, 400, new JSONObject().put("ok", false).put("error", "steps exceeds maximum of " + MAX_BATCH_STEPS));
                return;
            }
            boolean stopOnError = body.optBoolean("stopOnError", true);
            int defaultDelayMs = clampDelayMs(body.optInt("delay_ms", body.optInt("wait_ms", 0)));
            JSONArray results = new JSONArray();
            int succeeded = 0;
            int failed = 0;
            boolean stoppedEarly = false;

            for (int i = 0; i < steps.length(); i++) {
                JSONObject step = steps.optJSONObject(i);
                if (step == null) {
                    failed++;
                    results.put(new JSONObject().put("index", i).put("ok", false).put("error", "step must be an object"));
                    if (stopOnError) {
                        stoppedEarly = true;
                        break;
                    }
                    continue;
                }
                ActOutcome outcome = executeSingleAct(step);
                JSONObject stepRes = outcome.body;
                stepRes.put("index", i);
                results.put(stepRes);
                boolean ok = stepRes.optBoolean("ok", false);
                if (ok) {
                    succeeded++;
                } else {
                    failed++;
                    if (stopOnError) {
                        stoppedEarly = true;
                        break;
                    }
                }
                int stepDelay = 0;
                if (step.has("delay_ms") || step.has("wait_ms")) {
                    stepDelay = clampDelayMs(step.optInt("delay_ms", step.optInt("wait_ms", 0)));
                } else if (defaultDelayMs > 0 && i < steps.length() - 1) {
                    stepDelay = defaultDelayMs;
                }
                if (stepDelay > 0) {
                    try {
                        Thread.sleep(stepDelay);
                    } catch (InterruptedException ie) {
                        Thread.currentThread().interrupt();
                        stoppedEarly = true;
                        break;
                    }
                }
            }

            writeJson(output, 200, new JSONObject()
                .put("ok", failed == 0)
                .put("batch", true)
                .put("total", steps.length())
                .put("executed", results.length())
                .put("succeeded", succeeded)
                .put("failed", failed)
                .put("stoppedOnError", stoppedEarly)
                .put("results", results));
            return;
        }

        ActOutcome outcome = executeSingleAct(body);
        writeJson(output, outcome.status, outcome.body);
    }

    private ActOutcome executeSingleAct(JSONObject body) throws Exception {
        String action = body.optString("action", "").trim().toLowerCase(Locale.ROOT);
        String name = body.optString("name", "");
        String automationId = body.optString("automationId", "");
        String controlType = body.optString("controlType", "");
        String value = body.optString("value", "");
        int x = body.optInt("x", -1);
        int y = body.optInt("y", -1);
        int endX = body.optInt("endX", -1);
        int endY = body.optInt("endY", -1);
        int durationMs = body.optInt("durationMs", 0);
        String direction = body.optString("direction", "");

        if ("wait".equals(action)) {
            int dur = clampDelayMs(durationMs > 0 ? durationMs : body.optInt("delay_ms", body.optInt("wait_ms", 0)));
            if (dur > 0) {
                try {
                    Thread.sleep(dur);
                } catch (InterruptedException ie) {
                    Thread.currentThread().interrupt();
                    return new ActOutcome(500, new JSONObject().put("ok", false).put("action", "wait").put("error", "interrupted"));
                }
            }
            return new ActOutcome(200, new JSONObject().put("ok", true).put("action", "wait").put("durationMs", dur));
        }

        if ("keyevent".equals(action)) {
            if (value.trim().isEmpty()) {
                return new ActOutcome(400, new JSONObject().put("ok", false).put("error", "keyevent requires value (e.g. ENTER, BACK, DEL)"));
            }
            if (!ShizukuHelper.hasPermission()) {
                return new ActOutcome(403, new JSONObject().put("ok", false).put("error", "keyevent requires Shizuku permission"));
            }
            JSONObject shRes = ShizukuHelper.exec(new String[]{"input", "keyevent", value.trim()}, "", 10_000);
            boolean ok = shRes.optInt("exitCode", -1) == 0;
            return new ActOutcome(ok ? 200 : 500, new JSONObject().put("ok", ok).put("action", "keyevent").put("value", value.trim()).put("via", "shizuku"));
        }

        LocalMcpAccessibilityService svc = LocalMcpAccessibilityService.getInstance();
        if (svc != null) {
            JSONObject res = svc.performUiAction(action, name, automationId, controlType, value, x, y, endX, endY, durationMs, direction);
            int status = res.optBoolean("ok", false) ? 200 : 400;
            return new ActOutcome(status, res);
        }

        // Shizuku fallback for coordinate/global actions when Accessibility is unavailable
        if (ShizukuHelper.hasPermission()) {
            if ("click".equals(action) && x >= 0 && y >= 0) {
                JSONObject shRes = ShizukuHelper.exec(new String[]{"input", "tap", String.valueOf(x), String.valueOf(y)}, "", 10_000);
                boolean ok = shRes.optInt("exitCode", -1) == 0;
                return new ActOutcome(ok ? 200 : 500, new JSONObject().put("ok", ok).put("action", "click").put("x", x).put("y", y).put("via", "shizuku"));
            }
            if ("swipe".equals(action) && x >= 0 && y >= 0 && endX >= 0 && endY >= 0) {
                int dur = durationMs > 0 ? Math.max(50, Math.min(3000, durationMs)) : 320;
                JSONObject shRes = ShizukuHelper.exec(new String[]{"input", "swipe", String.valueOf(x), String.valueOf(y), String.valueOf(endX), String.valueOf(endY), String.valueOf(dur)}, "", 10_000);
                boolean ok = shRes.optInt("exitCode", -1) == 0;
                return new ActOutcome(ok ? 200 : 500, new JSONObject().put("ok", ok).put("action", "swipe").put("x", x).put("y", y).put("endX", endX).put("endY", endY).put("via", "shizuku"));
            }
            if ("back".equals(action) || "close".equals(action)) {
                JSONObject shRes = ShizukuHelper.exec(new String[]{"input", "keyevent", "KEYCODE_BACK"}, "", 10_000);
                boolean ok = shRes.optInt("exitCode", -1) == 0;
                return new ActOutcome(ok ? 200 : 500, new JSONObject().put("ok", ok).put("action", "back").put("via", "shizuku"));
            }
            if ("home".equals(action) || "minimize".equals(action)) {
                JSONObject shRes = ShizukuHelper.exec(new String[]{"input", "keyevent", "KEYCODE_HOME"}, "", 10_000);
                boolean ok = shRes.optInt("exitCode", -1) == 0;
                return new ActOutcome(ok ? 200 : 500, new JSONObject().put("ok", ok).put("action", "home").put("via", "shizuku"));
            }
        }

        return new ActOutcome(503, new JSONObject().put("ok", false).put("error", "LocalMCP Accessibility Service is not enabled"));
    }

    private void handleAudioCapture(OutputStream output, JSONObject body, int durSec) throws Exception {
        String source = body.optString("source", "auto");
        int sampleRate = Math.max(8000, Math.min(48000, body.optInt("sampleRate", 16000)));
        try {
            AudioCaptureHelper.CaptureResult res = AudioCaptureHelper.captureWav(context, source, durSec, sampleRate);
            Map<String, String> extraHeaders = new HashMap<>();
            extraHeaders.put("X-Audio-Source", res.source);
            extraHeaders.put("X-Audio-Sample-Rate", String.valueOf(res.sampleRate));
            extraHeaders.put("X-Audio-Duration-Ms", String.valueOf(res.durationMs));
            extraHeaders.put("X-Audio-Peak-Db", String.format(Locale.US, "%.1f", res.peakDb));
            writeBytesWithHeaders(output, 200, "audio/wav", res.wavBytes, extraHeaders);
        } catch (SecurityException e) {
            writeJson(output, 403, new JSONObject().put("error", String.valueOf(e.getMessage())));
        } catch (IllegalArgumentException | UnsupportedOperationException e) {
            writeJson(output, 400, new JSONObject().put("error", String.valueOf(e.getMessage())));
        } catch (Exception e) {
            writeJson(output, 500, new JSONObject().put("error", String.valueOf(e.getMessage())));
        }
    }

    private byte[] readUntilHeaderEnd(BufferedInputStream input) throws IOException {
        ByteArrayOutputStream buf = new ByteArrayOutputStream();
        int state = 0;
        while (buf.size() < 32 * 1024) {
            int b = input.read();
            if (b == -1) return null;
            buf.write(b);
            if (state == 0 && b == '\r') state = 1;
            else if (state == 1 && b == '\n') state = 2;
            else if (state == 2 && b == '\r') state = 3;
            else if (state == 3 && b == '\n') return buf.toByteArray();
            else state = (b == '\r') ? 1 : 0;
        }
        return null;
    }

    private byte[] readExact(BufferedInputStream input, int len) throws IOException {
        byte[] out = new byte[len];
        int off = 0;
        while (off < len) {
            int n = input.read(out, off, len - off);
            if (n <= 0) break;
            off += n;
        }
        if (off == len) return out;
        byte[] trimmed = new byte[off];
        System.arraycopy(out, 0, trimmed, 0, off);
        return trimmed;
    }

    private void writeJson(OutputStream output, int status, JSONObject json) throws IOException {
        writeBytes(output, status, "application/json; charset=utf-8", json.toString().getBytes(StandardCharsets.UTF_8));
    }

    private void writeBytes(OutputStream output, int status, String contentType, byte[] data) throws IOException {
        writeBytesWithHeaders(output, status, contentType, data, null);
    }

    private void writeBytesWithHeaders(OutputStream output, int status, String contentType, byte[] data, Map<String, String> extraHeaders) throws IOException {
        String reason = switch (status) {
            case 200 -> "OK";
            case 400 -> "Bad Request";
            case 401 -> "Unauthorized";
            case 403 -> "Forbidden";
            case 404 -> "Not Found";
            case 503 -> "Service Unavailable";
            default -> "Error";
        };
        StringBuilder sb = new StringBuilder();
        sb.append("HTTP/1.1 ").append(status).append(" ").append(reason).append("\r\n");
        sb.append("Content-Type: ").append(contentType).append("\r\n");
        sb.append("Content-Length: ").append(data.length).append("\r\n");
        if (extraHeaders != null) {
            for (Map.Entry<String, String> e : extraHeaders.entrySet()) {
                sb.append(e.getKey()).append(": ").append(e.getValue()).append("\r\n");
            }
        }
        sb.append("Connection: close\r\n\r\n");
        output.write(sb.toString().getBytes(StandardCharsets.ISO_8859_1));
        output.write(data);
        output.flush();
    }
}
