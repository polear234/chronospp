package com.chronos.webview;

import java.nio.charset.StandardCharsets;
import java.util.Base64;

/** Android 宿主协议核心（纯 Java，可在 JVM 上单测）。 */
public final class HostCore {
    private HostCore() {}

    /** JSON 字符串转义（带双引号），对齐 Windows/Linux 宿主的 JsonEscape/json_quote。 */
    public static String jsonEscape(String value) {
        if (value == null) return "null";
        StringBuilder sb = new StringBuilder(value.length() + 2);
        sb.append('"');
        for (int i = 0; i < value.length(); i++) {
            char c = value.charAt(i);
            switch (c) {
                case '\\': sb.append("\\\\"); break;
                case '"': sb.append("\\\""); break;
                case '\n': sb.append("\\n"); break;
                case '\r': sb.append("\\r"); break;
                case '\t': sb.append("\\t"); break;
                case '\b': sb.append("\\b"); break;
                case '\f': sb.append("\\f"); break;
                default:
                    if (c < 0x20) {
                        sb.append(String.format("\\u%04x", (int) c));
                    } else {
                        sb.append(c);
                    }
                    break;
            }
        }
        sb.append('"');
        return sb.toString();
    }

    public static String eventLoad() { return "{\"type\":\"load\"}"; }
    public static String eventClose() { return "{\"type\":\"close\"}"; }
    public static String eventTitle(String title) {
        return "{\"type\":\"title\",\"title\":" + jsonEscape(title) + "}";
    }
    public static String eventResize(int width, int height) {
        return "{\"type\":\"resize\",\"width\":" + width + ",\"height\":" + height + "}";
    }
    public static String eventMinimize() { return "{\"type\":\"minimize\"}"; }
    public static String eventMaximize() { return "{\"type\":\"maximize\"}"; }
    public static String eventRestore() { return "{\"type\":\"restore\"}"; }
    public static String eventHide() { return "{\"type\":\"hide\"}"; }
    public static String eventShow() { return "{\"type\":\"show\"}"; }

    public static String resultJson(int exitCode, String error) {
        if (exitCode == 0) return "{\"exitCode\":0}";
        StringBuilder sb = new StringBuilder();
        sb.append("{\"exitCode\":").append(exitCode);
        if (error != null && !error.isEmpty()) {
            sb.append(",\"error\":").append(jsonEscape(error));
        }
        sb.append('}');
        return sb.toString();
    }

    public static String dispatchScript(String eventJsonLine) {
        return "window.__chronosDispatch(" + eventJsonLine + ");";
    }

    public static String pickResultScript(String id, String path) {
        String safeId = isValidPickerId(id) ? id : "null";
        return "window.__chronosPickResult(" + safeId + ", "
                + (path == null ? "null" : jsonEscape(path)) + ");";
    }

    public static boolean isValidPickerId(String id) {
        if (id == null || id.isEmpty()) return false;
        int start = id.charAt(0) == '-' ? 1 : 0;
        if (start == id.length()) return false;
        for (int i = start; i < id.length(); i++) {
            if (!Character.isDigit(id.charAt(i))) return false;
        }
        return true;
    }

    /** 解码 @chronos-host 命令里的 Base64 文本（UTF-8）；非法时返回 null。 */
    public static String decodeBase64Utf8(String text) {
        if (text == null) return null;
        try {
            byte[] bytes = Base64.getDecoder().decode(text.trim());
            return new String(bytes, StandardCharsets.UTF_8);
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    /** 解析 @chronos-host 控制命令；格式或 Base64 非法时返回 null（调用方忽略该行）。 */
    public static HostCommand parseHostCommand(String command) {
        if (command == null) return null;
        String line = command;
        if (line.endsWith("\r")) line = line.substring(0, line.length() - 1);
        if (line.isEmpty()) return null;
        int space = line.indexOf(' ');
        String action = space < 0 ? line : line.substring(0, space);
        String rest = space < 0 ? "" : line.substring(space + 1);
        if ("setTitle".equals(action) || "eval".equals(action)) {
            if (rest.isEmpty()) return null;
            String text = decodeBase64Utf8(rest);
            if (text == null) return null;
            return new HostCommand(action, text, 0, 0);
        }
        if ("setSize".equals(action)) {
            String trimmed = rest.trim();
            if (trimmed.isEmpty()) return null;
            String[] parts = trimmed.split("\\s+");
            if (parts.length != 2) return null;
            try {
                int w = Integer.parseInt(parts[0]);
                int h = Integer.parseInt(parts[1]);
                if (w < 100) w = 100;
                if (h < 100) h = 100;
                return new HostCommand(action, "", w, h);
            } catch (NumberFormatException e) {
                return null;
            }
        }
        if ("close".equals(action) || "minimize".equals(action) || "maximize".equals(action)
                || "restore".equals(action) || "hide".equals(action)) {
            return new HostCommand(action, "", 0, 0);
        }
        return null;
    }

    public static final class HostCommand {
        public final String action;
        public final String text;
        public final int width;
        public final int height;

        HostCommand(String action, String text, int width, int height) {
            this.action = action;
            this.text = text;
            this.width = width;
            this.height = height;
        }
    }

    /**
     * 注入页面的桥接脚本（对齐 Windows/Linux 宿主，使用 Android JavascriptInterface）。
     * window.chronos.send(message) 把对象 JSON.stringify 后交给 Java 侧；
     * pickFolder/pickFile 直接调用 Java 侧原生选择器，结果通过 __chronosPickResult 回到 Promise。
     */
    public static String bridgeScript() {
        return "(function(){\n"
            + "  window.chronos = window.chronos || {};\n"
            + "  window.chronos._pending = window.chronos._pending || {};\n"
            + "  window.chronos._nextId = window.chronos._nextId || 1;\n"
            + "  window.chronos._handlers = window.chronos._handlers || {};\n"
            + "  window.chronos.send = function(message){\n"
            + "    var payload = JSON.stringify(message);\n"
            + "    if (payload === undefined) payload = 'null';\n"
            + "    window.ChronosBridge.send(payload);\n"
            + "  };\n"
            + "  window.chronos.on = function(name, callback){\n"
            + "    if (typeof callback !== 'function') return function(){};\n"
            + "    var list = window.chronos._handlers[name] || (window.chronos._handlers[name] = []);\n"
            + "    list.push(callback);\n"
            + "    return function(){ var index = list.indexOf(callback); if (index >= 0) list.splice(index, 1); };\n"
            + "  };\n"
            + "  window.__chronosDispatch = function(data){\n"
            + "    if (!data) return;\n"
            + "    if (data.type === 'chronos:pickFolderResult' || data.type === 'chronos:pickFileResult') {\n"
            + "      if (window.chronos._pending[data.id]) {\n"
            + "        var resolve = window.chronos._pending[data.id];\n"
            + "        delete window.chronos._pending[data.id];\n"
            + "        resolve(data.canceled ? null : data.path);\n"
            + "      }\n"
            + "    }\n"
            + "    if (data.type === 'chronos:event') {\n"
            + "      var handlers = window.chronos._handlers[data.name];\n"
            + "      if (handlers) {\n"
            + "        for (var i = 0; i < handlers.length; i++) {\n"
            + "          try { handlers[i](data.data); } catch (err) { if (window.console) console.error(err); }\n"
            + "        }\n"
            + "      }\n"
            + "    }\n"
            + "  };\n"
            + "  window.__chronosPickResult = function(id, path) {\n"
            + "    if (window.chronos._pending[id]) {\n"
            + "      var resolve = window.chronos._pending[id];\n"
            + "      delete window.chronos._pending[id];\n"
            + "      resolve(path === undefined ? null : path);\n"
            + "    }\n"
            + "  };\n"
            + "  window.chronos.pickFolder = function(){\n"
            + "    return new Promise(function(resolve){\n"
            + "      var id = window.chronos._nextId++;\n"
            + "      window.chronos._pending[id] = resolve;\n"
            + "      window.ChronosBridge.pickFolder(String(id));\n"
            + "    });\n"
            + "  };\n"
            + "  window.chronos.pickFile = function(){\n"
            + "    return new Promise(function(resolve){\n"
            + "      var id = window.chronos._nextId++;\n"
            + "      window.chronos._pending[id] = resolve;\n"
            + "      window.ChronosBridge.pickFile(String(id));\n"
            + "    });\n"
            + "  };\n"
            + "})();\n";
    }
}
