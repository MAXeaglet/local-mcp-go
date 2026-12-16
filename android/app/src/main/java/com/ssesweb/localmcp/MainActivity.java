package com.ssesweb.localmcp;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.ViewGroup;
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
        root.setBackgroundColor(Color.parseColor("#0F172A"));
        root.setLayoutParams(new ViewGroup.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT
        ));

        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setBackgroundColor(Color.parseColor("#1E293B"));
        int pad = dp(8);
        topBar.setPadding(pad, dp(10), pad, dp(10));

        statusView = new TextView(this);
        statusView.setText("LocalMCP: Starting...");
        statusView.setTextColor(Color.WHITE);
        statusView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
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

        webView = new WebView(this);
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
        root.addView(webView);
        setContentView(root);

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

    private Button makeBarButton(String label, Runnable onClick) {
        Button b = new Button(this);
        b.setText(label);
        b.setAllCaps(false);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11f);
        b.setTextColor(Color.WHITE);
        b.setBackgroundColor(Color.parseColor("#334155"));
        int hPad = dp(8);
        int vPad = dp(4);
        b.setPadding(hPad, vPad, hPad, vPad);
        b.setMinWidth(0);
        b.setMinimumWidth(0);
        b.setMinHeight(dp(32));
        b.setMinimumHeight(dp(32));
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
