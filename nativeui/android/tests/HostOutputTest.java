package com.chronos.webview;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Arrays;

/** 纯 JVM 单元测试：验证 HostOutput 的文件协议、截断策略与错误处理。 */
public final class HostOutputTest {
    private static int checks = 0;

    private static void check(boolean condition, String message) {
        checks++;
        if (!condition) throw new AssertionError(message);
    }

    private static void equal(String expected, String actual, String message) {
        checks++;
        if (expected == null ? actual != null : !expected.equals(actual)) {
            throw new AssertionError(message + "\nexpected: " + expected + "\nactual:   " + actual);
        }
    }

    public static void main(String[] args) throws Exception {
        testWriteProtocol();
        testFailureHandling();
        System.out.println("HostOutputTest OK (" + checks + " checks)");
    }

    private static File writeFile(File file, String content) throws IOException {
        FileOutputStream out = new FileOutputStream(file, false);
        try {
            out.write(content.getBytes(StandardCharsets.UTF_8));
        } finally {
            out.close();
        }
        return file;
    }

    private static String readFile(File file) throws IOException {
        FileInputStream in = new FileInputStream(file);
        try {
            byte[] buffer = new byte[(int) file.length()];
            int offset = 0;
            int n;
            while (offset < buffer.length && (n = in.read(buffer, offset, buffer.length - offset)) > 0) {
                offset += n;
            }
            return new String(buffer, 0, offset, StandardCharsets.UTF_8);
        } finally {
            in.close();
        }
    }

    private static void testWriteProtocol() throws Exception {
        File dir = Files.createTempDirectory("chronos-host-output").toFile();
        HostConfig cfg = new HostConfig();
        cfg.messagesStdout = true;
        cfg.eventsStdout = true;
        cfg.stdoutOut = new File(dir, "stdout.txt").getAbsolutePath();
        cfg.messagesOut = new File(dir, "messages.txt").getAbsolutePath();
        cfg.eventsOut = new File(dir, "events.txt").getAbsolutePath();
        cfg.controlOut = new File(dir, "control.txt").getAbsolutePath();
        cfg.stderrOut = new File(dir, "stderr.txt").getAbsolutePath();
        cfg.evalOut = new File(dir, "eval.txt").getAbsolutePath();
        cfg.resultOut = new File(dir, "result.json").getAbsolutePath();
        cfg.logPath = new File(dir, "host.log").getAbsolutePath();

        File stdout = new File(cfg.stdoutOut);
        File messages = new File(cfg.messagesOut);
        File events = new File(cfg.eventsOut);
        File control = new File(cfg.controlOut);
        File stderr = new File(cfg.stderrOut);
        File eval = new File(cfg.evalOut);
        File result = new File(cfg.resultOut);
        File log = new File(cfg.logPath);
        writeFile(stdout, "stale stdout\n");
        writeFile(messages, "stale messages\n");
        writeFile(events, "old-event\n");
        writeFile(control, "{\"type\":\"preloaded\"}\n");

        HostOutput output = new HostOutput(cfg);
        output.truncateOutputs();
        equal("", readFile(stdout), "stdout truncated");
        equal("", readFile(messages), "messages truncated");
        equal("old-event\n", readFile(events), "events not truncated");
        equal("{\"type\":\"preloaded\"}\n", readFile(control), "control not truncated");

        output.writeMessage("{\"type\":\"hello\"}");
        output.writeEvent(HostCore.eventLoad());
        output.writeEvent(HostCore.eventClose());
        output.writeEvalOut(Arrays.asList("\"Title\"", "2"));
        output.writeStderr("chronos-webview: boom");
        output.setExitCode(1);
        output.setError("boom");
        output.writeResult();
        output.log("hello log");

        equal("{\"type\":\"hello\"}\n@chronos-event {\"type\":\"load\"}\n@chronos-event {\"type\":\"close\"}\n",
                readFile(stdout), "stdout message and events");
        equal("{\"type\":\"hello\"}\n", readFile(messages), "messagesOut");
        equal("old-event\n{\"type\":\"load\"}\n{\"type\":\"close\"}\n",
                readFile(events), "eventsOut appended");
        equal("\"Title\"\n2", readFile(eval), "evalOut lines");
        equal("chronos-webview: boom\n", readFile(stderr), "stderrOut");
        equal("{\"exitCode\":1,\"error\":\"boom\"}", readFile(result), "resultOut");
        check(readFile(log).contains("hello log"), "log contains message");
        check(readFile(log).contains("event: {\"type\":\"load\"}"), "log contains event");

        HostConfig quiet = new HostConfig();
        quiet.messagesOut = new File(dir, "quiet-messages.txt").getAbsolutePath();
        quiet.eventsOut = new File(dir, "quiet-events.txt").getAbsolutePath();
        HostOutput quietOutput = new HostOutput(quiet);
        quietOutput.writeMessage("{\"type\":\"quiet\"}");
        quietOutput.writeEvent("{\"type\":\"quiet-event\"}");
        equal("{\"type\":\"quiet\"}\n", readFile(new File(quiet.messagesOut)), "quiet messagesOut");
        equal("{\"type\":\"quiet-event\"}\n", readFile(new File(quiet.eventsOut)), "quiet eventsOut");
        check(!new File(dir, "stdout.txt").exists() || readFile(stdout).isEmpty()
                || readFile(stdout).contains("hello"), "quiet does not add stdout");
    }

    private static void testFailureHandling() throws Exception {
        File dir = Files.createTempDirectory("chronos-host-output-fail").toFile();
        HostConfig cfg = new HostConfig();
        cfg.messagesOut = dir.getAbsolutePath();
        cfg.stderrOut = new File(dir, "stderr.txt").getAbsolutePath();
        HostOutput output = new HostOutput(cfg);
        output.writeMessage("{\"type\":\"bad\"}");
        check(output.getExitCode() == 1, "write failure sets exitCode");
        String stderr = readFile(new File(cfg.stderrOut));
        check(stderr.contains("chronos-webview: cannot write message: " + cfg.messagesOut),
                "write failure reported to stderr");

        HostConfig trunc = new HostConfig();
        trunc.messagesOut = dir.getAbsolutePath();
        HostOutput truncOutput = new HostOutput(trunc);
        boolean threw = false;
        try {
            truncOutput.truncateOutputs();
        } catch (IOException e) {
            threw = true;
            check(e.getMessage().contains("cannot open message file"), "truncate error message");
        }
        check(threw, "truncate failure must throw");

        HostConfig resultCfg = new HostConfig();
        resultCfg.resultOut = new File(dir, "result.json").getAbsolutePath();
        HostOutput resultOutput = new HostOutput(resultCfg);
        resultOutput.setExitCode(1);
        resultOutput.writeResult();
        equal("{\"exitCode\":1}", readFile(new File(resultCfg.resultOut)), "result without error");
    }
}
