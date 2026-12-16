package com.ssesweb.localmcp;

import android.Manifest;
import android.annotation.SuppressLint;
import android.content.Context;
import android.content.pm.PackageManager;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioPlaybackCaptureConfiguration;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import android.media.projection.MediaProjection;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.util.Locale;

public final class AudioCaptureHelper {
    private static final Object PROJ_LOCK = new Object();
    private static final Object CAPTURE_LOCK = new Object();
    private static volatile MediaProjection activeProjection;
    private static MediaProjection.Callback activeCallback;

    private AudioCaptureHelper() {}

    public static final class CaptureResult {
        public final byte[] wavBytes;
        public final String source;
        public final int sampleRate;
        public final int durationMs;
        public final double peakDb;

        CaptureResult(byte[] wavBytes, String source, int sampleRate, int durationMs, double peakDb) {
            this.wavBytes = wavBytes;
            this.source = source;
            this.sampleRate = sampleRate;
            this.durationMs = durationMs;
            this.peakDb = peakDb;
        }
    }

    public static boolean hasMicPermission(Context ctx) {
        return ctx.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED;
    }

    public static boolean isPlaybackCaptureSupported() {
        return Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q;
    }

    public static boolean isPlaybackCaptureReady() {
        synchronized (PROJ_LOCK) {
            return activeProjection != null;
        }
    }

    public static void setMediaProjection(MediaProjection projection, Runnable onStopped) {
        synchronized (PROJ_LOCK) {
            stopMediaProjectionLocked();
            if (projection == null) return;
            activeProjection = projection;
            activeCallback = new MediaProjection.Callback() {
                @Override
                public void onStop() {
                    synchronized (PROJ_LOCK) {
                        if (activeProjection == projection) {
                            activeProjection = null;
                            activeCallback = null;
                        }
                    }
                    if (onStopped != null) {
                        try { onStopped.run(); } catch (Exception ignored) {}
                    }
                }
            };
            projection.registerCallback(activeCallback, new Handler(Looper.getMainLooper()));
        }
    }

    public static void stopMediaProjection() {
        synchronized (PROJ_LOCK) {
            stopMediaProjectionLocked();
        }
    }

    private static void stopMediaProjectionLocked() {
        MediaProjection prev = activeProjection;
        MediaProjection.Callback cb = activeCallback;
        activeProjection = null;
        activeCallback = null;
        if (prev != null) {
            try {
                if (cb != null) prev.unregisterCallback(cb);
            } catch (Exception ignored) {}
            try {
                prev.stop();
            } catch (Exception ignored) {}
        }
    }

    @SuppressLint("MissingPermission")
    public static CaptureResult captureWav(Context ctx, String requestedSource, int durationSec, int sampleRate) throws Exception {
        String src = requestedSource == null ? "auto" : requestedSource.trim().toLowerCase(Locale.ROOT);
        if (src.isEmpty()) src = "auto";
        int dur = Math.max(1, Math.min(60, durationSec));
        int rate = Math.max(8000, Math.min(48000, sampleRate));

        boolean micOk = hasMicPermission(ctx);
        if (!micOk) {
            throw new SecurityException("RECORD_AUDIO permission not granted (tap Mic in LocalMCP app to authorize)");
        }

        String resolved;
        switch (src) {
            case "auto":
                resolved = isPlaybackCaptureReady() ? "playback" : "mic";
                break;
            case "mic":
                resolved = "mic";
                break;
            case "playback":
                if (!isPlaybackCaptureSupported()) {
                    throw new UnsupportedOperationException("System playback capture requires Android 10 (API 29) or higher");
                }
                if (!isPlaybackCaptureReady()) {
                    throw new SecurityException("System audio capture is not active (tap Audio in LocalMCP app to authorize)");
                }
                resolved = "playback";
                break;
            default:
                throw new IllegalArgumentException("unsupported audio source: " + src + " (expected auto, mic, or playback)");
        }

        synchronized (CAPTURE_LOCK) {
            int channelConfig = AudioFormat.CHANNEL_IN_MONO;
            int audioFormat = AudioFormat.ENCODING_PCM_16BIT;
            int minBuf = AudioRecord.getMinBufferSize(rate, channelConfig, audioFormat);
            if (minBuf <= 0) {
                minBuf = rate * 2 / 5;
            }
            int bufSize = Math.max(minBuf * 2, rate / 5 * 2);

            AudioRecord recorder;
            if ("playback".equals(resolved)) {
                MediaProjection proj;
                synchronized (PROJ_LOCK) {
                    proj = activeProjection;
                }
                if (proj == null || Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
                    throw new SecurityException("System audio capture session ended (tap Audio in LocalMCP app to re-authorize)");
                }
                AudioPlaybackCaptureConfiguration config = new AudioPlaybackCaptureConfiguration.Builder(proj)
                    .addMatchingUsage(AudioAttributes.USAGE_MEDIA)
                    .addMatchingUsage(AudioAttributes.USAGE_GAME)
                    .addMatchingUsage(AudioAttributes.USAGE_UNKNOWN)
                    .addMatchingUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION)
                    .build();
                AudioFormat format = new AudioFormat.Builder()
                    .setEncoding(audioFormat)
                    .setSampleRate(rate)
                    .setChannelMask(channelConfig)
                    .build();
                recorder = new AudioRecord.Builder()
                    .setAudioFormat(format)
                    .setBufferSizeInBytes(bufSize)
                    .setAudioPlaybackCaptureConfig(config)
                    .build();
            } else {
                recorder = new AudioRecord(
                    MediaRecorder.AudioSource.MIC,
                    rate,
                    channelConfig,
                    audioFormat,
                    bufSize
                );
            }

            if (recorder.getState() != AudioRecord.STATE_INITIALIZED) {
                recorder.release();
                throw new IllegalStateException("AudioRecord failed to initialize for source=" + resolved);
            }

            int targetBytes = rate * 2 * dur;
            ByteArrayOutputStream pcmOut = new ByteArrayOutputStream(targetBytes);
            byte[] chunk = new byte[Math.min(bufSize, 8192)];
            int maxAbsSample = 0;
            long startMs = System.currentTimeMillis();
            long deadlineMs = startMs + dur * 1000L + 1500L;

            try {
                recorder.startRecording();
                while (pcmOut.size() < targetBytes && System.currentTimeMillis() < deadlineMs) {
                    int remaining = targetBytes - pcmOut.size();
                    int toRead = Math.min(chunk.length, remaining);
                    int n = recorder.read(chunk, 0, toRead);
                    if (n < 0) {
                        throw new IOException("AudioRecord.read error: " + n);
                    }
                    if (n == 0) {
                        continue;
                    }
                    pcmOut.write(chunk, 0, n);
                    for (int i = 0; i + 1 < n; i += 2) {
                        int sample = (short) ((chunk[i] & 0xFF) | (chunk[i + 1] << 8));
                        int abs = sample == Short.MIN_VALUE ? 32767 : Math.abs(sample);
                        if (abs > maxAbsSample) {
                            maxAbsSample = abs;
                        }
                    }
                }
            } finally {
                try { recorder.stop(); } catch (Exception ignored) {}
                try { recorder.release(); } catch (Exception ignored) {}
            }

            byte[] pcm = pcmOut.toByteArray();
            if (pcm.length == 0) {
                throw new IOException("captured 0 bytes of audio");
            }
            int actualDurationMs = (int) Math.round((pcm.length / 2.0) * 1000.0 / rate);
            double peakDb = maxAbsSample > 0 ? (20.0 * Math.log10(maxAbsSample / 32767.0)) : -96.0;
            byte[] wav = wrapPcmAsWav(pcm, rate, 1, 16);
            return new CaptureResult(wav, resolved, rate, actualDurationMs, peakDb);
        }
    }

    private static byte[] wrapPcmAsWav(byte[] pcm, int sampleRate, int channels, int bitsPerSample) throws IOException {
        int byteRate = sampleRate * channels * bitsPerSample / 8;
        int blockAlign = channels * bitsPerSample / 8;
        int dataLen = pcm.length;
        int totalLen = dataLen + 36;

        ByteArrayOutputStream out = new ByteArrayOutputStream(44 + dataLen);
        out.write(new byte[]{'R', 'I', 'F', 'F'});
        writeIntLE(out, totalLen);
        out.write(new byte[]{'W', 'A', 'V', 'E'});
        out.write(new byte[]{'f', 'm', 't', ' '});
        writeIntLE(out, 16);
        writeShortLE(out, 1); // PCM
        writeShortLE(out, channels);
        writeIntLE(out, sampleRate);
        writeIntLE(out, byteRate);
        writeShortLE(out, blockAlign);
        writeShortLE(out, bitsPerSample);
        out.write(new byte[]{'d', 'a', 't', 'a'});
        writeIntLE(out, dataLen);
        out.write(pcm);
        return out.toByteArray();
    }

    private static void writeIntLE(ByteArrayOutputStream out, int v) {
        out.write(v & 0xFF);
        out.write((v >> 8) & 0xFF);
        out.write((v >> 16) & 0xFF);
        out.write((v >> 24) & 0xFF);
    }

    private static void writeShortLE(ByteArrayOutputStream out, int v) {
        out.write(v & 0xFF);
        out.write((v >> 8) & 0xFF);
    }
}
