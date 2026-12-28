package com.chronos.webview;

import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ContentResolver;
import android.content.Intent;
import android.content.pm.PackageInfo;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.provider.DocumentsContract;
import android.provider.OpenableColumns;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/**
 * Android WebView 宿主（Activity）。
 *
 * 与 nativeui/windows 和 nativeui/linux 的 chronos-webview 对齐：
 * - 命令行参数 / 环境变量改为 Intent extras 或 request JSON 文件；
 * - stdout 改为 stdoutOut 文件（消息行与 @chronos-event 行），stderrOut 保存错误；
 * - 结束状态写入 resultOut JSON（{"exitCode":0} 或 {"exitCode":1,"error":...}）。
 *
 * 启动示例：
 *   am start -n com.chronos.webview/.ChronosWebViewActivity \
 *     --es title Demo --ei width 640 --ei height 420 \
 *     --es htmlFile /data/local/tmp/page.html \
 *     --es stdoutOut /data/local/tmp/stdout.txt \
 *     --es eventsOut /data/local/tmp/events.txt \
 *     --es controlOut /data/local/tmp/control.txt \
 *     --es resultOut /data/local/tmp/result.json \
 *     --ez messagesStdout true --ez eventsStdout true
 */
public class ChronosWebViewActivity extends Activity {
    private static final String BRIDGE_NAME = "ChronosBridge";
    private static final int REQ_PICK_FOLDER = 4001;
    private static final int REQ_PICK_FILE = 4002;
    private static final int STATE_NORMAL = 0;
    private static final int STATE_MINIMIZED = 1;
    private static final int STATE_MAXIMIZED = 2;

    private HostConfig cfg = new HostConfig();
    private FrameLayout root;
    private WebView webView;
    private final Handler mainHandler = new Handler(Looper.getMainLooper());
    private final List<String> pendingScripts = new ArrayList<String>();
    private final List<String> evalResults = new ArrayList<String>();
    private final ByteArrayOutputStream controlPending = new ByteArrayOutputStream();
    private final Deque<PickRequest> pickQueue = new ArrayDeque<PickRequest>();

    private long controlOffset = 0;
    private Runnable controlPollRunnable;
    private Runnable autoCloseRunnable;
    private boolean eventsReady = false;
    private boolean hostFinished = false;
    private boolean pageLoaded = false;
    private boolean loadFailed = false;
    private boolean initialLoadDone = false;
    private int evalIndex = 0;
    private HostOutput output = new HostOutput(new HostConfig());
    private String lastTitle = "";
    private int windowState = STATE_NORMAL;
    private boolean hidden = false;
    private boolean pickerActive = false;
    private String pickerJsId = null;
    private boolean pickerFolder = false;
    private boolean pickMode = false;

    private static final class PickRequest {
        final String jsId;
        final boolean folder;

        PickRequest(String jsId, boolean folder) {
            this.jsId = jsId;
            this.folder = folder;
        }
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        try {
            HostConfig loaded;
            try {
                loaded = loadConfig();
            } catch (Throwable t) {
                HostConfig fallback = new HostConfig();
                fallback.applyMap(readExtrasMap());
                cfg = fallback;
                output = new HostOutput(cfg);
                failEarly("chronos-webview: " + safeMessage(t));
                return;
            }
            cfg = loaded;
            output = new HostOutput(cfg);
            lastTitle = cfg.title;
            setTitle(cfg.title);
            prepareOutputFiles();
            if (cfg.pickFolder || cfg.pickFile) {
                pickMode = true;
                enqueuePick(new PickRequest(null, cfg.pickFolder));
                return;
            }
            if (!cfg.htmlFile.isEmpty()) {
                File html = new File(cfg.htmlFile);
                if (!html.isFile() || !html.canRead()) {
                    failEarly("chronos-webview: cannot read HTML file: " + cfg.htmlFile);
                    return;
                }
            }
            PackageInfo webViewPackage = null;
            try {
                webViewPackage = WebView.getCurrentWebViewPackage();
            } catch (Throwable ignored) {
            }
            if (webViewPackage == null) {
                failEarly("chronos-webview: Android System WebView is not available");
                return;
            }
            log("load title=" + cfg.title + " html=" + cfg.htmlFile + " url=" + cfg.url);
            root = new FrameLayout(this);
            webView = new WebView(this);
            WebSettings settings = webView.getSettings();
            settings.setJavaScriptEnabled(true);
            settings.setDomStorageEnabled(true);
            settings.setAllowFileAccess(true);
            settings.setAllowContentAccess(true);
            settings.setAllowFileAccessFromFileURLs(true);
            settings.setAllowUniversalAccessFromFileURLs(false);
            if (Build.VERSION.SDK_INT >= 21) {
                settings.setMixedContentMode(WebSettings.MIXED_CONTENT_ALWAYS_ALLOW);
            }
            webView.setBackgroundColor(Color.WHITE);
            webView.setWebViewClient(new HostClient());
            webView.addJavascriptInterface(new Bridge(), BRIDGE_NAME);
            root.addView(webView, new FrameLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT));
            setContentView(root);
            eventsReady = true;
            if (!cfg.controlOut.isEmpty()) {
                startControlPolling();
            }
            if (!cfg.htmlFile.isEmpty()) {
                loadLocalHtml(new File(cfg.htmlFile));
            } else if (!cfg.url.isEmpty()) {
                webView.loadUrl(cfg.url);
            } else {
                webView.loadUrl("about:blank");
            }
            if (cfg.autoCloseMs > 0) {
                boolean callbacks = cfg.messagesStdout || cfg.eventsStdout || !cfg.messagesOut.isEmpty();
                if (cfg.evalJs.isEmpty() && !callbacks) {
                    scheduleAutoClose(cfg.autoCloseMs);
                } else {
                    scheduleAutoClose(cfg.autoCloseMs + 15000);
                }
            }
        } catch (Throwable t) {
            failEarly("chronos-webview: " + safeMessage(t));
        }
    }

    /**
     * 本地 HTML 直接使用 loadDataWithBaseURL 并把桥接脚本放在文档最前面，
     * 保证页面内联脚本在解析阶段就能使用 window.chronos（不受 onPageStarted 注入时序影响）。
     */
    private void loadLocalHtml(File file) {
        String html;
        try {
            html = readTextFile(file.getAbsolutePath());
        } catch (IOException e) {
            failHost("chronos-webview: cannot read HTML file: " + cfg.htmlFile);
            return;
        }
        String bridgeTag = "<script>\n" + HostCore.bridgeScript() + "</script>\n";
        String baseUrl = "file:///";
        File parent = file.getParentFile();
        if (parent != null) {
            String path = parent.getAbsolutePath();
            if (!path.startsWith("/")) path = "/" + path;
            baseUrl = "file://" + path + "/";
        }
        webView.loadDataWithBaseURL(baseUrl, bridgeTag + html, "text/html", "UTF-8", null);
    }

    private Map<String, Object> readExtrasMap() {
        Map<String, Object> values = new HashMap<String, Object>();
        Bundle extras = getIntent() == null ? null : getIntent().getExtras();
        if (extras != null) {
            for (String key : extras.keySet()) {
                values.put(key, extras.get(key));
            }
        }
        return values;
    }

    private HostConfig loadConfig() throws IOException {
        Map<String, Object> extras = readExtrasMap();
        String requestPath = "";
        for (Map.Entry<String, Object> entry : extras.entrySet()) {
            if ("request".equals(HostConfig.normalizeKey(entry.getKey())) && entry.getValue() != null) {
                requestPath = String.valueOf(entry.getValue());
                break;
            }
        }
        HostConfig loaded = new HostConfig();
        if (!requestPath.isEmpty()) {
            loaded = HostConfig.fromJson(readTextFile(requestPath));
        }
        loaded.applyMap(extras);
        return loaded;
    }

    private void prepareOutputFiles() throws IOException {
        output.truncateOutputs();
        if (!cfg.dataDir.isEmpty()) {
            File dir = new File(cfg.dataDir);
            if (!dir.exists() && !dir.mkdirs()) {
                throw new IOException("chronos-webview: cannot create data directory: " + cfg.dataDir);
            }
        }
    }

    private final class HostClient extends WebViewClient {
        @Override
        public void onPageStarted(WebView view, String url, Bitmap favicon) {
            super.onPageStarted(view, url, favicon);
            try {
                view.evaluateJavascript(HostCore.bridgeScript(), null);
            } catch (Throwable t) {
                log("bridge inject error: " + safeMessage(t));
            }
        }

        @Override
        public void onPageFinished(WebView view, String url) {
            if (hostFinished || loadFailed) return;
            try {
                view.evaluateJavascript(HostCore.bridgeScript(), null);
            } catch (Throwable t) {
                log("bridge inject error: " + safeMessage(t));
            }
            pageLoaded = true;
            writeEvent(HostCore.eventLoad());
            flushPendingScripts();
            if (!initialLoadDone) {
                initialLoadDone = true;
                if (!cfg.evalJs.isEmpty()) {
                    evalIndex = 0;
                    runNextEval();
                } else {
                    scheduleAutoClose(cfg.autoCloseMs);
                }
            }
        }

        @Override
        public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
            if (request != null && !request.isForMainFrame()) return;
            String description = error == null ? "unknown error" : String.valueOf(error.getDescription());
            failHost("chronos-webview: navigation failed: " + description);
        }

        @Override
        public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
            failHost("chronos-webview: WebView render process gone");
            return true;
        }
    }

    private final class Bridge {
        @JavascriptInterface
        public void send(String message) {
            if (message == null) message = "null";
            log("message: " + message);
            writeMessage(message);
        }

        @JavascriptInterface
        public void pickFolder(final String id) {
            mainHandler.post(new Runnable() {
                @Override
                public void run() {
                    enqueuePick(new PickRequest(id, true));
                }
            });
        }

        @JavascriptInterface
        public void pickFile(final String id) {
            mainHandler.post(new Runnable() {
                @Override
                public void run() {
                    enqueuePick(new PickRequest(id, false));
                }
            });
        }
    }

    private void runNextEval() {
        if (hostFinished) return;
        if (evalIndex >= cfg.evalJs.size()) {
            writeEvalOut();
            scheduleAutoClose(cfg.autoCloseMs);
            return;
        }
        final String script = cfg.evalJs.get(evalIndex);
        try {
            webView.evaluateJavascript(script, new ValueCallback<String>() {
                @Override
                public void onReceiveValue(String value) {
                    if (hostFinished) return;
                    if (value == null) value = "null";
                    evalResults.add(value);
                    log("eval: " + value);
                    evalIndex++;
                    runNextEval();
                }
            });
        } catch (Throwable t) {
            log("eval error: " + safeMessage(t));
            writeStderr("chronos-webview: eval failed: " + safeMessage(t));
            output.setExitCode(1);
            evalResults.add("null");
            evalIndex++;
            runNextEval();
        }
    }

    private void writeEvalOut() {
        output.writeEvalOut(evalResults);
    }

    private void runDynamicEval(final String script) {
        if (script == null) return;
        if (!pageLoaded || webView == null) {
            pendingScripts.add(script);
            return;
        }
        try {
            webView.evaluateJavascript(script, new ValueCallback<String>() {
                @Override
                public void onReceiveValue(String value) {
                    log("eval: " + (value == null ? "null" : value));
                }
            });
        } catch (Throwable t) {
            log("eval error: " + safeMessage(t));
            writeStderr("chronos-webview: eval failed: " + safeMessage(t));
            output.setExitCode(1);
        }
    }

    private void runJsLine(String script) {
        if (script == null || script.isEmpty()) return;
        if (!pageLoaded || webView == null) {
            pendingScripts.add(script);
            return;
        }
        try {
            webView.evaluateJavascript(script, null);
        } catch (Throwable t) {
            log("script error: " + safeMessage(t));
        }
    }

    private void flushPendingScripts() {
        if (pendingScripts.isEmpty()) return;
        List<String> scripts = new ArrayList<String>(pendingScripts);
        pendingScripts.clear();
        for (String script : scripts) {
            if (hostFinished) break;
            runJsLine(script);
        }
    }

    private void startControlPolling() {
        controlPollRunnable = new Runnable() {
            @Override
            public void run() {
                if (hostFinished) return;
                pollControl();
                if (!hostFinished) {
                    mainHandler.postDelayed(this, 15);
                }
            }
        };
        mainHandler.post(controlPollRunnable);
    }

    private void pollControl() {
        if (hostFinished || cfg.controlOut.isEmpty()) return;
        try {
            File file = new File(cfg.controlOut);
            if (!file.isFile()) return;
            long length = file.length();
            if (length <= controlOffset) return;
            FileInputStream in = new FileInputStream(file);
            try {
                long skipped = 0;
                while (skipped < controlOffset) {
                    long n = in.skip(controlOffset - skipped);
                    if (n <= 0) break;
                    skipped += n;
                }
                byte[] buffer = new byte[8192];
                int read;
                while ((read = in.read(buffer)) > 0) {
                    controlOffset += read;
                    controlPending.write(buffer, 0, read);
                }
            } finally {
                in.close();
            }
        } catch (IOException e) {
            log("control read error: " + safeMessage(e));
            return;
        }
        byte[] all = controlPending.toByteArray();
        int start = 0;
        for (int i = 0; i < all.length; i++) {
            if (all[i] != '\n') continue;
            String line = new String(all, start, i - start, StandardCharsets.UTF_8);
            start = i + 1;
            if (line.endsWith("\r")) line = line.substring(0, line.length() - 1);
            if (!line.isEmpty()) {
                log("control line: " + line);
                if (line.startsWith("@chronos-host ")) {
                    handleHostCommand(line.substring(14));
                } else {
                    runJsLine(HostCore.dispatchScript(line));
                }
            }
            if (hostFinished) break;
        }
        controlPending.reset();
        if (start < all.length) {
            controlPending.write(all, start, all.length - start);
        }
    }

    private void handleHostCommand(String commandText) {
        HostCore.HostCommand command = HostCore.parseHostCommand(commandText);
        if (command == null) return;
        log("host command: " + command.action);
        if ("setTitle".equals(command.action)) {
            lastTitle = command.text;
            setTitle(command.text);
            writeEvent(HostCore.eventTitle(command.text));
        } else if ("setSize".equals(command.action)) {
            applySize(command.width, command.height);
            writeEvent(HostCore.eventResize(command.width, command.height));
        } else if ("close".equals(command.action)) {
            finishHost();
        } else if ("minimize".equals(command.action)) {
            if (windowState != STATE_MINIMIZED) {
                windowState = STATE_MINIMIZED;
                try {
                    moveTaskToBack(true);
                } catch (Throwable ignored) {
                }
                writeEvent(HostCore.eventMinimize());
            }
        } else if ("maximize".equals(command.action)) {
            if (windowState != STATE_MAXIMIZED) {
                windowState = STATE_MAXIMIZED;
                writeEvent(HostCore.eventMaximize());
            }
        } else if ("restore".equals(command.action)) {
            if (hidden) {
                hidden = false;
                if (webView != null) webView.setVisibility(View.VISIBLE);
                writeEvent(HostCore.eventShow());
            }
            if (windowState != STATE_NORMAL) {
                windowState = STATE_NORMAL;
                writeEvent(HostCore.eventRestore());
            }
        } else if ("hide".equals(command.action)) {
            hidden = true;
            if (webView != null) webView.setVisibility(View.INVISIBLE);
            writeEvent(HostCore.eventHide());
        } else if ("eval".equals(command.action)) {
            runDynamicEval(command.text);
        }
    }

    private void applySize(int width, int height) {
        if (webView == null) return;
        float density = getResources().getDisplayMetrics().density;
        int pxWidth = Math.max(1, Math.round(width * density));
        int pxHeight = Math.max(1, Math.round(height * density));
        FrameLayout.LayoutParams params = new FrameLayout.LayoutParams(pxWidth, pxHeight, Gravity.CENTER);
        webView.setLayoutParams(params);
    }

    private void scheduleAutoClose(int delayMs) {
        if (delayMs <= 0 || hostFinished) return;
        if (autoCloseRunnable != null) mainHandler.removeCallbacks(autoCloseRunnable);
        autoCloseRunnable = new Runnable() {
            @Override
            public void run() {
                log("auto close");
                finishHost();
            }
        };
        mainHandler.postDelayed(autoCloseRunnable, delayMs);
    }

    private void cancelTimers() {
        if (controlPollRunnable != null) {
            mainHandler.removeCallbacks(controlPollRunnable);
            controlPollRunnable = null;
        }
        if (autoCloseRunnable != null) {
            mainHandler.removeCallbacks(autoCloseRunnable);
            autoCloseRunnable = null;
        }
    }

    private void writeMessage(String json) {
        output.writeMessage(json);
    }

    private void writeEvent(String json) {
        output.writeEvent(json);
    }

    private void appendStdout(String line) {
        output.appendStdout(line);
    }

    private void appendLine(String path, String line, String errorPrefix) {
        output.appendLine(path, line, errorPrefix);
    }

    private void writeTextFile(String path, String content, String errorPrefix) {
        output.writeTextFile(path, content, errorPrefix);
    }

    private void writeStderr(String line) {
        output.writeStderr(line);
    }

    private void log(String message) {
        output.log(message);
    }

    private void writeResult() {
        output.writeResult();
    }

    private void failHost(String message) {
        if (hostFinished) return;
        loadFailed = true;
        output.setError(message);
        output.setExitCode(1);
        log(message);
        writeStderr(message);
        finishHost();
    }

    private void failEarly(String message) {
        output.setError(message);
        output.setExitCode(1);
        log(message);
        writeStderr(message);
        if (hostFinished) return;
        hostFinished = true;
        cancelTimers();
        writeResult();
        if (webView != null) {
            try {
                webView.destroy();
            } catch (Throwable ignored) {
            }
            webView = null;
        }
        finish();
    }

    private void finishHost() {
        if (hostFinished) return;
        hostFinished = true;
        cancelTimers();
        if (eventsReady) {
            writeEvent(HostCore.eventClose());
        }
        writeResult();
        if (webView != null) {
            try {
                webView.removeJavascriptInterface(BRIDGE_NAME);
            } catch (Throwable ignored) {
            }
            try {
                webView.stopLoading();
                webView.destroy();
            } catch (Throwable ignored) {
            }
            webView = null;
        }
        finish();
    }

    @Override
    public void onBackPressed() {
        finishHost();
    }

    @Override
    protected void onDestroy() {
        if (!hostFinished) {
            hostFinished = true;
            cancelTimers();
            if (eventsReady) writeEvent(HostCore.eventClose());
            writeResult();
            if (webView != null) {
                try {
                    webView.destroy();
                } catch (Throwable ignored) {
                }
                webView = null;
            }
        }
        super.onDestroy();
    }

    private void enqueuePick(PickRequest request) {
        if (hostFinished) return;
        pickQueue.addLast(request);
        if (!pickerActive) processNextPick();
    }

    private void processNextPick() {
        if (hostFinished || pickQueue.isEmpty()) return;
        PickRequest request = pickQueue.peekFirst();
        pickerActive = true;
        pickerFolder = request.folder;
        pickerJsId = request.jsId;
        String testPath = request.folder ? cfg.pickerTest : cfg.pickerFileTest;
        String cancel = request.folder ? cfg.pickerCancel : cfg.pickerFileCancel;
        if (!testPath.isEmpty()) {
            finishPick(testPath);
            return;
        }
        if ("1".equals(cancel)) {
            finishPick(null);
            return;
        }
        Intent intent;
        int requestCode;
        if (request.folder) {
            intent = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE);
            requestCode = REQ_PICK_FOLDER;
        } else {
            intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
            intent.addCategory(Intent.CATEGORY_OPENABLE);
            intent.setType("*/*");
            requestCode = REQ_PICK_FILE;
        }
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION
                | Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION);
        try {
            startActivityForResult(intent, requestCode);
        } catch (ActivityNotFoundException e) {
            pickerActive = false;
            if (pickerJsId != null) {
                String id = pickerJsId;
                pickerJsId = null;
                pickQueue.pollFirst();
                runJsLine(HostCore.pickResultScript(id, null));
                if (!pickQueue.isEmpty()) processNextPick();
            } else {
                pickQueue.pollFirst();
                output.setError("chronos-webview: pick " + (request.folder ? "folder" : "file")
                        + " failed: " + safeMessage(e));
                output.setExitCode(1);
                writeStderr(output.getErrorMessage());
                hostFinished = true;
                cancelTimers();
                writeResult();
                finish();
            }
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode != REQ_PICK_FOLDER && requestCode != REQ_PICK_FILE) return;
        if (!pickerActive) return;
        String path = null;
        boolean folder = requestCode == REQ_PICK_FOLDER;
        if (resultCode == RESULT_OK && data != null && data.getData() != null) {
            path = resolvePickedUri(data.getData(), folder);
        }
        finishPick(path);
    }

    private void finishPick(String path) {
        pickerActive = false;
        if (pickerJsId != null) {
            String id = pickerJsId;
            pickerJsId = null;
            pickQueue.pollFirst();
            runJsLine(HostCore.pickResultScript(id, path));
            if (!pickQueue.isEmpty()) processNextPick();
            return;
        }
        pickQueue.pollFirst();
        if (pickMode) {
            if (path != null) {
                if (!cfg.pickOut.isEmpty()) {
                    writeTextFile(cfg.pickOut, path, "chronos-webview: cannot write pick output");
                }
                if (!cfg.stdoutOut.isEmpty()) {
                    appendLine(cfg.stdoutOut, path, "chronos-webview: cannot write pick output");
                }
            }
            hostFinished = true;
            cancelTimers();
            writeResult();
            finish();
        } else if (!pickQueue.isEmpty()) {
            processNextPick();
        }
    }

    private String resolvePickedUri(Uri uri, boolean folder) {
        if (uri == null) return null;
        String scheme = uri.getScheme();
        if ("file".equals(scheme)) return uri.getPath();
        if (!"content".equals(scheme)) return uri.toString();
        String docId = null;
        try {
            if (folder) {
                docId = DocumentsContract.getTreeDocumentId(uri);
            } else {
                docId = DocumentsContract.getDocumentId(uri);
            }
        } catch (Throwable ignored) {
        }
        if (docId != null) {
            if (docId.startsWith("primary:")) {
                String rest = docId.substring("primary:".length());
                String base = Environment.getExternalStorageDirectory().getAbsolutePath();
                String candidate = rest.isEmpty() ? base : base + "/" + rest;
                if (folder || new File(candidate).canRead()) return candidate;
            } else if (docId.startsWith("raw:")) {
                String candidate = docId.substring("raw:".length());
                if (folder || new File(candidate).canRead()) return candidate;
            }
        }
        if (folder) return uri.toString();
        return copyUriToCache(uri);
    }

    private String copyUriToCache(Uri uri) {
        String name = "picked";
        ContentResolver resolver = getContentResolver();
        Cursor cursor = null;
        try {
            cursor = resolver.query(uri, new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null);
            if (cursor != null && cursor.moveToFirst()) {
                int index = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                if (index >= 0) {
                    String display = cursor.getString(index);
                    if (display != null && !display.isEmpty()) name = display;
                }
            }
        } catch (Throwable ignored) {
        } finally {
            if (cursor != null) cursor.close();
        }
        name = name.replace('/', '_').replace('\\', '_');
        File target = new File(getCacheDir(), "chronos-pick-" + System.currentTimeMillis() + "-" + name);
        InputStream in = null;
        FileOutputStream out = null;
        try {
            in = resolver.openInputStream(uri);
            if (in == null) return uri.toString();
            out = new FileOutputStream(target);
            byte[] buffer = new byte[8192];
            int n;
            while ((n = in.read(buffer)) > 0) out.write(buffer, 0, n);
            out.close();
            out = null;
            return target.getAbsolutePath();
        } catch (Throwable ignored) {
            return uri.toString();
        } finally {
            try {
                if (in != null) in.close();
            } catch (IOException ignored) {
            }
            try {
                if (out != null) out.close();
            } catch (IOException ignored) {
            }
        }
    }

    private static String readTextFile(String path) throws IOException {
        File file = new File(path);
        FileInputStream in = new FileInputStream(file);
        try {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] buffer = new byte[8192];
            int n;
            while ((n = in.read(buffer)) > 0) out.write(buffer, 0, n);
            return new String(out.toByteArray(), StandardCharsets.UTF_8);
        } finally {
            in.close();
        }
    }

    private static String safeMessage(Throwable t) {
        String message = t == null ? "unknown error" : t.getMessage();
        if (message == null || message.isEmpty()) {
            message = t == null ? "unknown error" : t.getClass().getSimpleName();
        }
        return message;
    }
}
