package com.ssesweb.localmcp;

import android.accessibilityservice.AccessibilityService;
import android.accessibilityservice.GestureDescription;
import android.graphics.Bitmap;
import android.graphics.Path;
import android.graphics.Rect;
import android.os.Build;
import android.os.Bundle;
import android.view.Display;
import android.view.accessibility.AccessibilityEvent;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityWindowInfo;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.ByteArrayOutputStream;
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

    public byte[] captureScreenshotPng() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return null;
        CountDownLatch latch = new CountDownLatch(1);
        AtomicReference<byte[]> ref = new AtomicReference<>(null);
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
                            ByteArrayOutputStream baos = new ByteArrayOutputStream();
                            sw.compress(Bitmap.CompressFormat.PNG, 95, baos);
                            sw.recycle();
                            ref.set(baos.toByteArray());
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

    public JSONObject inspectUi(
        String mode,
        String appFilter,
        String queryFilter,
        String controlTypeFilter,
        int maxDepth,
        int maxNodes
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

        JSONArray nodes = new JSONArray();
        walkNodes(root, 0, mode, qF, ctF, maxDepth, maxNodes, nodes);
        String pkg = root.getPackageName() != null ? root.getPackageName().toString() : "";
        return new JSONObject()
            .put("ok", true)
            .put("mode", mode)
            .put("package", pkg)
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
        JSONArray nodes
    ) throws Exception {
        if (nodes.length() >= maxNodes || depth > maxDepth) return;
        String text = node.getText() != null ? node.getText().toString() : "";
        String desc = node.getContentDescription() != null ? node.getContentDescription().toString() : "";
        String viewId = node.getViewIdResourceName() != null ? node.getViewIdResourceName() : "";
        String cls = node.getClassName() != null ? node.getClassName().toString() : "";
        String name = !text.isEmpty() ? text : desc;

        boolean matchesQuery = qF.isEmpty()
            || text.toLowerCase(Locale.ROOT).contains(qF)
            || desc.toLowerCase(Locale.ROOT).contains(qF)
            || viewId.toLowerCase(Locale.ROOT).contains(qF);
        boolean matchesType = ctF.isEmpty() || cls.toLowerCase(Locale.ROOT).contains(ctF);

        if (matchesQuery && matchesType && (!"find".equals(mode) || !name.isEmpty() || !viewId.isEmpty())) {
            Rect bounds = new Rect();
            node.getBoundsInScreen(bounds);
            int dot = cls.lastIndexOf('.');
            String shortCls = dot >= 0 ? cls.substring(dot + 1) : cls;
            nodes.put(new JSONObject()
                .put("depth", depth)
                .put("name", name)
                .put("text", text)
                .put("contentDesc", desc)
                .put("automationId", viewId)
                .put("controlType", shortCls)
                .put("clickable", node.isClickable())
                .put("editable", node.isEditable())
                .put("enabled", node.isEnabled())
                .put("bounds", rectToJson(bounds)));
        }
        int childCount = node.getChildCount();
        for (int i = 0; i < childCount; i++) {
            AccessibilityNodeInfo child = node.getChild(i);
            if (child != null) {
                walkNodes(child, depth + 1, mode, qF, ctF, maxDepth, maxNodes, nodes);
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
        int y
    ) throws Exception {
        if ("close".equals(action)) {
            return new JSONObject().put("ok", performGlobalAction(GLOBAL_ACTION_BACK)).put("action", "back");
        }
        if ("minimize".equals(action)) {
            return new JSONObject().put("ok", performGlobalAction(GLOBAL_ACTION_HOME)).put("action", "home");
        }
        if ("click".equals(action) && x >= 0 && y >= 0 && safeLower(name).isEmpty() && safeLower(automationId).isEmpty()) {
            boolean ok = tapCoordinate(x, y);
            return new JSONObject().put("ok", ok).put("action", "click").put("x", x).put("y", y);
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
        switch (action) {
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
                    clicked = tapCoordinate(r.exactCenterX(), r.exactCenterY());
                }
                ok = clicked;
                break;
            case "set_value":
                Bundle args = new Bundle();
                args.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, value == null ? "" : value);
                target.performAction(AccessibilityNodeInfo.ACTION_FOCUS);
                ok = target.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args);
                break;
            case "focus":
                ok = target.performAction(AccessibilityNodeInfo.ACTION_FOCUS);
                break;
            default:
                return new JSONObject().put("ok", false).put("error", "unsupported action: " + action);
        }
        return new JSONObject().put("ok", ok).put("action", action);
    }

    private AccessibilityNodeInfo findMatchingNode(
        AccessibilityNodeInfo node,
        String nameF,
        String idF,
        String typeF
    ) {
        String text = node.getText() != null ? node.getText().toString().toLowerCase(Locale.ROOT) : "";
        String desc = node.getContentDescription() != null ? node.getContentDescription().toString().toLowerCase(Locale.ROOT) : "";
        String viewId = node.getViewIdResourceName() != null ? node.getViewIdResourceName().toLowerCase(Locale.ROOT) : "";
        String cls = node.getClassName() != null ? node.getClassName().toString().toLowerCase(Locale.ROOT) : "";

        boolean matchName = nameF.isEmpty() || text.contains(nameF) || desc.contains(nameF);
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

    private boolean tapCoordinate(float x, float y) {
        Path path = new Path();
        path.moveTo(x, y);
        GestureDescription.StrokeDescription stroke = new GestureDescription.StrokeDescription(path, 0L, 60L);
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
            latch.await(3, TimeUnit.SECONDS);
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
