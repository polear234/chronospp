package com.chronos.webview;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** 纯 JVM 单元测试：不需要 Android SDK 运行，只验证宿主配置与协议文本。 */
public final class HostCoreTest {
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

    public static void main(String[] args) {
        testJsonEscaping();
        testEventsAndResult();
        testBridgeScript();
        testBase64AndPickerIds();
        testParseHostCommand();
        testConfigFromJson();
        testConfigFromExtras();
        System.out.println("HostCoreTest OK (" + checks + " checks)");
    }

    private static void testJsonEscaping() {
        equal("\"a\\\"b\\\\c\\n\\r\\t\"", HostCore.jsonEscape("a\"b\\c\n\r\t"), "escape basic");
        equal("\"\\u0001\\u001f\"", HostCore.jsonEscape("\u0001\u001f"), "escape controls");
        equal("\"你好世界\"", HostCore.jsonEscape("你好世界"), "escape unicode");
        equal("null", HostCore.jsonEscape(null), "escape null");
    }

    private static void testEventsAndResult() {
        equal("{\"type\":\"load\"}", HostCore.eventLoad(), "load event");
        equal("{\"type\":\"close\"}", HostCore.eventClose(), "close event");
        equal("{\"type\":\"title\",\"title\":\"A\\\"B\"}", HostCore.eventTitle("A\"B"), "title event");
        equal("{\"type\":\"resize\",\"width\":700,\"height\":480}",
                HostCore.eventResize(700, 480), "resize event");
        equal("{\"exitCode\":0}", HostCore.resultJson(0, ""), "result ok");
        equal("{\"exitCode\":1,\"error\":\"boom\\nline\"}",
                HostCore.resultJson(1, "boom\nline"), "result error");
        equal("window.__chronosDispatch({\"type\":\"chronos:event\"});",
                HostCore.dispatchScript("{\"type\":\"chronos:event\"}"), "dispatch script");
    }

    private static void testBridgeScript() {
        String js = HostCore.bridgeScript();
        check(js.contains("window.chronos.send"), "bridge send");
        check(js.contains("window.ChronosBridge.send"), "bridge java send");
        check(js.contains("window.ChronosBridge.pickFolder"), "bridge java pickFolder");
        check(js.contains("window.ChronosBridge.pickFile"), "bridge java pickFile");
        check(js.contains("window.__chronosDispatch"), "bridge dispatch");
        check(js.contains("window.__chronosPickResult"), "bridge pick result");
        check(js.contains("window.chronos.on"), "bridge on");
        check(!js.contains("window.chrome.webview"), "bridge must not use Windows API");
        check(!js.contains("window.webkit.messageHandlers"), "bridge must not use WebKitGTK API");
    }

    private static void testBase64AndPickerIds() {
        equal("测试标题", HostCore.decodeBase64Utf8("5rWL6K+V5qCH6aKY"), "base64 utf8");
        equal(null, HostCore.decodeBase64Utf8("***"), "base64 invalid");
        check(HostCore.isValidPickerId("12"), "valid picker id");
        check(!HostCore.isValidPickerId("12;alert(1)"), "invalid picker id");
        check(!HostCore.isValidPickerId(""), "empty picker id");
        equal("window.__chronosPickResult(7, \"C:\\\\tmp\\\\a b.txt\");",
                HostCore.pickResultScript("7", "C:\\tmp\\a b.txt"), "pick result script");
        equal("window.__chronosPickResult(7, null);",
                HostCore.pickResultScript("7", null), "pick result cancel");
        equal("window.__chronosPickResult(null, null);",
                HostCore.pickResultScript("bad id", null), "pick result invalid id");
    }

    private static void testParseHostCommand() {
        HostCore.HostCommand title = HostCore.parseHostCommand("setTitle 5rWL6K+V5qCH6aKY");
        check(title != null && title.action.equals("setTitle") && title.text.equals("测试标题"),
                "parse setTitle");
        HostCore.HostCommand eval = HostCore.parseHostCommand("eval MSsx");
        check(eval != null && eval.action.equals("eval") && eval.text.equals("1+1"),
                "parse eval");
        HostCore.HostCommand size = HostCore.parseHostCommand("setSize 700 480");
        check(size != null && size.width == 700 && size.height == 480, "parse setSize");
        HostCore.HostCommand clamped = HostCore.parseHostCommand("setSize 50 20");
        check(clamped != null && clamped.width == 100 && clamped.height == 100, "clamp setSize");
        HostCore.HostCommand spaced = HostCore.parseHostCommand("setSize   700   480");
        check(spaced != null && spaced.width == 700 && spaced.height == 480, "spaced setSize");
        check(HostCore.parseHostCommand("setSize 700") == null, "setSize missing height");
        check(HostCore.parseHostCommand("setSize 700 x") == null, "setSize bad number");
        check(HostCore.parseHostCommand("setSize 700 480 9") == null, "setSize extra arg");
        check(HostCore.parseHostCommand("setTitle ") == null, "setTitle empty");
        check(HostCore.parseHostCommand("setTitle ***") == null, "setTitle bad base64");
        check(HostCore.parseHostCommand("eval") == null, "eval empty");
        check(HostCore.parseHostCommand("unknown x") == null, "unknown command");
        check(HostCore.parseHostCommand(null) == null, "null command");
        check(HostCore.parseHostCommand("") == null, "empty command");
        HostCore.HostCommand close = HostCore.parseHostCommand("close\r");
        check(close != null && close.action.equals("close"), "close with CR");
        for (String action : new String[]{"minimize", "maximize", "restore", "hide"}) {
            HostCore.HostCommand cmd = HostCore.parseHostCommand(action);
            check(cmd != null && cmd.action.equals(action), "parse " + action);
        }
    }

    private static void testConfigFromJson() {
        String json = "{\n"
                + "  \"title\": \"演示 \\\"A\\\"\",\n"
                + "  \"width\": 640, \"height\": 420,\n"
                + "  \"htmlFile\": \"/tmp/page.html\",\n"
                + "  \"evalJs\": [\"1+1\", \"document.title\"],\n"
                + "  \"evalOut\": \"/tmp/eval.txt\",\n"
                + "  \"messagesOut\": \"/tmp/messages.txt\",\n"
                + "  \"eventsOut\": \"/tmp/events.txt\",\n"
                + "  \"controlOut\": \"/tmp/control.txt\",\n"
                + "  \"stdoutOut\": \"/tmp/stdout.txt\",\n"
                + "  \"stderrOut\": \"/tmp/stderr.txt\",\n"
                + "  \"resultOut\": \"/tmp/result.json\",\n"
                + "  \"log\": \"/tmp/host.log\",\n"
                + "  \"dataDir\": \"/tmp/data\",\n"
                + "  \"messagesStdout\": true,\n"
                + "  \"eventsStdout\": 1,\n"
                + "  \"autoCloseMs\": 3000,\n"
                + "  \"pickerTest\": \"/tmp/picked\",\n"
                + "  \"pickerCancel\": \"0\",\n"
                + "  \"pickerFileTest\": \"/tmp/file.txt\",\n"
                + "  \"pickerFileCancel\": \"1\",\n"
                + "  \"pickOut\": \"/tmp/pick.txt\"\n"
                + "}\n";
        HostConfig cfg = HostConfig.fromJson(json);
        equal("演示 \"A\"", cfg.title, "json title");
        check(cfg.width == 640 && cfg.height == 420, "json width/height");
        equal("/tmp/page.html", cfg.htmlFile, "json htmlFile");
        check(cfg.evalJs.size() == 2 && cfg.evalJs.get(1).equals("document.title"), "json evalJs");
        equal("/tmp/eval.txt", cfg.evalOut, "json evalOut");
        equal("/tmp/stdout.txt", cfg.stdoutOut, "json stdoutOut");
        check(cfg.messagesStdout && cfg.eventsStdout, "json stdout booleans");
        check(cfg.autoCloseMs == 3000, "json autoCloseMs");
        check(cfg.pickerTest.equals("/tmp/picked"), "json pickerTest");
        check(cfg.pickerFileCancel.equals("1"), "json pickerFileCancel");
        check(!cfg.pickFolder && !cfg.pickFile, "json pick flags default false");
        HostConfig clamped = HostConfig.fromJson("{\"width\":1,\"height\":2,\"autoCloseMs\":-5}");
        check(clamped.width == 100 && clamped.height == 100 && clamped.autoCloseMs == 0, "clamp");
        boolean threw = false;
        try {
            HostConfig.fromJson("{\"title\":");
        } catch (IllegalArgumentException e) {
            threw = true;
        }
        check(threw, "invalid json must throw");
    }

    private static void testConfigFromExtras() {
        Map<String, Object> extras = new HashMap<String, Object>();
        extras.put("--title", "Extras");
        extras.put("CHRONOS_WEBVIEW_EVAL_OUT", "/tmp/eval2.txt");
        extras.put("CHRONOS_WEBVIEW_MESSAGES_STDOUT", "1");
        extras.put("CHRONOS_WEBVIEW_EVENTS_STDOUT", "true");
        extras.put("htmlFile", "/tmp/from-extras.html");
        extras.put("evalJs", new String[]{"a", "b"});
        extras.put("autoCloseMs", "2500");
        extras.put("pickFolder", true);
        HostConfig cfg = new HostConfig();
        cfg.title = "Base";
        cfg.width = 500;
        cfg.applyMap(extras);
        equal("Extras", cfg.title, "extras title");
        check(cfg.width == 500 && cfg.height == 700, "unspecified fields keep base values");
        equal("/tmp/eval2.txt", cfg.evalOut, "extras env style key");
        check(cfg.messagesStdout && cfg.eventsStdout, "extras stdout booleans");
        equal("/tmp/from-extras.html", cfg.htmlFile, "extras htmlFile");
        check(cfg.evalJs.size() == 2 && cfg.evalJs.get(0).equals("a"), "extras evalJs array");
        check(cfg.autoCloseMs == 2500, "extras autoCloseMs");
        check(cfg.pickFolder && !cfg.pickFile, "extras pickFolder");
        List<String> list = new ArrayList<String>();
        list.add("x");
        Map<String, Object> listExtras = new HashMap<String, Object>();
        listExtras.put("eval-js", list);
        HostConfig cfg2 = HostConfig.fromMap(listExtras);
        check(cfg2.evalJs.size() == 1 && cfg2.evalJs.get(0).equals("x"), "extras evalJs list");
        equal("evalout", HostConfig.normalizeKey("CHRONOS_WEBVIEW_EVAL_OUT"), "normalize env key");
        equal("htmlfile", HostConfig.normalizeKey("--html-file"), "normalize flag key");
        equal("messagesstdout", HostConfig.normalizeKey("messagesStdout"), "normalize camel key");
    }
}
