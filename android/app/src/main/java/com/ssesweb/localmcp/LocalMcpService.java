package com.ssesweb.localmcp;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.media.projection.MediaProjection;
import android.media.projection.MediaProjectionManager;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.ProxyInfo;
import android.os.Build;
import android.os.Environment;
import android.os.IBinder;
import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;
import java.net.InetAddress;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicBoolean;

public class LocalMcpService extends Service {
    public static final String ACTION_START = "com.ssesweb.localmcp.ACTION_START";
    public static final String ACTION_STOP = "com.ssesweb.localmcp.ACTION_STOP";
    public static final String ACTION_ENABLE_PLAYBACK_CAPTURE = "com.ssesweb.localmcp.ACTION_ENABLE_PLAYBACK_CAPTURE";
    public static final String ACTION_DISABLE_PLAYBACK_CAPTURE = "com.ssesweb.localmcp.ACTION_DISABLE_PLAYBACK_CAPTURE";
    public static final String ACTION_REFRESH_FOREGROUND_TYPES = "com.ssesweb.localmcp.ACTION_REFRESH_FOREGROUND_TYPES";
    public static final String EXTRA_RESULT_CODE = "resultCode";
    public static final String EXTRA_RESULT_DATA = "resultData";
    public static final int DEFAULT_PORT = 8787;
    private static final String CHANNEL_ID = "localmcp_service";
    private static final int NOTIF_ID = 1001;

    private static volatile boolean running = false;
    private static volatile String adminUrl = "http://127.0.0.1:" + DEFAULT_PORT + "/admin";
    private static volatile String lastError = "";
    private static final CopyOnWriteArrayList<Runnable> listeners = new CopyOnWriteArrayList<>();

    public static boolean isRunning() { return running; }
    public static String getAdminUrl() { return adminUrl; }
    public static String getLastError() { return lastError; }
    public static void addStateListener(Runnable r) { listeners.add(r); }
    public static void removeStateListener(Runnable r) { listeners.remove(r); }

    private static void notifyListeners() {
        for (Runnable r : listeners) {
            try { r.run(); } catch (Exception ignored) {}
        }
    }

    private final AtomicBoolean starting = new AtomicBoolean(false);
    private Process process;
    private AndroidBridgeServer bridge;

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent != null ? intent.getAction() : null;
        if (ACTION_STOP.equals(action)) {
            AudioCaptureHelper.stopMediaProjection();
            stopCore();
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
            return START_NOT_STICKY;
        }

        createNotificationChannel();
        if (ACTION_DISABLE_PLAYBACK_CAPTURE.equals(action)) {
            AudioCaptureHelper.stopMediaProjection();
            promoteForeground(false);
            notifyListeners();
            return START_STICKY;
        }

        if (ACTION_ENABLE_PLAYBACK_CAPTURE.equals(action) && intent != null) {
            int resultCode = intent.getIntExtra(EXTRA_RESULT_CODE, 0);
            Intent resultData = intent.getParcelableExtra(EXTRA_RESULT_DATA);
            if (resultData != null) {
                promoteForeground(true);
                try {
                    MediaProjectionManager mgr = (MediaProjectionManager) getSystemService(Context.MEDIA_PROJECTION_SERVICE);
                    if (mgr != null) {
                        MediaProjection proj = mgr.getMediaProjection(resultCode, resultData);
                        if (proj != null) {
                            AudioCaptureHelper.setMediaProjection(proj, () -> {
                                promoteForeground(false);
                                notifyListeners();
                            });
                        }
                    }
                } catch (Exception e) {
                    lastError = "MediaProjection error: " + e.getMessage();
                    promoteForeground(false);
                }
                notifyListeners();
            }
            if (!running) {
                startCore();
            }
            return START_STICKY;
        }

        if (ACTION_REFRESH_FOREGROUND_TYPES.equals(action)) {
            promoteForeground(AudioCaptureHelper.isPlaybackCaptureReady());
            notifyListeners();
            return START_STICKY;
        }

        promoteForeground(AudioCaptureHelper.isPlaybackCaptureReady());
        startCore();
        return START_STICKY;
    }

    private void promoteForeground(boolean includeMediaProjection) {
        String text = running
            ? ("Running on http://127.0.0.1:" + DEFAULT_PORT + (includeMediaProjection ? " · Audio Capture" : ""))
            : ("Starting LocalMCP on 127.0.0.1:" + DEFAULT_PORT + "...");
        Notification notif = buildNotification(text);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            int fgType = ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && AudioCaptureHelper.hasMicPermission(this)) {
                fgType |= ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE;
            }
            if (includeMediaProjection) {
                fgType |= ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION;
            }
            try {
                startForeground(NOTIF_ID, notif, fgType);
            } catch (SecurityException e) {
                // Fallback when microphone FGS cannot be started from background on Android 14+.
                int fallback = ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC;
                if (includeMediaProjection) {
                    fallback |= ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION;
                }
                startForeground(NOTIF_ID, notif, fallback);
            }
        } else {
            startForeground(NOTIF_ID, notif);
        }
    }

    @Override
    public void onDestroy() {
        stopCore();
        super.onDestroy();
    }

    private void startCore() {
        if (running || !starting.compareAndSet(false, true)) return;
        lastError = "";

        new Thread(() -> {
            try {
                String nativeDir = getApplicationInfo().nativeLibraryDir;
                File bin = new File(nativeDir, "liblocalmcp.so");
                if (!bin.exists()) {
                    lastError = "Missing core binary: " + bin.getAbsolutePath();
                    starting.set(false);
                    notifyListeners();
                    return;
                }

                File workDir = new File(getFilesDir(), "localmcp");
                workDir.mkdirs();
                File extDir = Environment.getExternalStorageDirectory();
                String storageRoot = extDir != null ? extDir.getAbsolutePath() : workDir.getAbsolutePath();

                String token = randomHex(16);
                AndroidBridgeServer bridgeServer = new AndroidBridgeServer(getApplicationContext(), token);
                int bridgePort = bridgeServer.start();
                bridge = bridgeServer;

                ProcessBuilder pb = new ProcessBuilder(
                    bin.getAbsolutePath(),
                    "start",
                    "--foreground",
                    "--no-open",
                    "--no-tray",
                    "--port",
                    String.valueOf(DEFAULT_PORT),
                    "--full-control",
                    "--root",
                    storageRoot
                );
                pb.directory(workDir);
                pb.redirectErrorStream(true);

                Map<String, String> env = pb.environment();
                env.put("HOME", workDir.getAbsolutePath());
                env.put("TMPDIR", getCacheDir().getAbsolutePath());
                env.put("LOCALMCP_NATIVE_LIB_DIR", nativeDir);
                env.put("LOCALMCP_ANDROID_BRIDGE", "http://127.0.0.1:" + bridgePort);
                env.put("LOCALMCP_ANDROID_BRIDGE_TOKEN", token);
                List<String> dnsList = collectActiveDnsServers();
                if (!dnsList.isEmpty()) {
                    env.put("LOCALMCP_DNS_SERVERS", String.join(",", dnsList));
                }
                String activeProxy = detectActiveHttpProxy();
                if (!activeProxy.isEmpty()) {
                    env.put("HTTP_PROXY", activeProxy);
                    env.put("HTTPS_PROXY", activeProxy);
                    env.put("NO_PROXY", "127.0.0.1,localhost,::1");
                }

                Process proc = pb.start();
                process = proc;
                running = true;
                starting.set(false);
                updateNotification("Running on http://127.0.0.1:" + DEFAULT_PORT);
                notifyListeners();

                try (BufferedReader reader = new BufferedReader(new InputStreamReader(proc.getInputStream()))) {
                    String line;
                    while ((line = reader.readLine()) != null) {
                        String text = line.trim();
                        String marker = "Admin Console:";
                        int idx = text.indexOf(marker);
                        if (idx >= 0) {
                            String parsed = text.substring(idx + marker.length()).trim();
                            if (parsed.startsWith("http://") || parsed.startsWith("https://")) {
                                adminUrl = parsed;
                                notifyListeners();
                            }
                        }
                    }
                }

                int code = proc.waitFor();
                if (running) {
                    lastError = "LocalMCP exited with code " + code;
                }
            } catch (Exception e) {
                if (running) {
                    lastError = e.getMessage() != null ? e.getMessage() : e.getClass().getSimpleName();
                }
            } finally {
                running = false;
                starting.set(false);
                if (bridge != null) {
                    bridge.stop();
                    bridge = null;
                }
                process = null;
                notifyListeners();
            }
        }, "localmcp-core").start();
    }

    private void stopCore() {
        running = false;
        AudioCaptureHelper.stopMediaProjection();
        if (process != null) {
            try { process.destroy(); } catch (Exception ignored) {}
            process = null;
        }
        if (bridge != null) {
            bridge.stop();
            bridge = null;
        }
        notifyListeners();
    }

    private List<String> collectActiveDnsServers() {
        List<String> result = new ArrayList<>();
        ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) return result;
        Network active = cm.getActiveNetwork();
        if (active == null) return result;
        LinkProperties lp = cm.getLinkProperties(active);
        if (lp == null) return result;
        Set<String> seen = new LinkedHashSet<>();
        for (InetAddress addr : lp.getDnsServers()) {
            String host = addr.getHostAddress();
            if (host != null && !host.isEmpty()) {
                int pct = host.indexOf('%');
                seen.add(pct >= 0 ? host.substring(0, pct) : host);
            }
        }
        result.addAll(seen);
        return result;
    }

    private String detectActiveHttpProxy() {
        ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) return "";
        Network active = cm.getActiveNetwork();
        if (active == null) return "";
        LinkProperties lp = cm.getLinkProperties(active);
        if (lp == null) return "";
        ProxyInfo proxy = lp.getHttpProxy();
        if (proxy == null) return "";
        String host = proxy.getHost();
        int port = proxy.getPort();
        if (host == null || host.trim().isEmpty() || port <= 0) return "";
        return "http://" + host.trim() + ":" + port;
    }

    private static String randomHex(int bytes) {
        byte[] buf = new byte[bytes];
        new SecureRandom().nextBytes(buf);
        StringBuilder sb = new StringBuilder(bytes * 2);
        for (byte b : buf) {
            sb.append(String.format("%02x", b));
        }
        return sb.toString();
    }

    private void createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationManager nm = getSystemService(NotificationManager.class);
            NotificationChannel ch = new NotificationChannel(
                CHANNEL_ID,
                "LocalMCP Service",
                NotificationManager.IMPORTANCE_LOW
            );
            nm.createNotificationChannel(ch);
        }
    }

    private Notification buildNotification(String text) {
        PendingIntent openIntent = PendingIntent.getActivity(
            this,
            0,
            new Intent(this, MainActivity.class),
            PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT
        );
        PendingIntent stopIntent = PendingIntent.getService(
            this,
            1,
            new Intent(this, LocalMcpService.class).setAction(ACTION_STOP),
            PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT
        );
        Notification.Builder builder = (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O)
            ? new Notification.Builder(this, CHANNEL_ID)
            : new Notification.Builder(this);
        return builder
            .setContentTitle("LocalMCP Go")
            .setContentText(text)
            .setSmallIcon(android.R.drawable.stat_sys_upload_done)
            .setOngoing(true)
            .setContentIntent(openIntent)
            .addAction(new Notification.Action.Builder(null, "Stop", stopIntent).build())
            .build();
    }

    private void updateNotification(String text) {
        NotificationManager nm = getSystemService(NotificationManager.class);
        nm.notify(NOTIF_ID, buildNotification(text));
    }
}
