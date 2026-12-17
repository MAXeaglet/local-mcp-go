package com.x500x.localmcp;

import android.content.pm.PackageManager;
import org.json.JSONObject;
import rikka.shizuku.Shizuku;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.TimeUnit;

public final class ShizukuHelper {
    private static final int MAX_CAPTURE_BYTES = 4 * 1024 * 1024;
    private static volatile Method newProcessMethod;

    private ShizukuHelper() {}

    public static boolean isAvailable() {
        try {
            return Shizuku.pingBinder();
        } catch (Throwable ignored) {
            return false;
        }
    }

    public static boolean hasPermission() {
        try {
            return isAvailable()
                && !Shizuku.isPreV11()
                && Shizuku.checkSelfPermission() == PackageManager.PERMISSION_GRANTED;
        } catch (Throwable ignored) {
            return false;
        }
    }

    public static int getUid() {
        try {
            return isAvailable() ? Shizuku.getUid() : -1;
        } catch (Throwable ignored) {
            return -1;
        }
    }

    public static void requestPermission(int requestCode) {
        if (!isAvailable() || Shizuku.isPreV11()) return;
        Shizuku.requestPermission(requestCode);
    }

    private static Process startShizukuProcess(String[] argv, String cwd) throws Exception {
        Method m = newProcessMethod;
        if (m == null) {
            m = Shizuku.class.getDeclaredMethod("newProcess", String[].class, String[].class, String.class);
            m.setAccessible(true);
            newProcessMethod = m;
        }
        String dir = (cwd != null && !cwd.trim().isEmpty()) ? cwd.trim() : null;
        return (Process) m.invoke(null, argv, null, dir);
    }

    public static JSONObject exec(String[] argv, String cwd, int timeoutMs) throws Exception {
        if (!hasPermission()) {
            throw new IllegalStateException("Shizuku is not authorized");
        }
        int clampedTimeout = Math.max(1_000, Math.min(120_000, timeoutMs));
        Process proc = startShizukuProcess(argv, cwd);

        ByteArrayOutputStream stdoutBuf = new ByteArrayOutputStream();
        ByteArrayOutputStream stderrBuf = new ByteArrayOutputStream();
        Thread outThread = new Thread(() -> drainCapped(proc.getInputStream(), stdoutBuf, MAX_CAPTURE_BYTES), "shizuku-stdout");
        Thread errThread = new Thread(() -> drainCapped(proc.getErrorStream(), stderrBuf, MAX_CAPTURE_BYTES), "shizuku-stderr");
        outThread.start();
        errThread.start();

        boolean finished = proc.waitFor(clampedTimeout, TimeUnit.MILLISECONDS);
        boolean timedOut = !finished;
        int exitCode = -1;
        if (timedOut) {
            proc.destroyForcibly();
        } else {
            exitCode = proc.exitValue();
        }
        outThread.join(1_500);
        errThread.join(1_500);

        return new JSONObject()
            .put("ok", true)
            .put("uid", getUid())
            .put("exitCode", exitCode)
            .put("timedOut", timedOut)
            .put("stdout", stdoutBuf.toString(StandardCharsets.UTF_8.name()))
            .put("stderr", stderrBuf.toString(StandardCharsets.UTF_8.name()));
    }

    public static JSONObject installApk(File apkFile) throws Exception {
        if (!hasPermission()) {
            throw new IllegalStateException("Shizuku is not authorized");
        }
        if (apkFile == null || !apkFile.isFile()) {
            throw new IOException("APK file not found");
        }
        long size = apkFile.length();
        Process proc = startShizukuProcess(
            new String[]{"cmd", "package", "install", "-r", "-S", String.valueOf(size)},
            null
        );

        ByteArrayOutputStream stdoutBuf = new ByteArrayOutputStream();
        ByteArrayOutputStream stderrBuf = new ByteArrayOutputStream();
        Thread outThread = new Thread(() -> drainCapped(proc.getInputStream(), stdoutBuf, MAX_CAPTURE_BYTES), "shizuku-apk-out");
        Thread errThread = new Thread(() -> drainCapped(proc.getErrorStream(), stderrBuf, MAX_CAPTURE_BYTES), "shizuku-apk-err");
        outThread.start();
        errThread.start();

        try (FileInputStream fis = new FileInputStream(apkFile);
             OutputStream stdin = proc.getOutputStream()) {
            byte[] buf = new byte[32768];
            int n;
            while ((n = fis.read(buf)) != -1) {
                stdin.write(buf, 0, n);
            }
            stdin.flush();
        } catch (IOException ignored) {
            // Process may exit early on error; capture exitCode/stdout/stderr below.
        }

        boolean finished = proc.waitFor(90_000, TimeUnit.MILLISECONDS);
        boolean timedOut = !finished;
        int exitCode = -1;
        if (timedOut) {
            proc.destroyForcibly();
        } else {
            exitCode = proc.exitValue();
        }
        outThread.join(1_500);
        errThread.join(1_500);

        String stdout = stdoutBuf.toString(StandardCharsets.UTF_8.name()).trim();
        String stderr = stderrBuf.toString(StandardCharsets.UTF_8.name()).trim();
        boolean ok = !timedOut && exitCode == 0 && stdout.contains("Success");
        return new JSONObject()
            .put("ok", ok)
            .put("exitCode", exitCode)
            .put("timedOut", timedOut)
            .put("stdout", stdout)
            .put("stderr", stderr);
    }

    public static byte[] captureScreenshotPng() {
        if (!hasPermission()) return null;
        try {
            Process proc = startShizukuProcess(new String[]{"screencap", "-p"}, null);
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            Thread t = new Thread(() -> drainCapped(proc.getInputStream(), out, 16 * 1024 * 1024), "shizuku-screencap");
            t.start();
            boolean finished = proc.waitFor(10_000, TimeUnit.MILLISECONDS);
            if (!finished) {
                proc.destroyForcibly();
                return null;
            }
            t.join(1_500);
            if (proc.exitValue() != 0 || out.size() < 64) {
                return null;
            }
            return out.toByteArray();
        } catch (Throwable ignored) {
            return null;
        }
    }

    private static void drainCapped(InputStream in, ByteArrayOutputStream out, int maxBytes) {
        if (in == null) return;
        byte[] chunk = new byte[8192];
        int total = 0;
        try {
            int n;
            while ((n = in.read(chunk)) != -1) {
                if (total < maxBytes) {
                    int writeLen = Math.min(n, maxBytes - total);
                    out.write(chunk, 0, writeLen);
                    total += writeLen;
                }
            }
        } catch (IOException ignored) {
        } finally {
            try { in.close(); } catch (IOException ignored) {}
        }
    }
}
