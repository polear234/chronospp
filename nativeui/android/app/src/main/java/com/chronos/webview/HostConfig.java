package com.chronos.webview;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/**
 * Android 宿主配置（纯 Java，可在 JVM 上单测，不依赖 Android 类）。
 *
 * 配置来源有两种：
 * 1. Intent extras（键名支持 title / --title / CHRONOS_WEBVIEW_EVAL_OUT 等写法）；
 * 2. request JSON 文件（通过 Intent extra "request" 传入路径）。
 *
 * 键名归一化规则：去掉 CHRONOS_WEBVIEW_ 前缀、转小写、去掉非字母数字字符。
 * 例如 CHRONOS_WEBVIEW_EVAL_OUT、evalOut、--eval-out 都归一化为 evalout。
 */
public final class HostConfig {
    public String title = "Chronospp";
    public int width = 1024;
    public int height = 700;
    public String url = "";
    public String htmlFile = "";
    public final List<String> evalJs = new ArrayList<String>();
    public String evalOut = "";
    public String messagesOut = "";
    public String eventsOut = "";
    public String controlOut = "";
    public String logPath = "";
    public String dataDir = "";
    public String stdoutOut = "";
    public String stderrOut = "";
    public String resultOut = "";
    public String pickerTest = "";
    public String pickerCancel = "";
    public String pickerFileTest = "";
    public String pickerFileCancel = "";
    public String pickOut = "";
    public boolean messagesStdout;
    public boolean eventsStdout;
    public int autoCloseMs;
    public boolean pickFolder;
    public boolean pickFile;

    public HostConfig() {}

    public static HostConfig fromJson(String text) {
        Object value = new JsonParser(text).parseDocument();
        if (!(value instanceof Map)) {
            throw new IllegalArgumentException("request JSON must be an object");
        }
        HostConfig cfg = new HostConfig();
        cfg.applyMap(castMap(value));
        return cfg;
    }

    public static HostConfig fromMap(Map<String, Object> values) {
        HostConfig cfg = new HostConfig();
        cfg.applyMap(values);
        return cfg;
    }

    /** 把一份配置映射叠加到当前配置上；未出现的键保持原值。 */
    public void applyMap(Map<String, Object> values) {
        if (values == null) return;
        for (Map.Entry<String, Object> entry : values.entrySet()) {
            apply(normalizeKey(entry.getKey()), entry.getValue());
        }
        clamp();
    }

    private void apply(String key, Object value) {
        if (key.isEmpty() || value == null) return;
        switch (key) {
            case "title":
                title = asString(value, title);
                break;
            case "width":
                width = asInt(value, width);
                break;
            case "height":
                height = asInt(value, height);
                break;
            case "url":
                url = asString(value, url);
                break;
            case "htmlfile":
                htmlFile = asString(value, htmlFile);
                break;
            case "evaljs":
                applyEvalScripts(value);
                break;
            case "evalout":
                evalOut = asString(value, evalOut);
                break;
            case "messagesout":
                messagesOut = asString(value, messagesOut);
                break;
            case "eventsout":
                eventsOut = asString(value, eventsOut);
                break;
            case "controlout":
                controlOut = asString(value, controlOut);
                break;
            case "log":
                logPath = asString(value, logPath);
                break;
            case "datadir":
                dataDir = asString(value, dataDir);
                break;
            case "stdoutout":
                stdoutOut = asString(value, stdoutOut);
                break;
            case "stderrout":
                stderrOut = asString(value, stderrOut);
                break;
            case "resultout":
                resultOut = asString(value, resultOut);
                break;
            case "messagesstdout":
                messagesStdout = asBool(value, messagesStdout);
                break;
            case "eventsstdout":
                eventsStdout = asBool(value, eventsStdout);
                break;
            case "autoclosems":
                autoCloseMs = asInt(value, autoCloseMs);
                break;
            case "pickertest":
                pickerTest = asString(value, pickerTest);
                break;
            case "pickercancel":
                pickerCancel = asString(value, pickerCancel);
                break;
            case "pickerfiletest":
                pickerFileTest = asString(value, pickerFileTest);
                break;
            case "pickerfilecancel":
                pickerFileCancel = asString(value, pickerFileCancel);
                break;
            case "pickout":
                pickOut = asString(value, pickOut);
                break;
            case "pickfolder":
                pickFolder = asBool(value, pickFolder);
                break;
            case "pickfile":
                pickFile = asBool(value, pickFile);
                break;
            default:
                // request、未知字段忽略
                break;
        }
    }

    private void applyEvalScripts(Object value) {
        evalJs.clear();
        if (value instanceof List) {
            for (Object item : (List<?>) value) {
                if (item != null) evalJs.add(String.valueOf(item));
            }
        } else if (value instanceof Object[]) {
            for (Object item : (Object[]) value) {
                if (item != null) evalJs.add(String.valueOf(item));
            }
        } else if (value instanceof String) {
            evalJs.add((String) value);
        } else {
            evalJs.add(String.valueOf(value));
        }
    }

    private void clamp() {
        if (width < 100) width = 100;
        if (height < 100) height = 100;
        if (autoCloseMs < 0) autoCloseMs = 0;
    }

    public static String normalizeKey(String raw) {
        if (raw == null) return "";
        String s = raw.trim().toLowerCase(Locale.ROOT);
        if (s.startsWith("--")) s = s.substring(2);
        if (s.startsWith("chronos_webview_")) s = s.substring("chronos_webview_".length());
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (Character.isLetterOrDigit(c)) b.append(c);
        }
        return b.toString();
    }

    private static String asString(Object value, String fallback) {
        return value == null ? fallback : String.valueOf(value);
    }

    private static int asInt(Object value, int fallback) {
        if (value instanceof Number) return ((Number) value).intValue();
        if (value instanceof Boolean) return ((Boolean) value) ? 1 : 0;
        if (value instanceof String) {
            try {
                return Integer.parseInt(((String) value).trim());
            } catch (NumberFormatException ignored) {
                return fallback;
            }
        }
        return fallback;
    }

    private static boolean asBool(Object value, boolean fallback) {
        if (value instanceof Boolean) return (Boolean) value;
        if (value instanceof Number) return ((Number) value).intValue() != 0;
        if (value instanceof String) {
            String s = ((String) value).trim().toLowerCase(Locale.ROOT);
            if (s.equals("1") || s.equals("true") || s.equals("yes") || s.equals("on")) return true;
            if (s.equals("0") || s.equals("false") || s.equals("no") || s.equals("off") || s.isEmpty()) return false;
        }
        return fallback;
    }

    @SuppressWarnings("unchecked")
    private static Map<String, Object> castMap(Object value) {
        return (Map<String, Object>) value;
    }

    /** 只支持宿主 request 文件需要的 JSON 子集，避免依赖 org.json / Android。 */
    private static final class JsonParser {
        private final String text;
        private int pos;

        JsonParser(String text) {
            this.text = text == null ? "" : text;
        }

        Object parseDocument() {
            skipWhitespace();
            Object value = parseValue();
            skipWhitespace();
            if (pos != text.length()) {
                throw error("unexpected trailing content");
            }
            return value;
        }

        private Object parseValue() {
            skipWhitespace();
            if (pos >= text.length()) throw error("unexpected end of JSON");
            char c = text.charAt(pos);
            switch (c) {
                case '{':
                    return parseObject();
                case '[':
                    return parseArray();
                case '"':
                    return parseString();
                case 't':
                    expectLiteral("true");
                    return Boolean.TRUE;
                case 'f':
                    expectLiteral("false");
                    return Boolean.FALSE;
                case 'n':
                    expectLiteral("null");
                    return null;
                default:
                    if (c == '-' || (c >= '0' && c <= '9')) return parseNumber();
                    throw error("unexpected character '" + c + "'");
            }
        }

        private Map<String, Object> parseObject() {
            Map<String, Object> map = new LinkedHashMap<String, Object>();
            pos++; // {
            skipWhitespace();
            if (peek('}')) {
                pos++;
                return map;
            }
            while (true) {
                skipWhitespace();
                if (!peek('"')) throw error("object key must be a string");
                String key = parseString();
                skipWhitespace();
                expectChar(':');
                Object value = parseValue();
                map.put(key, value);
                skipWhitespace();
                if (peek('}')) {
                    pos++;
                    return map;
                }
                expectChar(',');
            }
        }

        private List<Object> parseArray() {
            List<Object> list = new ArrayList<Object>();
            pos++; // [
            skipWhitespace();
            if (peek(']')) {
                pos++;
                return list;
            }
            while (true) {
                list.add(parseValue());
                skipWhitespace();
                if (peek(']')) {
                    pos++;
                    return list;
                }
                expectChar(',');
            }
        }

        private String parseString() {
            expectChar('"');
            StringBuilder b = new StringBuilder();
            while (pos < text.length()) {
                char c = text.charAt(pos++);
                if (c == '"') return b.toString();
                if (c != '\\') {
                    b.append(c);
                    continue;
                }
                if (pos >= text.length()) throw error("unterminated escape");
                char esc = text.charAt(pos++);
                switch (esc) {
                    case '"': b.append('"'); break;
                    case '\\': b.append('\\'); break;
                    case '/': b.append('/'); break;
                    case 'b': b.append('\b'); break;
                    case 'f': b.append('\f'); break;
                    case 'n': b.append('\n'); break;
                    case 'r': b.append('\r'); break;
                    case 't': b.append('\t'); break;
                    case 'u':
                        if (pos + 4 > text.length()) throw error("bad unicode escape");
                        String hex = text.substring(pos, pos + 4);
                        try {
                            b.append((char) Integer.parseInt(hex, 16));
                        } catch (NumberFormatException e) {
                            throw error("bad unicode escape");
                        }
                        pos += 4;
                        break;
                    default:
                        throw error("bad escape \\" + esc);
                }
            }
            throw error("unterminated string");
        }

        private Object parseNumber() {
            int start = pos;
            if (peek('-')) pos++;
            while (pos < text.length() && Character.isDigit(text.charAt(pos))) pos++;
            boolean floating = false;
            if (peek('.')) {
                floating = true;
                pos++;
                while (pos < text.length() && Character.isDigit(text.charAt(pos))) pos++;
            }
            if (peek('e') || peek('E')) {
                floating = true;
                pos++;
                if (peek('+') || peek('-')) pos++;
                while (pos < text.length() && Character.isDigit(text.charAt(pos))) pos++;
            }
            String token = text.substring(start, pos);
            if (token.isEmpty() || token.equals("-")) throw error("bad number");
            try {
                if (floating) return Double.parseDouble(token);
                return Long.parseLong(token);
            } catch (NumberFormatException e) {
                throw error("bad number");
            }
        }

        private void expectLiteral(String literal) {
            if (!text.startsWith(literal, pos)) throw error("expected " + literal);
            pos += literal.length();
        }

        private void expectChar(char c) {
            skipWhitespace();
            if (pos >= text.length() || text.charAt(pos) != c) {
                throw error("expected '" + c + "'");
            }
            pos++;
        }

        private boolean peek(char c) {
            return pos < text.length() && text.charAt(pos) == c;
        }

        private void skipWhitespace() {
            while (pos < text.length()) {
                char c = text.charAt(pos);
                if (c == ' ' || c == '\n' || c == '\r' || c == '\t') pos++;
                else break;
            }
        }

        private IllegalArgumentException error(String message) {
            return new IllegalArgumentException("invalid request JSON at " + pos + ": " + message);
        }
    }
}
