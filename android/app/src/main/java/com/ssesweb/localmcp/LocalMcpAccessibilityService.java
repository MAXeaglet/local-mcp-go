package com.ssesweb.localmcp;

import android.accessibilityservice.AccessibilityService;
import android.accessibilityservice.GestureDescription;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.graphics.Bitmap;
import android.graphics.Path;
import android.graphics.Rect;
import android.os.Build;
import android.os.Bundle;
import android.util.DisplayMetrics;
import android.view.Display;
import android.view.WindowManager;
import android.view.accessibility.AccessibilityEvent;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityWindowInfo;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;

public class LocalMcpAccessibilityService extends AccessibilityService {
    private static volatile LocalMcpAccessibilityService instance;

    public static LocalMcpAccessibilityService getInstance() {
        return instance;
    }

    @Override
    protected void onServiceConnected() {
        super.onServiceConnected();
        instance = this;
        // Keep-alive watchdog: ensure LocalMcpService is running if user hasn't explicitly stopped it.
        if (LocalMcpService.shouldAutoStart(this) && !LocalMcpService.isRunning()) {
            try {
                Intent svc = new Intent(this, LocalMcpService.class).setAction(LocalMcpService.ACTION_START);
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    startForegroundService(svc);
                } else {
                    startService(svc);
                }
            } catch (Exception ignored) {}
        }
    }

    @Override
    public void onAccessibilityEvent(AccessibilityEvent event) {
        // On-demand inspection via AndroidBridgeServer.
    }

    @Override
    public void onInterrupt() {}

    @Override
    public void onDestroy() {
        if (instance == this) {
            instance = null;
        }
        super.onDestroy();
    }

    public Bitmap captureScreenshotBitmap() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return null;
        CountDownLatch latch = new CountDownLatch(1);
        AtomicReference<Bitmap> ref = new AtomicReference<>(null);
        takeScreenshot(
            Display.DEFAULT_DISPLAY,
            getMainExecutor(),
            new TakeScreenshotCallback() {
                @Override
                public void onSuccess(ScreenshotResult result) {
                    try {
                        Bitmap hw = Bitmap.wrapHardwareBuffer(result.getHardwareBuffer(), result.getColorSpace());
                        result.getHardwareBuffer().close();
                        if (hw != null) {
                            Bitmap sw = hw.copy(Bitmap.Config.ARGB_8888, false);
                            hw.recycle();
                            ref.set(sw);
                        }
                    } catch (Exception ignored) {}
                    latch.countDown();
                }

                @Override
                public void onFailure(int errorCode) {
                    latch.countDown();
                }
            }
        );
        try {
            latch.await(10, TimeUnit.SECONDS);
        } catch (InterruptedException ignored) {}
        return ref.get();
    }

    public byte[] captureScreenshotPng() {
        Bitmap bmp = captureScreenshotBitmap();
        if (bmp == null) return null;
        try {
            ByteArrayOutputStream baos = new ByteArrayOutputStream();
            bmp.compress(Bitmap.CompressFormat.PNG, 95, baos);
            return baos.toByteArray();
        } finally {
            bmp.recycle();
        }
    }

    public int[] getScreenSize() {
        DisplayMetrics dm = new DisplayMetrics();
        WindowManager wm = (WindowManager) getSystemService(Context.WINDOW_SERVICE);
        if (wm != null && wm.getDefaultDisplay() != null) {
            wm.getDefaultDisplay().getRealMetrics(dm);
        } else {
            dm = getResources().getDisplayMetrics();
        }
        return new int[]{Math.max(1, dm.widthPixels), Math.max(1, dm.heightPixels)};
    }

    public String getFocusedWindowTitle() {
        List<AccessibilityWindowInfo> winList = getWindows();
        if (winList != null) {
            for (AccessibilityWindowInfo w : winList) {
                if (w.isFocused() && w.getTitle() != null) {
                    return w.getTitle().toString();
                }
            }
        }
        return "";
    }

    public JSONObject captureUiElementsSummary(int screenW, int screenH) throws Exception {
        AccessibilityNodeInfo root = getRootInActiveWindow();
        if (root == null) {
            return new JSONObject().put("ok", false).put("error", "no active window");
        }
        if (screenW <= 0 || screenH <= 0) {
            int[] sz = getScreenSize();
            screenW = sz[0];
            screenH = sz[1];
        }
        List<JSONObject> collected = new ArrayList<>();
        walkNodes(root, 0, "interactive", "", "", 32, 220, false, screenW, screenH, collected);
        collected.sort(Comparator
            .comparingInt((JSONObject o) -> {
                JSONObject b = o.optJSONObject("bounds");
                return b != null ? b.optInt("y", 0) / 24 : 0;
            })
            .thenComparingInt(o -> {
                JSONObject b = o.optJSONObject("bounds");
                return b != null ? b.optInt("x", 0) : 0;
            }));
        JSONArray arr = new JSONArray();
        for (JSONObject item : collected) {
            arr.put(item);
        }
        String pkg = root.getPackageName() != null ? root.getPackageName().toString() : "";
        return new JSONObject()
            .put("ok", true)
            .put("package", pkg)
            .put("windowTitle", getFocusedWindowTitle())
            .put("count", arr.length())
            .put("elements", arr);
    }

    public JSONObject inspectUi(
        String mode,
        String appFilter,
        String queryFilter,
        String controlTypeFilter,
        int maxDepth,
        int maxNodes,
        boolean includeEmpty
    ) throws Exception {
        String appF = safeLower(appFilter);
        String qF = safeLower(queryFilter);
        String ctF = safeLower(controlTypeFilter);

        if ("windows".equals(mode)) {
            JSONArray arr = new JSONArray();
            List<AccessibilityWindowInfo> winList = getWindows();
            if (winList != null) {
                for (AccessibilityWindowInfo w : winList) {
                    AccessibilityNodeInfo root = w.getRoot();
                    String pkg = root != null && root.getPackageName() != null ? root.getPackageName().toString() : "";
                    String title = w.getTitle() != null ? w.getTitle().toString() : "";
                    if (!appF.isEmpty() && !pkg.toLowerCase(Locale.ROOT).contains(appF)) continue;
                    Rect bounds = new Rect();
                    w.getBoundsInScreen(bounds);
                    arr.put(new JSONObject()
                        .put("hwnd", w.getId())
                        .put("process", pkg)
                        .put("title", title)
                        .put("isFocused", w.isFocused())
                        .put("bounds", rectToJson(bounds)));
                }
            }
            return new JSONObject()
                .put("ok", true)
                .put("mode", "windows")
                .put("count", arr.length())
                .put("windows", arr);
        }

        AccessibilityNodeInfo root = getRootInActiveWindow();
        if (root == null) {
            return new JSONObject().put("ok", false).put("error", "no active window");
        }

        int[] sz = getScreenSize();
        List<JSONObject> collected = new ArrayList<>();
        walkNodes(root, 0, mode, qF, ctF, maxDepth, maxNodes, includeEmpty, sz[0], sz[1], collected);
        JSONArray nodes = new JSONArray();
        for (JSONObject item : collected) {
            nodes.put(item);
        }
        String pkg = root.getPackageName() != null ? root.getPackageName().toString() : "";
        return new JSONObject()
            .put("ok", true)
            .put("mode", mode)
            .put("package", pkg)
            .put("windowTitle", getFocusedWindowTitle())
            .put("screenWidth", sz[0])
            .put("screenHeight", sz[1])
            .put("count", nodes.length())
            .put("nodes", nodes);
    }

    private void walkNodes(
        AccessibilityNodeInfo node,
        int depth,
        String mode,
        String qF,
        String ctF,
        int maxDepth,
        int maxNodes,
        boolean includeEmpty,
        int screenW,
        int screenH,
        List<JSONObject> out
    ) throws Exception {
        if (out.size() >= maxNodes || depth > maxDepth) return;
        String text = node.getText() != null ? node.getText().toString().trim() : "";
        String desc = node.getContentDescription() != null ? node.getContentDescription().toString().trim() : "";
        String hint = (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && node.getHintText() != null)
            ? node.getHintText().toString().trim() : "";
        String viewId = node.getViewIdResourceName() != null ? node.getViewIdResourceName() : "";
        String cls = node.getClassName() != null ? node.getClassName().toString() : "";
        String name = !text.isEmpty() ? text : (!desc.isEmpty() ? desc : hint);

        boolean clickable = node.isClickable();
        boolean longClickable = node.isLongClickable();
        boolean editable = node.isEditable();
        boolean scrollable = node.isScrollable();
        boolean checkable = node.isCheckable();
        boolean interactive = clickable || longClickable || editable || scrollable || checkable;

        Rect bounds = new Rect();
        node.getBoundsInScreen(bounds);
        boolean validBounds = bounds.width() > 0 && bounds.height() > 0
            && bounds.right > 0 && bounds.bottom > 0
            && bounds.left < screenW && bounds.top < screenH;

        boolean hasContent = !name.isEmpty() || !viewId.isEmpty();
        boolean isMeaningful = hasContent || interactive;

        boolean matchesQuery = qF.isEmpty()
            || text.toLowerCase(Locale.ROOT).contains(qF)
            || desc.toLowerCase(Locale.ROOT).contains(qF)
            || hint.toLowerCase(Locale.ROOT).contains(qF)
            || viewId.toLowerCase(Locale.ROOT).contains(qF);
        boolean matchesType = ctF.isEmpty() || cls.toLowerCase(Locale.ROOT).contains(ctF);

        boolean shouldEmit;
        if ("interactive".equals(mode)) {
            shouldEmit = validBounds && (interactive || !name.isEmpty());
        } else if ("find".equals(mode)) {
            shouldEmit = validBounds && matchesQuery && matchesType && isMeaningful;
        } else {
            // tree mode: skip empty non-interactive layout wrappers by default so WebView/deep trees don't exhaust maxNodes
            shouldEmit = matchesQuery && matchesType && (includeEmpty || (validBounds && isMeaningful));
        }

        if (shouldEmit) {
            int dot = cls.lastIndexOf('.');
            String shortCls = dot >= 0 ? cls.substring(dot + 1) : cls;
            JSONObject obj = new JSONObject()
                .put("depth", depth)
                .put("name", name)
                .put("text", text)
                .put("contentDesc", desc)
                .put("automationId", viewId)
                .put("controlType", shortCls)
                .put("clickable", clickable)
                .put("editable", editable)
                .put("enabled", node.isEnabled())
                .put("bounds", rectToJson(bounds))
                .put("center", new JSONObject().put("x", bounds.centerX()).put("y", bounds.centerY()));
            if (!hint.isEmpty()) obj.put("hint", hint);
            if (longClickable) obj.put("longClickable", true);
            if (scrollable) obj.put("scrollable", true);
            if (checkable) {
                obj.put("checkable", true);
                obj.put("checked", node.isChecked());
            }
            if (node.isFocused()) obj.put("focused", true);
            if (node.isSelected()) obj.put("selected", true);
            out.add(obj);
        }

        int childCount = node.getChildCount();
        for (int i = 0; i < childCount && out.size() < maxNodes; i++) {
            AccessibilityNodeInfo child = node.getChild(i);
            if (child != null) {
                walkNodes(child, depth + 1, mode, qF, ctF, maxDepth, maxNodes, includeEmpty, screenW, screenH, out);
            }
        }
    }

    public JSONObject performUiAction(
        String action,
        String name,
        String automationId,
        String controlType,
        String value,
        int x,
        int y,
        int endX,
        int endY,
        int durationMs,
        String direction
    ) throws Exception {
        String act = safeLower(action);
        if ("close".equals(act) || "back".equals(act)) {
            return new JSONObject().put("ok", performGlobalAction(GLOBAL_ACTION_BACK)).put("action", "back");
        }
        if ("minimize".equals(act) || "home".equals(act)) {
            return new JSONObject().put("ok", performGlobalAction(GLOBAL_ACTION_HOME)).put("action", "home");
        }
        if ("recents".equals(act)) {
            return new JSONObject().put("ok", performGlobalAction(GLOBAL_ACTION_RECENTS)).put("action", "recents");
        }
        if ("notifications".equals(act)) {
            return new JSONObject().put("ok", performGlobalAction(GLOBAL_ACTION_NOTIFICATIONS)).put("action", "notifications");
        }
        if ("swipe".equals(act) || "scroll".equals(act)) {
            int[] sz = getScreenSize();
            int w = sz[0], h = sz[1];
            int sx = x, sy = y, ex = endX, ey = endY;
            String dir = safeLower(direction);
            if (dir.isEmpty() && value != null) dir = safeLower(value);
            if (sx < 0 || sy < 0 || ex < 0 || ey < 0) {
                switch (dir) {
                    case "down":
                        // swipe finger down to scroll content up
                        sx = w / 2; sy = (int) (h * 0.25); ex = w / 2; ey = (int) (h * 0.78);
                        break;
                    case "left":
                        sx = (int) (w * 0.80); sy = h / 2; ex = (int) (w * 0.20); ey = h / 2;
                        break;
                    case "right":
                        sx = (int) (w * 0.20); sy = h / 2; ex = (int) (w * 0.80); ey = h / 2;
                        break;
                    case "up":
                    default:
                        // swipe finger up to scroll content down
                        sx = w / 2; sy = (int) (h * 0.78); ex = w / 2; ey = (int) (h * 0.25);
                        break;
                }
            }
            int dur = durationMs > 0 ? Math.max(50, Math.min(3000, durationMs)) : 320;
            boolean ok = swipeCoordinates(sx, sy, ex, ey, dur);
            return new JSONObject()
                .put("ok", ok)
                .put("action", act)
                .put("x", sx).put("y", sy)
                .put("endX", ex).put("endY", ey)
                .put("durationMs", dur);
        }
        if ("click".equals(act) && x >= 0 && y >= 0 && safeLower(name).isEmpty() && safeLower(automationId).isEmpty()) {
            boolean ok = tapCoordinate(x, y, 60L);
            return new JSONObject().put("ok", ok).put("action", "click").put("x", x).put("y", y);
        }
        if ("long_click".equals(act) && x >= 0 && y >= 0 && safeLower(name).isEmpty() && safeLower(automationId).isEmpty()) {
            int dur = durationMs > 0 ? Math.max(300, Math.min(3000, durationMs)) : 650;
            boolean ok = tapCoordinate(x, y, dur);
            return new JSONObject().put("ok", ok).put("action", "long_click").put("x", x).put("y", y).put("durationMs", dur);
        }

        AccessibilityNodeInfo root = getRootInActiveWindow();
        if (root == null) {
            return new JSONObject().put("ok", false).put("error", "no active window");
        }
        AccessibilityNodeInfo target = findMatchingNode(root, safeLower(name), safeLower(automationId), safeLower(controlType));
        if (target == null) {
            return new JSONObject().put("ok", false).put("error", "matching node not found");
        }

        boolean ok;
        switch (act) {
            case "click":
            case "invoke":
            case "toggle":
            case "select":
                AccessibilityNodeInfo cur = target;
                boolean clicked = false;
                while (cur != null && !clicked) {
                    if (cur.isClickable()) {
                        clicked = cur.performAction(AccessibilityNodeInfo.ACTION_CLICK);
                    }
                    cur = cur.getParent();
                }
                if (!clicked) {
                    Rect r = new Rect();
                    target.getBoundsInScreen(r);
                    clicked = tapCoordinate(r.exactCenterX(), r.exactCenterY(), 60L);
                }
                ok = clicked;
                break;
            case "long_click":
                ok = target.performAction(AccessibilityNodeInfo.ACTION_LONG_CLICK);
                if (!ok) {
                    Rect r = new Rect();
                    target.getBoundsInScreen(r);
                    ok = tapCoordinate(r.exactCenterX(), r.exactCenterY(), 650L);
                }
                break;
            case "set_value":
                String textVal = value == null ? "" : value;
                Bundle args = new Bundle();
                args.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, textVal);
                target.performAction(AccessibilityNodeInfo.ACTION_FOCUS);
                ok = target.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args);
                if (!ok) {
                    // Fallback for WebView / custom inputs: tap to focus, copy to clipboard, paste
                    Rect r = new Rect();
                    target.getBoundsInScreen(r);
                    tapCoordinate(r.exactCenterX(), r.exactCenterY(), 60L);
                    ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
                    if (cm != null) {
                        cm.setPrimaryClip(ClipData.newPlainText("localmcp", textVal));
                        ok = target.performAction(AccessibilityNodeInfo.ACTION_PASTE);
                    }
                }
                break;
            case "focus":
                ok = target.performAction(AccessibilityNodeInfo.ACTION_FOCUS);
                break;
            default:
                return new JSONObject().put("ok", false).put("error", "unsupported action: " + action);
        }
        return new JSONObject().put("ok", ok).put("action", act);
    }

    private AccessibilityNodeInfo findMatchingNode(
        AccessibilityNodeInfo node,
        String nameF,
        String idF,
        String typeF
    ) {
        String text = node.getText() != null ? node.getText().toString().toLowerCase(Locale.ROOT) : "";
        String desc = node.getContentDescription() != null ? node.getContentDescription().toString().toLowerCase(Locale.ROOT) : "";
        String hint = (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && node.getHintText() != null)
            ? node.getHintText().toString().toLowerCase(Locale.ROOT) : "";
        String viewId = node.getViewIdResourceName() != null ? node.getViewIdResourceName().toLowerCase(Locale.ROOT) : "";
        String cls = node.getClassName() != null ? node.getClassName().toString().toLowerCase(Locale.ROOT) : "";

        boolean matchName = nameF.isEmpty() || text.contains(nameF) || desc.contains(nameF) || hint.contains(nameF);
        boolean matchId = idF.isEmpty() || viewId.contains(idF);
        boolean matchType = typeF.isEmpty() || cls.contains(typeF);

        if ((!nameF.isEmpty() || !idF.isEmpty()) && matchName && matchId && matchType) {
            return node;
        }
        int childCount = node.getChildCount();
        for (int i = 0; i < childCount; i++) {
            AccessibilityNodeInfo child = node.getChild(i);
            if (child != null) {
                AccessibilityNodeInfo found = findMatchingNode(child, nameF, idF, typeF);
                if (found != null) return found;
            }
        }
        return null;
    }

    private boolean tapCoordinate(float x, float y, long durationMs) {
        Path path = new Path();
        path.moveTo(x, y);
        return dispatchPathGesture(path, durationMs);
    }

    private boolean swipeCoordinates(float x1, float y1, float x2, float y2, long durationMs) {
        Path path = new Path();
        path.moveTo(x1, y1);
        path.lineTo(x2, y2);
        return dispatchPathGesture(path, durationMs);
    }

    private boolean dispatchPathGesture(Path path, long durationMs) {
        GestureDescription.StrokeDescription stroke = new GestureDescription.StrokeDescription(path, 0L, Math.max(1L, durationMs));
        GestureDescription gesture = new GestureDescription.Builder().addStroke(stroke).build();
        CountDownLatch latch = new CountDownLatch(1);
        AtomicBoolean done = new AtomicBoolean(false);
        boolean dispatched = dispatchGesture(
            gesture,
            new GestureResultCallback() {
                @Override
                public void onCompleted(GestureDescription gestureDescription) {
                    done.set(true);
                    latch.countDown();
                }

                @Override
                public void onCancelled(GestureDescription gestureDescription) {
                    latch.countDown();
                }
            },
            null
        );
        if (!dispatched) return false;
        try {
            latch.await(Math.max(3000L, durationMs + 2000L), TimeUnit.MILLISECONDS);
        } catch (InterruptedException ignored) {}
        return done.get();
    }

    private static String safeLower(String s) {
        return s == null ? "" : s.trim().toLowerCase(Locale.ROOT);
    }

    private static JSONObject rectToJson(Rect r) throws Exception {
        return new JSONObject()
            .put("x", r.left)
            .put("y", r.top)
            .put("width", r.width())
            .put("height", r.height());
    }
}
