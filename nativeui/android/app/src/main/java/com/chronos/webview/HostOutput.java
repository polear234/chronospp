package com.chronos.webview;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.List;
import java.util.Locale;

/**
 * Android 宿主的输出协议实现（纯 Java，可在 JVM 上单测）。
 *
 * 负责 stdoutOut/messagesOut/eventsOut/stderrOut/evalOut/resultOut/log 的格式化与写入，
 * 并保存 exitCode / errorMessage。Activity 只负责 WebView 生命周期与控制命令状态。
 */
public final class HostOutput {
    private final HostConfig cfg;
    private final Object lock = new Object();
    private volatile int exitCode = 0;
    private volatile String errorMessage = "";

    public HostOutput(HostConfig cfg) {
        if (cfg == null) throw new IllegalArgumentException("cfg must not be null");
        this.cfg = cfg;
    }

    public int getExitCode() {
        return exitCode;
    }

    public void setExitCode(int exitCode) {
        this.exitCode = exitCode;
    }

    public String getErrorMessage() {
        return errorMessage;
    }

    public void setError(String message) {
        this.errorMessage = message == null ? "" : message;
    }

    /** 启动时清空本次运行会写的输出文件；controlOut/eventsOut 保持追加语义（不截断）。 */
    public void truncateOutputs() throws IOException {
        truncateFile(cfg.stdoutOut, "chronos-webview: cannot open stdout file");
        truncateFile(cfg.stderrOut, "chronos-webview: cannot open stderr file");
        truncateFile(cfg.messagesOut, "chronos-webview: cannot open message file");
        truncateFile(cfg.resultOut, "chronos-webview: cannot open result file");
        truncateFile(cfg.pickOut, "chronos-webview: cannot open pick output");
        if (!cfg.evalOut.isEmpty()) {
            truncateFile(cfg.evalOut, "chronos-webview: cannot open eval output");
        }
    }

    private void truncateFile(String path, String errorPrefix) throws IOException {
        if (path == null || path.isEmpty()) return;
        File file = new File(path);
        File parent = file.getParentFile();
        if (parent != null && !parent.exists() && !parent.mkdirs()) {
            throw new IOException(errorPrefix + ": " + path);
        }
        FileOutputStream out = null;
        try {
            out = new FileOutputStream(file, false);
        } catch (IOException e) {
            throw new IOException(errorPrefix + ": " + path);
        } finally {
            if (out != null) {
                try {
                    out.close();
                } catch (IOException ignored) {
                }
            }
        }
    }

    public void writeMessage(String json) {
        if (cfg.messagesStdout) appendStdout(json);
        if (!cfg.messagesOut.isEmpty()) {
            appendLine(cfg.messagesOut, json, "chronos-webview: cannot write message");
        }
        if (!cfg.messagesStdout && cfg.messagesOut.isEmpty()) {
            log("message: " + json);
        }
    }

    public void writeEvent(String json) {
        log("event: " + json);
        if (cfg.eventsStdout) appendStdout("@chronos-event " + json);
        if (!cfg.eventsOut.isEmpty()) {
            appendLine(cfg.eventsOut, json, "chronos-webview: cannot write event");
        }
    }

    public void appendStdout(String line) {
        if (cfg.stdoutOut.isEmpty()) {
            log("stdout: " + line);
            return;
        }
        appendLine(cfg.stdoutOut, line, "chronos-webview: cannot write stdout");
    }

    public void appendLine(String path, String line, String errorPrefix) {
        if (path == null || path.isEmpty()) return;
        synchronized (lock) {
            try {
                File file = new File(path);
                File parent = file.getParentFile();
                if (parent != null && !parent.exists()) parent.mkdirs();
                FileOutputStream out = new FileOutputStream(file, true);
                try {
                    out.write((line + "\n").getBytes(StandardCharsets.UTF_8));
                } finally {
                    out.close();
                }
            } catch (IOException e) {
                exitCode = 1;
                writeStderr(errorPrefix + ": " + path);
            }
        }
    }

    public void writeTextFile(String path, String content, String errorPrefix) {
        if (path == null || path.isEmpty()) return;
        synchronized (lock) {
            try {
                File file = new File(path);
                File parent = file.getParentFile();
                if (parent != null && !parent.exists()) parent.mkdirs();
                FileOutputStream out = new FileOutputStream(file, false);
                try {
                    out.write(content.getBytes(StandardCharsets.UTF_8));
                } finally {
                    out.close();
                }
            } catch (IOException e) {
                exitCode = 1;
                writeStderr(errorPrefix + ": " + path);
            }
        }
    }

    public void writeStderr(String line) {
        if (line == null) return;
        if (cfg.stderrOut.isEmpty()) {
            log("stderr: " + line);
            return;
        }
        synchronized (lock) {
            try {
                File file = new File(cfg.stderrOut);
                File parent = file.getParentFile();
                if (parent != null && !parent.exists()) parent.mkdirs();
                FileOutputStream out = new FileOutputStream(file, true);
                try {
                    out.write((line + "\n").getBytes(StandardCharsets.UTF_8));
                } finally {
                    out.close();
                }
            } catch (IOException ignored) {
            }
        }
    }

    public void log(String message) {
        if (cfg.logPath == null || cfg.logPath.isEmpty()) return;
        synchronized (lock) {
            try {
                File file = new File(cfg.logPath);
                File parent = file.getParentFile();
                if (parent != null && !parent.exists()) parent.mkdirs();
                FileOutputStream out = new FileOutputStream(file, true);
                try {
                    String stamp = new SimpleDateFormat("HH:mm:ss.SSS", Locale.US).format(new Date());
                    out.write((stamp + " " + message + "\n").getBytes(StandardCharsets.UTF_8));
                } finally {
                    out.close();
                }
            } catch (IOException ignored) {
            }
        }
    }

    public void writeEvalOut(List<String> results) {
        if (cfg.evalOut.isEmpty()) return;
        StringBuilder content = new StringBuilder();
        for (int i = 0; i < results.size(); i++) {
            if (i > 0) content.append('\n');
            content.append(results.get(i));
        }
        writeTextFile(cfg.evalOut, content.toString(), "chronos-webview: cannot write eval output");
    }

    public void writeResult() {
        if (cfg.resultOut.isEmpty()) return;
        writeTextFile(cfg.resultOut, HostCore.resultJson(exitCode, errorMessage),
                "chronos-webview: cannot write result");
    }
}
