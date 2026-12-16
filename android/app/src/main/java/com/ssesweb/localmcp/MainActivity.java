package com.ssesweb.localmcp;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.media.projection.MediaProjectionManager;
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
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;
import java.util.Locale;
import rikka.shizuku.Shizuku;

public class MainActivity extends Activity {
    private static final int REQ_SHIZUKU = 201;
    private static final int REQ_MIC = 202;
    private static final int REQ_MEDIA_PROJECTION = 203;
    private WebView webView;
    private View statusDot;
    private TextView statusView;
    private TextView toggleBtn;
    private TextView storageBtn;
    private TextView a11yBtn;
    private TextView shizukuBtn;
    private TextView micBtn;
    private TextView audioBtn;
    private TextView overlayBtn;
    private TextView batteryBtn;
    private boolean pendingShowOverlay = false;
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private String lastLoadedUrl = "";
    private boolean isZh;

    private final Runnable stateListener = () -> mainHandler.post(this::refreshUi);
    private final Shizuku.OnBinderReceivedListener shizukuReceivedListener = () -> mainHandler.post(this::refreshUi);
    private final Shizuku.OnBinderDeadListener shizukuDeadListener = () -> mainHandler.post(this::refreshUi);
    private final Shizuku.OnRequestPermissionResultListener shizukuPermListener = (requestCode, grantResult) ->
        mainHandler.post(() -> {
            refreshUi();
            if (requestCode == REQ_SHIZUKU) {
                boolean granted = grantResult == PackageManager.PERMISSION_GRANTED;
                Toast.makeText(
                    this,
                    granted
                        ? (isZh ? "Shizuku 已授权 (ADB Shell)" : "Shizuku authorized (ADB Shell)")
                        : (isZh ? "Shizuku 授权被拒绝" : "Shizuku permission denied"),
                    Toast.LENGTH_SHORT
                ).show();
            }
        });

    @SuppressLint("SetJavaScriptEnabled")
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        isZh = Locale.getDefault().getLanguage().toLowerCase(Locale.ROOT).startsWith("zh");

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
        topBar.setBackgroundColor(Color.parseColor("#0F141F"));
        int hPad = dp(14);
        int vPad = dp(8);
        topBar.setPadding(hPad, vPad, hPad, vPad);

        LinearLayout statusWrap = new LinearLayout(this);
        statusWrap.setOrientation(LinearLayout.HORIZONTAL);
        statusWrap.setGravity(Gravity.CENTER_VERTICAL);
        statusWrap.setLayoutParams(new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        statusWrap.setOnClickListener(v -> {
            String err = LocalMcpService.getLastError();
            if (!err.isEmpty()) {
                Toast.makeText(this, err, Toast.LENGTH_LONG).show();
            }
        });

        statusDot = new View(this);
        LinearLayout.LayoutParams dotLp = new LinearLayout.LayoutParams(dp(7), dp(7));
        dotLp.rightMargin = dp(7);
        statusDot.setLayoutParams(dotLp);
        statusDot.setBackground(makeCircle(Color.parseColor("#64748B")));

        statusView = new TextView(this);
        statusView.setText(isZh ? "启动中..." : "Starting...");
        statusView.setTextColor(Color.parseColor("#E5E7EB"));
        statusView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        statusView.setTypeface(Typeface.DEFAULT_BOLD);
        statusView.setSingleLine(true);
        statusView.setEllipsize(TextUtils.TruncateAt.END);

        statusWrap.addView(statusDot);
        statusWrap.addView(statusView);

        storageBtn = makeChip(isZh ? "存储" : "Storage", this::openStorageSettings);
        a11yBtn = makeChip(isZh ? "无障碍" : "A11y", () ->
            startActivity(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)));
        shizukuBtn = makeChip("Shizuku", this::handleShizukuClick);
        overlayBtn = makeChip(isZh ? "悬浮窗" : "Float", this::handleOverlayClick);
        batteryBtn = makeChip(isZh ? "保活" : "KeepAlive", this::handleBatteryClick);
        micBtn = makeChip(isZh ? "麦克风" : "Mic", this::handleMicClick);
        audioBtn = makeChip(isZh ? "内录" : "Audio", this::handlePlaybackAudioClick);
        if (!AudioCaptureHelper.isPlaybackCaptureSupported()) {
            audioBtn.setVisibility(View.GONE);
        }
        TextView reloadBtn = makeChip("↻", () -> {
            lastLoadedUrl = "";
            loadAdminPage();
        });
        reloadBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f);
        reloadBtn.setPadding(dp(8), dp(3), dp(8), dp(3));

        toggleBtn = makeChip(isZh ? "停止" : "Stop", () -> {
            if (LocalMcpService.isRunning()) {
                startService(new Intent(this, LocalMcpService.class).setAction(LocalMcpService.ACTION_STOP));
            } else {
                startMcpService();
            }
        });

        LinearLayout chipRow = new LinearLayout(this);
        chipRow.setOrientation(LinearLayout.HORIZONTAL);
        chipRow.setGravity(Gravity.CENTER_VERTICAL);
        chipRow.addView(overlayBtn);
        chipRow.addView(batteryBtn);
        chipRow.addView(storageBtn);
        chipRow.addView(a11yBtn);
        chipRow.addView(shizukuBtn);
        chipRow.addView(micBtn);
        chipRow.addView(audioBtn);
        chipRow.addView(reloadBtn);
        chipRow.addView(toggleBtn);

        HorizontalScrollView chipScroll = new HorizontalScrollView(this);
        chipScroll.setHorizontalScrollBarEnabled(false);
        chipScroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
        chipScroll.setLayoutParams(new LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        ));
        chipScroll.addView(chipRow);

        statusWrap.setLayoutParams(new LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        ));
        ((LinearLayout.LayoutParams) statusWrap.getLayoutParams()).rightMargin = dp(8);

        topBar.addView(statusWrap);
        topBar.addView(chipScroll);

        View divider = new View(this);
        divider.setBackgroundColor(Color.parseColor("#1D2535"));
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
        Shizuku.addBinderReceivedListenerSticky(shizukuReceivedListener);
        Shizuku.addBinderDeadListener(shizukuDeadListener);
        Shizuku.addRequestPermissionResultListener(shizukuPermListener);
        refreshUi();
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (pendingShowOverlay && FloatingOverlayManager.canDrawOverlays(this)) {
            pendingShowOverlay = false;
            sendOverlayAction(LocalMcpService.ACTION_SHOW_OVERLAY);
        }
        refreshUi();
    }

    @Override
    protected void onStop() {
        LocalMcpService.removeStateListener(stateListener);
        Shizuku.removeBinderReceivedListener(shizukuReceivedListener);
        Shizuku.removeBinderDeadListener(shizukuDeadListener);
        Shizuku.removeRequestPermissionResultListener(shizukuPermListener);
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
        boolean storageOk = hasStorageAccess();
        String err = LocalMcpService.getLastError();

        if (running) {
            statusDot.setBackground(makeCircle(Color.parseColor("#22C55E")));
            statusView.setText(isZh ? "运行中" : "Running");
            statusView.setTextColor(Color.parseColor("#F1F5F9"));
            styleChip(toggleBtn, "#2A151B", "#5B2330", "#FCA5A5");
            toggleBtn.setText(isZh ? "停止" : "Stop");
        } else if (!err.isEmpty()) {
            statusDot.setBackground(makeCircle(Color.parseColor("#EF4444")));
            statusView.setText(isZh ? "异常（点击查看）" : "Error (tap)");
            statusView.setTextColor(Color.parseColor("#FCA5A5"));
            styleChip(toggleBtn, "#F8FAFC", "#F8FAFC", "#0B0F17");
            toggleBtn.setText(isZh ? "启动" : "Start");
        } else {
            statusDot.setBackground(makeCircle(Color.parseColor("#64748B")));
            statusView.setText(isZh ? "已停止" : "Stopped");
            statusView.setTextColor(Color.parseColor("#94A3B8"));
            styleChip(toggleBtn, "#F8FAFC", "#F8FAFC", "#0B0F17");
            toggleBtn.setText(isZh ? "启动" : "Start");
        }

        if (storageOk) {
            styleChip(storageBtn, "#0F241B", "#1E4633", "#86EFAC");
        } else {
            styleChip(storageBtn, "#161D2B", "#263145", "#CBD5E1");
        }
        if (a11yOn) {
            styleChip(a11yBtn, "#0F241B", "#1E4633", "#86EFAC");
        } else {
            styleChip(a11yBtn, "#161D2B", "#263145", "#CBD5E1");
        }
        if (ShizukuHelper.hasPermission()) {
            styleChip(shizukuBtn, "#0F241B", "#1E4633", "#86EFAC");
        } else if (ShizukuHelper.isAvailable()) {
            styleChip(shizukuBtn, "#2A1F0D", "#664916", "#FCD34D");
        } else {
            styleChip(shizukuBtn, "#161D2B", "#263145", "#CBD5E1");
        }
        if (AudioCaptureHelper.hasMicPermission(this)) {
            styleChip(micBtn, "#0F241B", "#1E4633", "#86EFAC");
        } else {
            styleChip(micBtn, "#161D2B", "#263145", "#CBD5E1");
        }
        if (AudioCaptureHelper.isPlaybackCaptureReady()) {
            styleChip(audioBtn, "#0F241B", "#1E4633", "#86EFAC");
        } else {
            styleChip(audioBtn, "#161D2B", "#263145", "#CBD5E1");
        }
        if (LocalMcpService.isOverlayShowing()) {
            styleChip(overlayBtn, "#0F241B", "#1E4633", "#86EFAC");
        } else if (FloatingOverlayManager.canDrawOverlays(this)) {
            styleChip(overlayBtn, "#161D2B", "#263145", "#CBD5E1");
        } else {
            styleChip(overlayBtn, "#2A1F0D", "#664916", "#FCD34D");
        }
        if (LocalMcpService.isIgnoringBatteryOptimizations(this)) {
            styleChip(batteryBtn, "#0F241B", "#1E4633", "#86EFAC");
        } else {
            styleChip(batteryBtn, "#2A1F0D", "#664916", "#FCD34D");
        }

        if (running) {
            loadAdminPage();
        }
    }

    private void sendOverlayAction(String action) {
        Intent intent = new Intent(this, LocalMcpService.class).setAction(action);
        if (LocalMcpService.ACTION_SHOW_OVERLAY.equals(action) && Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            startForegroundService(intent);
        } else {
            startService(intent);
        }
    }

    private void handleOverlayClick() {
        if (!FloatingOverlayManager.canDrawOverlays(this)) {
            pendingShowOverlay = true;
            try {
                startActivity(new Intent(
                    Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
                    Uri.parse("package:" + getPackageName())
                ));
            } catch (Exception e) {
                startActivity(new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION));
            }
            Toast.makeText(
                this,
                isZh ? "请授予悬浮窗权限，返回后将自动开启悬浮窗" : "Grant overlay permission; floating window will appear on return",
                Toast.LENGTH_LONG
            ).show();
            return;
        }
        if (LocalMcpService.isOverlayShowing()) {
            sendOverlayAction(LocalMcpService.ACTION_HIDE_OVERLAY);
            Toast.makeText(this, isZh ? "已关闭悬浮窗" : "Floating window hidden", Toast.LENGTH_SHORT).show();
        } else {
            sendOverlayAction(LocalMcpService.ACTION_SHOW_OVERLAY);
            Toast.makeText(this, isZh ? "已开启悬浮窗" : "Floating window enabled", Toast.LENGTH_SHORT).show();
        }
    }

    @SuppressLint("BatteryLife")
    private void handleBatteryClick() {
        if (LocalMcpService.isIgnoringBatteryOptimizations(this)) {
            Toast.makeText(
                this,
                isZh ? "已忽略电池优化（后台保活已开启）" : "Battery optimization ignored (keep-alive active)",
                Toast.LENGTH_SHORT
            ).show();
            return;
        }
        try {
            startActivity(new Intent(
                Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                Uri.parse("package:" + getPackageName())
            ));
        } catch (Exception e) {
            try {
                startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
            } catch (Exception ignored) {}
        }
    }

    private void handleMicClick() {
        if (AudioCaptureHelper.hasMicPermission(this)) {
            Toast.makeText(this, isZh ? "已授予麦克风录音权限" : "Microphone permission granted", Toast.LENGTH_SHORT).show();
            return;
        }
        requestPermissions(new String[]{Manifest.permission.RECORD_AUDIO}, REQ_MIC);
    }

    @SuppressWarnings("deprecation")
    private void handlePlaybackAudioClick() {
        if (!AudioCaptureHelper.isPlaybackCaptureSupported()) {
            Toast.makeText(this, isZh ? "系统音频内录需要 Android 10 及以上版本" : "System audio capture requires Android 10+", Toast.LENGTH_SHORT).show();
            return;
        }
        if (AudioCaptureHelper.isPlaybackCaptureReady()) {
            Intent stopIntent = new Intent(this, LocalMcpService.class)
                .setAction(LocalMcpService.ACTION_DISABLE_PLAYBACK_CAPTURE);
            startService(stopIntent);
            Toast.makeText(this, isZh ? "已关闭系统音频内录" : "System audio capture stopped", Toast.LENGTH_SHORT).show();
            return;
        }
        if (!AudioCaptureHelper.hasMicPermission(this)) {
            requestPermissions(new String[]{Manifest.permission.RECORD_AUDIO}, REQ_MIC);
            Toast.makeText(this, isZh ? "请先授予麦克风权限，再开启系统内录" : "Grant microphone permission first, then tap Audio again", Toast.LENGTH_SHORT).show();
            return;
        }
        MediaProjectionManager mgr = (MediaProjectionManager) getSystemService(Context.MEDIA_PROJECTION_SERVICE);
        if (mgr == null) {
            Toast.makeText(this, isZh ? "设备不支持 MediaProjection" : "MediaProjection unavailable", Toast.LENGTH_SHORT).show();
            return;
        }
        startActivityForResult(mgr.createScreenCaptureIntent(), REQ_MEDIA_PROJECTION);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == REQ_MIC) {
            boolean granted = grantResults != null && grantResults.length > 0
                && grantResults[0] == PackageManager.PERMISSION_GRANTED;
            if (granted && LocalMcpService.isRunning()) {
                startService(new Intent(this, LocalMcpService.class)
                    .setAction(LocalMcpService.ACTION_REFRESH_FOREGROUND_TYPES));
            }
            Toast.makeText(
                this,
                granted
                    ? (isZh ? "麦克风权限已授予" : "Microphone permission granted")
                    : (isZh ? "麦克风权限被拒绝" : "Microphone permission denied"),
                Toast.LENGTH_SHORT
            ).show();
        }
        refreshUi();
    }

    @Override
    @SuppressWarnings("deprecation")
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_MEDIA_PROJECTION) {
            if (resultCode == RESULT_OK && data != null) {
                Intent enableIntent = new Intent(this, LocalMcpService.class)
                    .setAction(LocalMcpService.ACTION_ENABLE_PLAYBACK_CAPTURE)
                    .putExtra(LocalMcpService.EXTRA_RESULT_CODE, resultCode)
                    .putExtra(LocalMcpService.EXTRA_RESULT_DATA, data);
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    startForegroundService(enableIntent);
                } else {
                    startService(enableIntent);
                }
                Toast.makeText(this, isZh ? "已开启系统音频内录" : "System audio capture enabled", Toast.LENGTH_SHORT).show();
            } else {
                Toast.makeText(this, isZh ? "已取消系统音频内录授权" : "System audio capture canceled", Toast.LENGTH_SHORT).show();
            }
            refreshUi();
        }
    }

    private void handleShizukuClick() {
        if (ShizukuHelper.hasPermission()) {
            int uid = ShizukuHelper.getUid();
            String role = uid == 0 ? "root" : "ADB Shell";
            Toast.makeText(
                this,
                isZh ? ("Shizuku 已授权 (" + role + ", uid=" + uid + ")") : ("Shizuku granted (" + role + ", uid=" + uid + ")"),
                Toast.LENGTH_SHORT
            ).show();
            return;
        }
        if (ShizukuHelper.isAvailable()) {
            ShizukuHelper.requestPermission(REQ_SHIZUKU);
            return;
        }
        Intent launch = getPackageManager().getLaunchIntentForPackage("moe.shizuku.privileged.api");
        if (launch != null) {
            startActivity(launch);
            Toast.makeText(this, isZh ? "请先在 Shizuku 中启动服务" : "Start Shizuku service first", Toast.LENGTH_SHORT).show();
        } else {
            Toast.makeText(this, isZh ? "未检测到 Shizuku，请先安装并启动 Shizuku" : "Shizuku not found; install and start Shizuku first", Toast.LENGTH_LONG).show();
        }
    }

    private boolean hasStorageAccess() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            return Environment.isExternalStorageManager();
        }
        return checkSelfPermission(Manifest.permission.READ_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED;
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
            } else {
                Toast.makeText(this, isZh ? "已授予全部文件访问权限" : "Storage access granted", Toast.LENGTH_SHORT).show();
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
            int darkBg = Color.parseColor("#0F141F");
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

    private TextView makeChip(String label, Runnable onClick) {
        TextView tv = new TextView(this);
        tv.setText(label);
        tv.setSingleLine(true);
        tv.setGravity(Gravity.CENTER);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        styleChip(tv, "#161D2B", "#263145", "#CBD5E1");
	tv.setPadding(dp(8), dp(5), dp(8), dp(5));
	LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
		ViewGroup.LayoutParams.WRAP_CONTENT,
		ViewGroup.LayoutParams.WRAP_CONTENT
	);
	lp.leftMargin = dp(5);
        tv.setLayoutParams(lp);
        tv.setClickable(true);
        tv.setFocusable(true);
        tv.setOnClickListener(v -> onClick.run());
        return tv;
    }

    private void styleChip(TextView tv, String fillHex, String strokeHex, String textHex) {
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(Color.parseColor(fillHex));
        bg.setCornerRadius(dp(8));
        bg.setStroke(Math.max(1, dp(1)), Color.parseColor(strokeHex));
        tv.setBackground(bg);
        tv.setTextColor(Color.parseColor(textHex));
    }

    private GradientDrawable makeCircle(int color) {
        GradientDrawable d = new GradientDrawable();
        d.setShape(GradientDrawable.OVAL);
        d.setColor(color);
        return d;
    }

    private int dp(int v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }
}
