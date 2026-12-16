package com.ssesweb.localmcp;

import android.graphics.Bitmap;
import android.graphics.Rect;
import com.google.android.gms.tasks.Tasks;
import com.google.mlkit.vision.common.InputImage;
import com.google.mlkit.vision.text.Text;
import com.google.mlkit.vision.text.TextRecognition;
import com.google.mlkit.vision.text.TextRecognizer;
import com.google.mlkit.vision.text.chinese.ChineseTextRecognizerOptions;
import org.json.JSONArray;
import org.json.JSONObject;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.concurrent.TimeUnit;

public final class ScreenOcrHelper {
    private static volatile TextRecognizer recognizer;

    private ScreenOcrHelper() {}

    private static TextRecognizer getRecognizer() {
        TextRecognizer r = recognizer;
        if (r == null) {
            synchronized (ScreenOcrHelper.class) {
                r = recognizer;
                if (r == null) {
                    r = TextRecognition.getClient(new ChineseTextRecognizerOptions.Builder().build());
                    recognizer = r;
                }
            }
        }
        return r;
    }

    public static JSONObject recognize(Bitmap bitmap) {
        long started = System.currentTimeMillis();
        JSONObject out = new JSONObject();
        if (bitmap == null || bitmap.isRecycled()) {
            try {
                out.put("ok", false).put("error", "bitmap unavailable");
            } catch (Exception ignored) {}
            return out;
        }
        try {
            InputImage image = InputImage.fromBitmap(bitmap, 0);
            Text result = Tasks.await(getRecognizer().process(image), 10, TimeUnit.SECONDS);

            List<Text.Line> allLines = new ArrayList<>();
            for (Text.TextBlock block : result.getTextBlocks()) {
                for (Text.Line line : block.getLines()) {
                    String txt = line.getText();
                    if (txt != null && !txt.trim().isEmpty()) {
                        allLines.add(line);
                    }
                }
            }

            allLines.sort(Comparator
                .comparingInt((Text.Line l) -> {
                    Rect r = l.getBoundingBox();
                    return r != null ? r.top / 24 : 0;
                })
                .thenComparingInt(l -> {
                    Rect r = l.getBoundingBox();
                    return r != null ? r.left : 0;
                }));

            JSONArray linesArr = new JSONArray();
            StringBuilder fullText = new StringBuilder();
            for (Text.Line line : allLines) {
                String txt = line.getText().trim();
                Rect r = line.getBoundingBox();
                JSONObject item = new JSONObject().put("text", txt);
                if (r != null) {
                    item.put("bounds", new JSONObject()
                        .put("x", r.left)
                        .put("y", r.top)
                        .put("width", r.width())
                        .put("height", r.height()));
                    item.put("center", new JSONObject()
                        .put("x", r.centerX())
                        .put("y", r.centerY()));
                }
                linesArr.put(item);
                if (fullText.length() > 0) fullText.append('\n');
                fullText.append(txt);
            }

            out.put("ok", true)
                .put("engine", "mlkit-chinese")
                .put("durationMs", System.currentTimeMillis() - started)
                .put("lineCount", linesArr.length())
                .put("lines", linesArr)
                .put("fullText", fullText.toString());
        } catch (Throwable e) {
            try {
                out.put("ok", false)
                    .put("engine", "mlkit-chinese")
                    .put("durationMs", System.currentTimeMillis() - started)
                    .put("error", e.getMessage() != null ? e.getMessage() : e.getClass().getSimpleName());
            } catch (Exception ignored) {}
        }
        return out;
    }
}
