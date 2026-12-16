package com.ssesweb.localmcp;

import android.annotation.SuppressLint;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.graphics.PixelFormat;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.util.DisplayMetrics;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.widget.LinearLayout;
import android.widget.TextView;
import java.util.Locale;

public class FloatingOverlayManager {
    private static final String PREFS_NAME = "localmcp_prefs";
    private static final String KEY_OVERLAY_ENABLED = "overlay_enabled";
    private static final String KEY_OVERLAY_X = "overlay_x";
    private static final String KEY_OVERLAY_Y = "overlay_y";

    private final Context context;
    private final WindowManager windowManager;
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final boolean isZh;

    private View rootView;
    private WindowManager.LayoutParams layoutParams;
    private View statusDot;
    private TextView pillLabel;
    private LinearLayout expandedPanel;
    private TextView detailText;
    private TextView toggleSvcBtn;
    private boolean expanded = false;
    private volatile boolean showing = false;

    public FloatingOverlayManager(Context context) {
        this.context = context.getApplicationContext();
        this.windowManager = (WindowManager) this.context.getSystemService(Context.WINDOW_SERVICE);
        this.isZh = Locale.getDefault().getLanguage().toLowerCase(Locale.ROOT).startsWith("zh");
    }

    public static boolean canDrawOverlays(Context ctx) {
        return Build.VERSION.SDK_INT < Build.VERSION_CODES.M || Settings.canDrawOverlays(ctx);
    }

    public static boolean isOverlayEnabledPref(Context ctx) {
        SharedPreferences sp = ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE);
        return sp.getBoolean(KEY_OVERLAY_ENABLED, false);
    }

    public static void setOverlayEnabledPref(Context ctx, boolean enabled) {
        ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            .edit()
            .putBoolean(KEY_OVERLAY_ENABLED, enabled)
            .apply();
    }

    public boolean isShowing() {
        return showing;
    }

    public void show() {
        mainHandler.post(this::showInternal);
    }

    public void hide() {
        mainHandler.post(this::hideInternal);
    }

    public void refresh() {
        mainHandler.post(this::refreshInternal);
    }

    @SuppressLint("ClickableViewAccessibility")
    private void showInternal() {
        if (showing || windowManager == null || !canDrawOverlays(context)) return;

        int type = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O
            ? WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
            : WindowManager.LayoutParams.TYPE_PHONE;

        DisplayMetrics dm = context.getResources().getDisplayMetrics();
        SharedPreferences sp = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE);
        int defaultX = Math.max(dp(8), dm.widthPixels - dp(96));
        int defaultY = Math.max(dp(80), dm.heightPixels / 4);
        int savedX = sp.getInt(KEY_OVERLAY_X, defaultX);
        int savedY = sp.getInt(KEY_OVERLAY_Y, defaultY);

        layoutParams = new WindowManager.LayoutParams(
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.WRAP_CONTENT,
            type,
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE
                | WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
            PixelFormat.TRANSLUCENT
        );
        layoutParams.gravity = Gravity.TOP | Gravity.START;
        layoutParams.x = Math.max(0, Math.min(dm.widthPixels - dp(48), savedX));
        layoutParams.y = Math.max(dp(24), Math.min(dm.heightPixels - dp(64), savedY));

        LinearLayout container = new LinearLayout(context);
        container.setOrientation(LinearLayout.VERTICAL);

        // Compact floating pill
        LinearLayout pill = new LinearLayout(context);
        pill.setOrientation(LinearLayout.HORIZONTAL);
        pill.setGravity(Gravity.CENTER_VERTICAL);
        pill.setPadding(dp(10), dp(6), dp(11), dp(6));
        pill.setElevation(dp(6));
        GradientDrawable pillBg = new GradientDrawable();
        pillBg.setColor(Color.parseColor("#E80F141F"));
        pillBg.setCornerRadius(dp(18));
        pillBg.setStroke(Math.max(1, dp(1)), Color.parseColor("#334155"));
        pill.setBackground(pillBg);

        statusDot = new View(context);
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(8), dp(8));
        dotLp.rightMargin = dp(6);
        statusDot.setLayoutParams(dotLp);

        pillLabel = new TextView(context);
        pillLabel.setText("MCP");
        pillLabel.setTextColor(Color.parseColor("#F1F5F9"));
        pillLabel.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        pillLabel.setTypeface(Typeface.DEFAULT_BOLD);
        pillLabel.setSingleLine(true);

        pill.addView(statusDot);
        pill.addView(pillLabel);

        // Expanded quick control card
        expandedPanel = new LinearLayout(context);
        expandedPanel.setOrientation(LinearLayout.VERTICAL);
        expandedPanel.setPadding(dp(10), dp(8), dp(10), dp(8));
        expandedPanel.setElevation(dp(6));
        GradientDrawable panelBg = new GradientDrawable();
        panelBg.setColor(Color.parseColor("#F20F141F"));
        panelBg.setCornerRadius(dp(12));
        panelBg.setStroke(Math.max(1, dp(1)), Color.parseColor("#334155"));
        expandedPanel.setBackground(panelBg);
        LinearLayout.LayoutParams panelLp = new LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        );
        panelLp.topMargin = dp(6);
        expandedPanel.setLayoutParams(panelLp);
        expandedPanel.setVisibility(View.GONE);

        detailText = new TextView(context);
        detailText.setTextColor(Color.parseColor("#CBD5E1"));
        detailText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        detailText.setPadding(0, 0, 0, dp(6));

        LinearLayout btnRow = new LinearLayout(context);
        btnRow.setOrientation(LinearLayout.HORIZONTAL);
        btnRow.setGravity(Gravity.CENTER_VERTICAL);

        TextView openBtn = makePanelButton(isZh ? "打开" : "Open", "#161D2B", "#334155", "#E2E8F0", () -> {
            collapse();
            Intent open = new Intent(context, MainActivity.class);
            open.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
            context.startActivity(open);
        });

        toggleSvcBtn = makePanelButton(isZh ? "停止" : "Stop", "#2A151B", "#5B2330", "#FCA5A5", () -> {
            Intent intent = new Intent(context, LocalMcpService.class)
                .setAction(LocalMcpService.isRunning() ? LocalMcpService.ACTION_STOP : LocalMcpService.ACTION_START);
            if (!LocalMcpService.isRunning() && Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent);
            } else {
                context.startService(intent);
            }
            collapse();
        });

        TextView hideBtn = makePanelButton(isZh ? "隐藏" : "Hide", "#161D2B", "#334155", "#94A3B8", () -> {
            setOverlayEnabledPref(context, false);
            hideInternal();
        });

        btnRow.addView(openBtn);
        btnRow.addView(toggleSvcBtn);
        btnRow.addView(hideBtn);

        expandedPanel.addView(detailText);
        expandedPanel.addView(btnRow);

        container.addView(pill);
        container.addView(expandedPanel);

        // Drag + tap handler on pill
        final int touchSlop = dp(6);
        final int[] startPos = new int[2];
        final float[] startTouch = new float[2];
        final boolean[] dragging = new boolean[1];

        pill.setOnTouchListener((v, event) -> {
            if (layoutParams == null || rootView == null) return false;
            switch (event.getAction()) {
                case MotionEvent.ACTION_DOWN:
                    startPos[0] = layoutParams.x;
                    startPos[1] = layoutParams.y;
                    startTouch[0] = event.getRawX();
                    startTouch[1] = event.getRawY();
                    dragging[0] = false;
                    return true;
                case MotionEvent.ACTION_MOVE:
                    float dx = event.getRawX() - startTouch[0];
                    float dy = event.getRawY() - startTouch[1];
                    if (!dragging[0] && (Math.abs(dx) > touchSlop || Math.abs(dy) > touchSlop)) {
                        dragging[0] = true;
                        if (expanded) collapse();
                    }
                    if (dragging[0]) {
                        DisplayMetrics curDm = context.getResources().getDisplayMetrics();
                        layoutParams.x = Math.max(0, Math.min(curDm.widthPixels - v.getWidth(), startPos[0] + Math.round(dx)));
                        layoutParams.y = Math.max(dp(20), Math.min(curDm.heightPixels - v.getHeight() - dp(20), startPos[1] + Math.round(dy)));
                        try {
                            windowManager.updateViewLayout(rootView, layoutParams);
                        } catch (Exception ignored) {}
                    }
                    return true;
                case MotionEvent.ACTION_UP:
                    if (!dragging[0]) {
                        toggleExpanded();
                    } else {
                        // Snap to nearest horizontal edge
                        DisplayMetrics curDm = context.getResources().getDisplayMetrics();
                        int centerX = layoutParams.x + v.getWidth() / 2;
                        layoutParams.x = centerX < curDm.widthPixels / 2
                            ? dp(8)
                            : Math.max(dp(8), curDm.widthPixels - v.getWidth() - dp(8));
                        try {
                            windowManager.updateViewLayout(rootView, layoutParams);
                        } catch (Exception ignored) {}
                        context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                            .edit()
                            .putInt(KEY_OVERLAY_X, layoutParams.x)
                            .putInt(KEY_OVERLAY_Y, layoutParams.y)
                            .apply();
                    }
                    return true;
                default:
                    return false;
            }
        });

        try {
            windowManager.addView(container, layoutParams);
            rootView = container;
            showing = true;
            expanded = false;
            refreshInternal();
        } catch (Exception ignored) {
            rootView = null;
            showing = false;
        }
    }

    private void hideInternal() {
        if (!showing || rootView == null || windowManager == null) return;
        try {
            windowManager.removeView(rootView);
        } catch (Exception ignored) {}
        rootView = null;
        showing = false;
        expanded = false;
    }

    private void toggleExpanded() {
        if (expandedPanel == null) return;
        expanded = !expanded;
        expandedPanel.setVisibility(expanded ? View.VISIBLE : View.GONE);
        refreshInternal();
    }

    private void collapse() {
        expanded = false;
        if (expandedPanel != null) {
            expandedPanel.setVisibility(View.GONE);
        }
    }

    private void refreshInternal() {
        if (!showing || statusDot == null || pillLabel == null) return;
        boolean running = LocalMcpService.isRunning();
        String err = LocalMcpService.getLastError();
        boolean a11yOn = LocalMcpAccessibilityService.getInstance() != null;
        boolean shizukuOn = ShizukuHelper.hasPermission();

        GradientDrawable dot = new GradientDrawable();
        dot.setShape(GradientDrawable.OVAL);
        if (running) {
            dot.setColor(Color.parseColor("#22C55E"));
            pillLabel.setText("MCP");
        } else if (!err.isEmpty()) {
            dot.setColor(Color.parseColor("#EF4444"));
            pillLabel.setText("MCP!");
        } else {
            dot.setColor(Color.parseColor("#64748B"));
            pillLabel.setText("MCP");
        }
        statusDot.setBackground(dot);

        if (detailText != null) {
            String state = running
                ? (isZh ? "运行中 :" + LocalMcpService.DEFAULT_PORT : "Running :" + LocalMcpService.DEFAULT_PORT)
                : (isZh ? "已停止" : "Stopped");
            String badges = (a11yOn ? (isZh ? " · 无障碍" : " · A11y") : "")
                + (shizukuOn ? " · Shizuku" : "");
            detailText.setText(state + badges);
        }
        if (toggleSvcBtn != null) {
            if (running) {
                stylePanelButton(toggleSvcBtn, "#2A151B", "#5B2330", "#FCA5A5");
                toggleSvcBtn.setText(isZh ? "停止" : "Stop");
            } else {
                stylePanelButton(toggleSvcBtn, "#0F241B", "#1E4633", "#86EFAC");
                toggleSvcBtn.setText(isZh ? "启动" : "Start");
            }
        }
    }

    private TextView makePanelButton(String label, String fillHex, String strokeHex, String textHex, Runnable onClick) {
        TextView tv = new TextView(context);
        tv.setText(label);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        tv.setSingleLine(true);
        tv.setPadding(dp(10), dp(5), dp(10), dp(5));
        stylePanelButton(tv, fillHex, strokeHex, textHex);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        );
        lp.rightMargin = dp(6);
        tv.setLayoutParams(lp);
        tv.setOnClickListener(v -> onClick.run());
        return tv;
    }

    private void stylePanelButton(TextView tv, String fillHex, String strokeHex, String textHex) {
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(Color.parseColor(fillHex));
        bg.setCornerRadius(dp(8));
        bg.setStroke(Math.max(1, dp(1)), Color.parseColor(strokeHex));
        tv.setBackground(bg);
        tv.setTextColor(Color.parseColor(textHex));
    }

    private int dp(int v) {
        return Math.round(v * context.getResources().getDisplayMetrics().density);
    }
}
