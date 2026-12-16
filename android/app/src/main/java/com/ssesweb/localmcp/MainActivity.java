package com.ssesweb.localmcp;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.text.TextUtils;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

public class MainActivity extends Activity {
    private WebView webView;
    private TextView statusView;
    private Button toggleBtn;
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private String lastLoadedUrl = "";

    private final Runnable stateListener = () -> mainHandler.post(this::refreshUi);

    @SuppressLint("SetJavaScriptEnabled")
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(Color.parseColor("#0B0F17"));
        root.setLayoutParams(new ViewGroup.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT
        ));

        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setBackgroundColor(Color.parseColor("#111827"));
        int hPad = dp(12);
        int vPad = dp(8);
        topBar.setPadding(hPad, vPad, hPad, vPad);

        statusView = new TextView(this);
        statusView.setText("LocalMCP: Starting...");
        statusView.setTextColor(Color.parseColor("#E2E8F0"));
        statusView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f);
        statusView.setSingleLine(true);
        statusView.setEllipsize(TextUtils.TruncateAt.END);
        statusView.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        toggleBtn = makeBarButton("Stop", () -> {
            if (LocalMcpService.isRunning()) {
                startService(new Intent(this, LocalMcpService.class).setAction(LocalMcpService.ACTION_STOP));
            } else {
                startMcpService();
            }
        });
        Button storageBtn = makeBarButton("Storage", this::openStorageSettings);
        Button a11yBtn = makeBarButton("UI Access", () ->
            startActivity(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)));
        Button reloadBtn = makeBarButton("Reload", () -> {
            lastLoadedUrl = "";
            loadAdminPage();
        });

        topBar.addView(statusView);
        topBar.addView(toggleBtn);
        topBar.addView(storageBtn);
        topBar.addView(a11yBtn);
        topBar.addView(reloadBtn);

        View divider = new View(this);
        divider.setBackgroundColor(Color.parseColor("#1F2937"));
        divider.setLayoutParams(new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, Math.max(1, dp(1))));

        webView = new WebView(this);
        webView.setBackgroundColor(Color.parseColor("#0B0F17"));
        webView.setLayoutParams(new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        webView.getSettings().setJavaScriptEnabled(true);
        webView.getSettings().setDomStorageEnabled(true);
        webView.getSettings().setDatabaseEnabled(true);
        webView.getSettings().setAllowFileAccess(true);
        webView.setWebChromeClient(new WebChromeClient());
        webView.setWebViewClient(new WebViewClient() {
            @Override
            public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                if (request != null && request.isForMainFrame() && LocalMcpService.isRunning()) {
                    lastLoadedUrl = "";
                    mainHandler.postDelayed(MainActivity.this::loadAdminPage, 800);
                }
            }
        });

        root.addView(topBar);
        root.addView(divider);
        root.addView(webView);
        setContentView(root);

        applySystemBarInsets(root, topBar, hPad, vPad);
        requestInitialPermissions();
        startMcpService();
    }

    @Override
    protected void onStart() {
        super.onStart();
        LocalMcpService.addStateListener(stateListener);
        refreshUi();
    }

    @Override
    protected void onStop() {
        LocalMcpService.removeStateListener(stateListener);
        super.onStop();
    }

    @Override
    @SuppressWarnings("deprecation")
    public void onBackPressed() {
        if (webView != null && webView.canGoBack()) {
            webView.goBack();
        } else {
            super.onBackPressed();
        }
    }

    private void startMcpService() {
        Intent intent = new Intent(this, LocalMcpService.class).setAction(LocalMcpService.ACTION_START);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            startForegroundService(intent);
        } else {
            startService(intent);
        }
    }

    private void refreshUi() {
        boolean running = LocalMcpService.isRunning();
        boolean a11yOn = LocalMcpAccessibilityService.getInstance() != null;
        String err = LocalMcpService.getLastError();
        if (running) {
            statusView.setText("Running | UI:" + (a11yOn ? "ON" : "OFF"));
        } else if (!err.isEmpty()) {
            statusView.setText("Stopped: " + err);
        } else {
            statusView.setText("Stopped");
        }
        toggleBtn.setText(running ? "Stop" : "Start");
        if (running) {
            loadAdminPage();
        }
    }

    private void loadAdminPage() {
        String target = LocalMcpService.getAdminUrl();
        if (!target.isEmpty() && !target.equals(lastLoadedUrl)) {
            lastLoadedUrl = target;
            webView.loadUrl(target);
        }
    }

    private void requestInitialPermissions() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, 100);
            }
        }
    }

    private void openStorageSettings() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            if (!Environment.isExternalStorageManager()) {
                try {
                    startActivity(new Intent(
                        Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                        Uri.parse("package:" + getPackageName())
                    ));
                } catch (Exception e) {
                    startActivity(new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION));
                }
            }
        } else {
            requestPermissions(
                new String[]{Manifest.permission.READ_EXTERNAL_STORAGE, Manifest.permission.WRITE_EXTERNAL_STORAGE},
                101
            );
        }
    }

    private void applySystemBarInsets(View root, View topBar, int baseHPad, int baseVPad) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            WindowInsetsController controller = getWindow().getInsetsController();
            if (controller != null) {
                controller.setSystemBarsAppearance(
                    0,
                    WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                        | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS
                );
            }
        } else {
            @SuppressWarnings("deprecation")
            int darkBg = Color.parseColor("#111827");
            getWindow().setStatusBarColor(darkBg);
            getWindow().setNavigationBarColor(Color.parseColor("#0B0F17"));
        }

        root.setOnApplyWindowInsetsListener((v, insets) -> {
            int top;
            int bottom;
            int left;
            int right;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                Insets bars = insets.getInsets(
                    WindowInsets.Type.statusBars() | WindowInsets.Type.displayCutout()
                );
                Insets navAndIme = insets.getInsets(
                    WindowInsets.Type.navigationBars() | WindowInsets.Type.ime()
                );
                top = bars.top;
                bottom = navAndIme.bottom;
                left = Math.max(bars.left, navAndIme.left);
                right = Math.max(bars.right, navAndIme.right);
            } else {
                @SuppressWarnings("deprecation")
                int t = insets.getSystemWindowInsetTop();
                @SuppressWarnings("deprecation")
                int b = insets.getSystemWindowInsetBottom();
                @SuppressWarnings("deprecation")
                int l = insets.getSystemWindowInsetLeft();
                @SuppressWarnings("deprecation")
                int r = insets.getSystemWindowInsetRight();
                top = t;
                bottom = b;
                left = l;
                right = r;
            }
            topBar.setPadding(baseHPad + left, baseVPad + top, baseHPad + right, baseVPad);
            v.setPadding(0, 0, 0, bottom);
            return insets;
        });
        root.requestApplyInsets();
    }

    private Button makeBarButton(String label, Runnable onClick) {
        Button b = new Button(this);
        b.setText(label);
        b.setAllCaps(false);
        b.setSingleLine(true);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        b.setTextColor(Color.parseColor("#E2E8F0"));
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(Color.parseColor("#1E293B"));
        bg.setCornerRadius(dp(7));
        bg.setStroke(Math.max(1, dp(1)), Color.parseColor("#334155"));
        b.setBackground(bg);
        int hPad = dp(9);
        int vPad = dp(4);
        b.setPadding(hPad, vPad, hPad, vPad);
        b.setMinWidth(0);
        b.setMinimumWidth(0);
        b.setMinHeight(dp(30));
        b.setMinimumHeight(dp(30));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        );
        lp.leftMargin = dp(6);
        b.setLayoutParams(lp);
        b.setOnClickListener(v -> onClick.run());
        return b;
    }

    private int dp(int v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }
}
