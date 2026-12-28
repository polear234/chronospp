/*
 * Chronospp Linux native window host (GTK3 + WebKit2GTK 4.1).
 *
 * Protocol-compatible with nativeui/windows/ChronosWebView.cs:
 *   --title/--width/--height/--url/--html-file/--eval-js (repeatable)
 *   --pick-folder/--pick-file/--auto-close-ms
 *   CHRONOS_WEBVIEW_{AUTO_CLOSE_MS,DATA,EVAL_OUT,MESSAGES_OUT,MESSAGES_STDOUT,
 *                    EVENTS_OUT,EVENTS_STDOUT,CONTROL_OUT,LOG,PICKER_TEST,
 *                    PICKER_CANCEL,PICKER_FILE_TEST,PICKER_FILE_CANCEL}
 */

#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <jsc/jsc.h>

#include <errno.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define WINDOW_MIN_WIDTH 320
#define WINDOW_MIN_HEIGHT 240
#define HOST_EVENT_PREFIX "@chronos-event "
#define HOST_COMMAND_PREFIX "@chronos-host "

typedef enum {
    WIN_STATE_NORMAL = 0,
    WIN_STATE_MINIMIZED = 1,
    WIN_STATE_MAXIMIZED = 2
} WindowState;

typedef struct {
    GtkWidget *window;
    WebKitWebView *webview;
    WebKitUserContentManager *content_manager;

    gchar *title;
    gint width;
    gint height;
    gchar *url;
    gchar *html_file;
    GPtrArray *eval_scripts;

    gchar *eval_out;
    gchar *messages_out;
    gchar *events_out;
    gchar *control_out;
    gboolean messages_stdout;
    gboolean events_stdout;
    gint auto_close_ms;

    guint auto_close_timer;
    guint control_timer;
    goffset control_offset;
    GString *control_pending;

    gboolean events_ready;
    gboolean page_loaded;
    gboolean initial_load_done;
    gboolean load_failed;
    gboolean closed;
    gboolean close_emitted;
    gboolean in_main_loop;
    gboolean visible;
    gint window_state;
    gint last_width;
    gint last_height;
    gchar *last_title;
    gint64 suppress_resize_until;

    guint eval_index;
    GPtrArray *eval_results;
    GQueue *pending_js;
    gboolean flushing_js;

    int exit_code;
} HostApp;

static const gchar *BRIDGE_SCRIPT =
    "(function(){\n"
    "  window.chronos = window.chronos || {};\n"
    "  window.chronos._pending = window.chronos._pending || {};\n"
    "  window.chronos._nextId = window.chronos._nextId || 1;\n"
    "  window.chronos._handlers = window.chronos._handlers || {};\n"
    "  window.chronos.send = function(message){ window.webkit.messageHandlers.chronos.postMessage(message); };\n"
    "  window.chronos.on = function(name, callback){\n"
    "    if (typeof callback !== 'function') return function(){};\n"
    "    var list = window.chronos._handlers[name] || (window.chronos._handlers[name] = []);\n"
    "    list.push(callback);\n"
    "    return function(){ var index = list.indexOf(callback); if (index >= 0) list.splice(index, 1); };\n"
    "  };\n"
    "  window.__chronosDispatch = function(data){\n"
    "    if (!data) return;\n"
    "    if (data.type === 'chronos:pickFolderResult' || data.type === 'chronos:pickFileResult') {\n"
    "      if (window.chronos._pending[data.id]) {\n"
    "        var resolve = window.chronos._pending[data.id];\n"
    "        delete window.chronos._pending[data.id];\n"
    "        resolve(data.canceled ? null : data.path);\n"
    "      }\n"
    "    }\n"
    "    if (data.type === 'chronos:event') {\n"
    "      var handlers = window.chronos._handlers[data.name];\n"
    "      if (handlers) {\n"
    "        for (var i = 0; i < handlers.length; i++) {\n"
    "          try { handlers[i](data.data); } catch (err) { if (window.console) console.error(err); }\n"
    "        }\n"
    "      }\n"
    "    }\n"
    "  };\n"
    "  window.__chronosPickResult = function(id, path) {\n"
    "    if (window.chronos._pending[id]) {\n"
    "      var resolve = window.chronos._pending[id];\n"
    "      delete window.chronos._pending[id];\n"
    "      resolve(path === undefined ? null : path);\n"
    "    }\n"
    "  };\n"
    "  window.chronos.pickFolder = function(){\n"
    "    return new Promise(function(resolve){\n"
    "      var id = window.chronos._nextId++;\n"
    "      window.chronos._pending[id] = resolve;\n"
    "      window.webkit.messageHandlers.chronosPicker.postMessage('pickFolder:' + id);\n"
    "    });\n"
    "  };\n"
    "  window.chronos.pickFile = function(){\n"
    "    return new Promise(function(resolve){\n"
    "      var id = window.chronos._nextId++;\n"
    "      window.chronos._pending[id] = resolve;\n"
    "      window.webkit.messageHandlers.chronosPicker.postMessage('pickFile:' + id);\n"
    "    });\n"
    "  };\n"
    "})();\n";

static void host_log(HostApp *app, const gchar *fmt, ...)
{
    (void)app;
    const gchar *path = g_getenv("CHRONOS_WEBVIEW_LOG");
    if (!path || !*path) return;
    va_list ap;
    va_start(ap, fmt);
    gchar *message = g_strdup_vprintf(fmt, ap);
    va_end(ap);
    GDateTime *now = g_date_time_new_now_local();
    gchar *stamp = now ? g_date_time_format(now, "%H:%M:%S") : g_strdup("");
    FILE *file = fopen(path, "ab");
    if (file) {
        fprintf(file, "%s %s\n", stamp ? stamp : "", message ? message : "");
        fclose(file);
    }
    g_free(stamp);
    if (now) g_date_time_unref(now);
    g_free(message);
}

static void write_stdout_text(const gchar *text)
{
    if (!text) return;
    const gchar *p = text;
    size_t remaining = strlen(text);
    while (remaining > 0) {
        ssize_t written = write(STDOUT_FILENO, p, remaining);
        if (written < 0) {
            if (errno == EINTR) continue;
            break;
        }
        p += written;
        remaining -= (size_t)written;
    }
}

static gboolean append_text_file(const gchar *path, const gchar *text)
{
    FILE *file = fopen(path, "ab");
    if (!file) return FALSE;
    size_t len = strlen(text);
    gboolean ok = fwrite(text, 1, len, file) == len;
    if (fclose(file) != 0) ok = FALSE;
    return ok;
}

static gboolean write_text_file(const gchar *path, const gchar *text)
{
    FILE *file = fopen(path, "wb");
    if (!file) return FALSE;
    size_t len = strlen(text);
    gboolean ok = fwrite(text, 1, len, file) == len;
    if (fclose(file) != 0) ok = FALSE;
    return ok;
}

static gchar *json_quote(const gchar *value)
{
    GString *out = g_string_new("\"");
    if (!value) value = "";
    for (const unsigned char *p = (const unsigned char *)value; *p; p++) {
        switch (*p) {
        case '\\': g_string_append(out, "\\\\"); break;
        case '"': g_string_append(out, "\\\""); break;
        case '\b': g_string_append(out, "\\b"); break;
        case '\f': g_string_append(out, "\\f"); break;
        case '\n': g_string_append(out, "\\n"); break;
        case '\r': g_string_append(out, "\\r"); break;
        case '\t': g_string_append(out, "\\t"); break;
        default:
            if (*p < 0x20) g_string_append_printf(out, "\\u%04x", *p);
            else g_string_append_c(out, (gchar)*p);
            break;
        }
    }
    g_string_append_c(out, '"');
    return g_string_free(out, FALSE);
}

static void write_event_json(HostApp *app, const gchar *json)
{
    host_log(app, "event: %s out=%s", json, app->events_out ? app->events_out : "<null>");
    if (app->events_stdout) {
        gchar *line = g_strdup_printf(HOST_EVENT_PREFIX "%s\n", json);
        write_stdout_text(line);
        g_free(line);
    }
    if (app->events_out && *app->events_out) {
        gchar *line = g_strdup_printf("%s\n", json);
        if (!append_text_file(app->events_out, line)) {
            fprintf(stderr, "chronos-webview: cannot write event: %s\n", app->events_out);
            app->exit_code = 1;
        }
        g_free(line);
    }
}

static void write_message_line(HostApp *app, const gchar *json)
{
    host_log(app, "message: %s", json);
    if (app->messages_stdout) {
        gchar *line = g_strdup_printf("%s\n", json);
        write_stdout_text(line);
        g_free(line);
    }
    if (app->messages_out && *app->messages_out) {
        gchar *line = g_strdup_printf("%s\n", json);
        if (!append_text_file(app->messages_out, line)) {
            fprintf(stderr, "chronos-webview: cannot write message: %s\n", app->messages_out);
            app->exit_code = 1;
        }
        g_free(line);
    }
}

static gchar *decode_base64_text(const gchar *text)
{
    gsize len = 0;
    guchar *data = g_base64_decode(text ? text : "", &len);
    if (!data) return g_strdup("");
    gchar *out = g_strndup((const gchar *)data, len);
    g_free(data);
    return out;
}

static void evaluate_js_now(HostApp *app, const gchar *script)
{
    if (!app->webview || !script) return;
    webkit_web_view_evaluate_javascript(app->webview, script, -1, NULL, NULL, NULL, NULL, NULL);
}

static void run_js_script(HostApp *app, const gchar *script)
{
    if (!script) return;
    if (app->page_loaded && app->webview) {
        evaluate_js_now(app, script);
    } else {
        g_queue_push_tail(app->pending_js, g_strdup(script));
    }
}

static void flush_pending_js(HostApp *app)
{
    if (app->flushing_js) return;
    app->flushing_js = TRUE;
    while (!g_queue_is_empty(app->pending_js)) {
        gchar *script = g_queue_pop_head(app->pending_js);
        evaluate_js_now(app, script);
        g_free(script);
    }
    app->flushing_js = FALSE;
}

static gchar *choose_folder(HostApp *app)
{
    const gchar *test_path = g_getenv("CHRONOS_WEBVIEW_PICKER_TEST");
    if (test_path && *test_path) return g_strdup(test_path);
    if (g_strcmp0(g_getenv("CHRONOS_WEBVIEW_PICKER_CANCEL"), "1") == 0) return NULL;
    GtkWidget *dialog = gtk_file_chooser_dialog_new(
        "选择文件夹",
        app && app->window ? GTK_WINDOW(app->window) : NULL,
        GTK_FILE_CHOOSER_ACTION_SELECT_FOLDER,
        "取消", GTK_RESPONSE_CANCEL,
        "选择", GTK_RESPONSE_ACCEPT,
        NULL);
    gchar *result = NULL;
    if (gtk_dialog_run(GTK_DIALOG(dialog)) == GTK_RESPONSE_ACCEPT) {
        result = gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(dialog));
    }
    gtk_widget_destroy(dialog);
    return result;
}

static gchar *choose_file(HostApp *app)
{
    const gchar *test_path = g_getenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST");
    if (test_path && *test_path) return g_strdup(test_path);
    if (g_strcmp0(g_getenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL"), "1") == 0) return NULL;
    GtkWidget *dialog = gtk_file_chooser_dialog_new(
        "选择文件",
        app && app->window ? GTK_WINDOW(app->window) : NULL,
        GTK_FILE_CHOOSER_ACTION_OPEN,
        "取消", GTK_RESPONSE_CANCEL,
        "打开", GTK_RESPONSE_ACCEPT,
        NULL);
    gtk_file_chooser_set_select_multiple(GTK_FILE_CHOOSER(dialog), FALSE);
    gchar *result = NULL;
    if (gtk_dialog_run(GTK_DIALOG(dialog)) == GTK_RESPONSE_ACCEPT) {
        result = gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(dialog));
    }
    gtk_widget_destroy(dialog);
    return result;
}

static void emit_state_event(HostApp *app, gint state)
{
    switch (state) {
    case WIN_STATE_MINIMIZED:
        write_event_json(app, "{\"type\":\"minimize\"}");
        break;
    case WIN_STATE_MAXIMIZED:
        write_event_json(app, "{\"type\":\"maximize\"}");
        break;
    default:
        write_event_json(app, "{\"type\":\"restore\"}");
        break;
    }
}

static void remove_timers(HostApp *app)
{
    if (app->auto_close_timer) {
        g_source_remove(app->auto_close_timer);
        app->auto_close_timer = 0;
    }
    if (app->control_timer) {
        g_source_remove(app->control_timer);
        app->control_timer = 0;
    }
}

static void host_close(HostApp *app)
{
    if (app->closed) return;
    app->closed = TRUE;
    if (!app->close_emitted) {
        app->close_emitted = TRUE;
        write_event_json(app, "{\"type\":\"close\"}");
    }
    remove_timers(app);
    if (app->window) {
        GtkWidget *window = app->window;
        app->window = NULL;
        gtk_widget_destroy(window);
    }
    if (app->in_main_loop) gtk_main_quit();
}

static void on_window_destroy(GtkWidget *widget, gpointer user_data)
{
    HostApp *app = user_data;
    if (app->window == widget) app->window = NULL;
    if (!app->close_emitted) {
        app->close_emitted = TRUE;
        write_event_json(app, "{\"type\":\"close\"}");
    }
    app->closed = TRUE;
    remove_timers(app);
    if (app->in_main_loop) gtk_main_quit();
}

static gboolean on_delete_event(GtkWidget *widget, GdkEvent *event, gpointer user_data)
{
    (void)widget;
    (void)event;
    host_close(user_data);
    return TRUE;
}

static gboolean on_configure_event(GtkWidget *widget, GdkEventConfigure *event, gpointer user_data)
{
    (void)widget;
    HostApp *app = user_data;
    if (!app->events_ready || app->closed) return FALSE;
    if (g_get_monotonic_time() < app->suppress_resize_until) {
        app->last_width = event->width;
        app->last_height = event->height;
        return FALSE;
    }
    if (event->width != app->last_width || event->height != app->last_height) {
        app->last_width = event->width;
        app->last_height = event->height;
        gchar *json = g_strdup_printf("{\"type\":\"resize\",\"width\":%d,\"height\":%d}",
                                      event->width, event->height);
        write_event_json(app, json);
        g_free(json);
    }
    return FALSE;
}

static gboolean on_window_state_event(GtkWidget *widget, GdkEventWindowState *event, gpointer user_data)
{
    (void)widget;
    HostApp *app = user_data;
    if (!app->events_ready || app->closed) return FALSE;
    gint state = WIN_STATE_NORMAL;
    if (event->new_window_state & GDK_WINDOW_STATE_ICONIFIED) state = WIN_STATE_MINIMIZED;
    else if (event->new_window_state & GDK_WINDOW_STATE_MAXIMIZED) state = WIN_STATE_MAXIMIZED;
    if (state != app->window_state) {
        app->window_state = state;
        app->suppress_resize_until = g_get_monotonic_time() + 300000;
        emit_state_event(app, state);
    }
    return FALSE;
}

static void on_notify_title(GObject *object, GParamSpec *pspec, gpointer user_data)
{
    (void)pspec;
    HostApp *app = user_data;
    if (!app->events_ready || app->closed) return;
    const gchar *title = gtk_window_get_title(GTK_WINDOW(object));
    if (!title) title = "";
    if (app->last_title && strcmp(app->last_title, title) == 0) return;
    g_free(app->last_title);
    app->last_title = g_strdup(title);
    gchar *quoted = json_quote(title);
    gchar *json = g_strdup_printf("{\"type\":\"title\",\"title\":%s}", quoted);
    write_event_json(app, json);
    g_free(json);
    g_free(quoted);
}

static gboolean on_context_menu(WebKitWebView *webview, WebKitContextMenu *menu,
                                GdkEvent *event, WebKitHitTestResult *hit_test_result,
                                gpointer user_data)
{
    (void)webview;
    (void)menu;
    (void)event;
    (void)hit_test_result;
    (void)user_data;
    return TRUE;
}

static void write_eval_out(HostApp *app)
{
    if (!app->eval_out || !*app->eval_out) return;
    GString *content = g_string_new("");
    for (guint i = 0; i < app->eval_results->len; i++) {
        if (i > 0) g_string_append_c(content, '\n');
        g_string_append(content, (const gchar *)g_ptr_array_index(app->eval_results, i));
    }
    if (!write_text_file(app->eval_out, content->str)) {
        fprintf(stderr, "chronos-webview: cannot write eval output: %s\n", app->eval_out);
        app->exit_code = 1;
    }
    g_string_free(content, TRUE);
}

static void start_auto_close(HostApp *app, gint delay_ms);

static void on_eval_ready(GObject *source, GAsyncResult *result, gpointer user_data);

static void run_eval_next(HostApp *app)
{
    if (app->eval_index >= app->eval_scripts->len) {
        write_eval_out(app);
        start_auto_close(app, app->auto_close_ms);
        return;
    }
    const gchar *script = g_ptr_array_index(app->eval_scripts, app->eval_index);
    webkit_web_view_evaluate_javascript(app->webview, script, -1, NULL, NULL, NULL,
                                        on_eval_ready, app);
}

static void on_eval_ready(GObject *source, GAsyncResult *result, gpointer user_data)
{
    HostApp *app = user_data;
    GError *error = NULL;
    JSCValue *value = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(source), result, &error);
    if (!value) {
        const gchar *message = error ? error->message : "unknown error";
        host_log(app, "eval error: %s", message);
        fprintf(stderr, "chronos-webview: eval failed: %s\n", message);
        app->exit_code = 1;
        g_ptr_array_add(app->eval_results, g_strdup("null"));
    } else {
        gchar *json = jsc_value_to_json(value, 0);
        if (!json) json = g_strdup("null");
        host_log(app, "eval: %s", json);
        g_ptr_array_add(app->eval_results, json);
        g_object_unref(value);
    }
    if (error) g_error_free(error);
    app->eval_index++;
    run_eval_next(app);
}

static void on_dynamic_eval_ready(GObject *source, GAsyncResult *result, gpointer user_data)
{
    HostApp *app = user_data;
    GError *error = NULL;
    JSCValue *value = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(source), result, &error);
    if (!value) {
        const gchar *message = error ? error->message : "unknown error";
        host_log(app, "eval error: %s", message);
        fprintf(stderr, "chronos-webview: eval failed: %s\n", message);
        app->exit_code = 1;
    } else {
        gchar *json = jsc_value_to_json(value, 0);
        host_log(app, "eval: %s", json ? json : "null");
        g_free(json);
        g_object_unref(value);
    }
    if (error) g_error_free(error);
}

static void run_dynamic_eval(HostApp *app, const gchar *script)
{
    if (!script) return;
    if (!app->page_loaded || !app->webview) {
        run_js_script(app, script);
        return;
    }
    webkit_web_view_evaluate_javascript(app->webview, script, -1, NULL, NULL, NULL,
                                        on_dynamic_eval_ready, app);
}

static gboolean on_auto_close(gpointer user_data)
{
    HostApp *app = user_data;
    app->auto_close_timer = 0;
    host_log(app, "auto close");
    host_close(app);
    return G_SOURCE_REMOVE;
}

static void start_auto_close(HostApp *app, gint delay_ms)
{
    if (delay_ms <= 0 || app->closed) return;
    if (app->auto_close_timer) {
        g_source_remove(app->auto_close_timer);
        app->auto_close_timer = 0;
    }
    app->auto_close_timer = g_timeout_add((guint)delay_ms, on_auto_close, app);
}

static void on_load_changed(WebKitWebView *webview, WebKitLoadEvent load_event, gpointer user_data)
{
    (void)webview;
    HostApp *app = user_data;
    if (load_event != WEBKIT_LOAD_FINISHED) return;
    if (app->load_failed || app->closed) return;
    app->page_loaded = TRUE;
    app->suppress_resize_until = 0;
    gint current_width = app->last_width;
    gint current_height = app->last_height;
    if (app->window) gtk_window_get_size(GTK_WINDOW(app->window), &current_width, &current_height);
    if (current_width > 0) app->last_width = current_width;
    if (current_height > 0) app->last_height = current_height;
    write_event_json(app, "{\"type\":\"load\"}");
    flush_pending_js(app);
    if (!app->initial_load_done) {
        app->initial_load_done = TRUE;
        if (app->eval_scripts->len > 0) {
            app->eval_index = 0;
            run_eval_next(app);
        } else {
            start_auto_close(app, app->auto_close_ms);
        }
    }
}

static gboolean on_load_failed(WebKitWebView *webview, WebKitLoadEvent load_event,
                               const gchar *failing_uri, GError *error, gpointer user_data)
{
    (void)webview;
    (void)load_event;
    (void)failing_uri;
    HostApp *app = user_data;
    if (app->closed) return TRUE;
    app->load_failed = TRUE;
    const gchar *message = error ? error->message : "unknown error";
    host_log(app, "navigation failed: %s", message);
    fprintf(stderr, "chronos-webview: navigation failed: %s\n", message);
    app->exit_code = 1;
    host_close(app);
    return TRUE;
}

static void on_user_message(WebKitUserContentManager *manager, WebKitJavascriptResult *js_result,
                            gpointer user_data)
{
    (void)manager;
    HostApp *app = user_data;
    JSCValue *value = webkit_javascript_result_get_js_value(js_result);
    gchar *json = value ? jsc_value_to_json(value, 0) : NULL;
    if (!json) json = g_strdup("null");
    write_message_line(app, json);
    g_free(json);
}

static void on_picker_message(WebKitUserContentManager *manager, WebKitJavascriptResult *js_result,
                              gpointer user_data)
{
    (void)manager;
    HostApp *app = user_data;
    JSCValue *value = webkit_javascript_result_get_js_value(js_result);
    gchar *text = value ? jsc_value_to_string(value) : NULL;
    if (!text) return;
    const gchar *folder_prefix = "pickFolder:";
    const gchar *file_prefix = "pickFile:";
    gboolean folder = g_str_has_prefix(text, folder_prefix);
    gboolean file = g_str_has_prefix(text, file_prefix);
    if (!folder && !file) {
        g_free(text);
        return;
    }
    gint64 id = g_ascii_strtoll(text + (folder ? strlen(folder_prefix) : strlen(file_prefix)), NULL, 10);
    gchar *picked = folder ? choose_folder(app) : choose_file(app);
    gchar *quoted = picked ? json_quote(picked) : g_strdup("null");
    gchar *script = g_strdup_printf("window.__chronosPickResult(%" G_GINT64_FORMAT ", %s);", id, quoted);
    run_js_script(app, script);
    g_free(script);
    g_free(quoted);
    g_free(picked);
    g_free(text);
}

static void handle_host_command(HostApp *app, const gchar *command)
{
    if (!command || !*command) return;
    const gchar *space = strchr(command, ' ');
    gchar *action = space ? g_strndup(command, (gsize)(space - command)) : g_strdup(command);
    const gchar *rest = space ? space + 1 : "";
    host_log(app, "host command: %s", action);

    if (strcmp(action, "setTitle") == 0) {
        if (*rest) {
            gchar *new_title = decode_base64_text(rest);
            g_free(app->last_title);
            app->last_title = g_strdup(new_title);
            if (app->window) gtk_window_set_title(GTK_WINDOW(app->window), new_title);
            gchar *quoted = json_quote(new_title);
            gchar *json = g_strdup_printf("{\"type\":\"title\",\"title\":%s}", quoted);
            write_event_json(app, json);
            g_free(json);
            g_free(quoted);
            g_free(new_title);
        }
    } else if (strcmp(action, "setSize") == 0) {
        gint w = 0, h = 0;
        if (sscanf(rest, "%d %d", &w, &h) == 2) {
            if (w < 100) w = 100;
            if (h < 100) h = 100;
            if (w < WINDOW_MIN_WIDTH) w = WINDOW_MIN_WIDTH;
            if (h < WINDOW_MIN_HEIGHT) h = WINDOW_MIN_HEIGHT;
            if (app->window) gtk_window_resize(GTK_WINDOW(app->window), w, h);
            app->last_width = w;
            app->last_height = h;
            app->suppress_resize_until = g_get_monotonic_time() + 300000;
            gchar *json = g_strdup_printf("{\"type\":\"resize\",\"width\":%d,\"height\":%d}", w, h);
            write_event_json(app, json);
            g_free(json);
        }
    } else if (strcmp(action, "close") == 0) {
        host_close(app);
    } else if (strcmp(action, "minimize") == 0) {
        if (app->window_state != WIN_STATE_MINIMIZED) {
            if (app->window) gtk_window_iconify(GTK_WINDOW(app->window));
            app->window_state = WIN_STATE_MINIMIZED;
            app->suppress_resize_until = g_get_monotonic_time() + 300000;
            write_event_json(app, "{\"type\":\"minimize\"}");
        }
    } else if (strcmp(action, "maximize") == 0) {
        if (app->window_state != WIN_STATE_MAXIMIZED) {
            if (app->window) gtk_window_maximize(GTK_WINDOW(app->window));
            app->window_state = WIN_STATE_MAXIMIZED;
            app->suppress_resize_until = g_get_monotonic_time() + 300000;
            write_event_json(app, "{\"type\":\"maximize\"}");
        }
    } else if (strcmp(action, "restore") == 0) {
        if (!app->visible) {
            if (app->window) gtk_widget_show_all(app->window);
            app->visible = TRUE;
            write_event_json(app, "{\"type\":\"show\"}");
        }
        if (app->window_state != WIN_STATE_NORMAL) {
            if (app->window) {
                if (app->window_state == WIN_STATE_MINIMIZED) gtk_window_deiconify(GTK_WINDOW(app->window));
                else if (app->window_state == WIN_STATE_MAXIMIZED) gtk_window_unmaximize(GTK_WINDOW(app->window));
            }
            app->window_state = WIN_STATE_NORMAL;
            app->suppress_resize_until = g_get_monotonic_time() + 300000;
            write_event_json(app, "{\"type\":\"restore\"}");
        }
        if (app->window) gtk_window_present(GTK_WINDOW(app->window));
    } else if (strcmp(action, "hide") == 0) {
        if (app->window) gtk_widget_hide(app->window);
        app->visible = FALSE;
        app->suppress_resize_until = g_get_monotonic_time() + 300000;
        write_event_json(app, "{\"type\":\"hide\"}");
    } else if (strcmp(action, "eval") == 0) {
        if (*rest) {
            gchar *script = decode_base64_text(rest);
            run_dynamic_eval(app, script);
            g_free(script);
        }
    }
    g_free(action);
}

static gboolean poll_control(gpointer user_data)
{
    HostApp *app = user_data;
    if (app->closed) return G_SOURCE_REMOVE;
    if (!app->control_out || !*app->control_out) return G_SOURCE_CONTINUE;
    FILE *file = fopen(app->control_out, "rb");
    if (!file) return G_SOURCE_CONTINUE;
    if (fseek(file, (long)app->control_offset, SEEK_SET) != 0) {
        fclose(file);
        return G_SOURCE_CONTINUE;
    }
    char buffer[4096];
    size_t n;
    while ((n = fread(buffer, 1, sizeof(buffer), file)) > 0) {
        app->control_offset += (goffset)n;
        g_string_append_len(app->control_pending, buffer, (gssize)n);
        for (;;) {
            gchar *newline = memchr(app->control_pending->str, '\n', app->control_pending->len);
            if (!newline) break;
            gsize line_len = (gsize)(newline - app->control_pending->str);
            gchar *line = g_strndup(app->control_pending->str, line_len);
            g_string_erase(app->control_pending, 0, (gssize)(line_len + 1));
            gsize len = strlen(line);
            while (len > 0 && line[len - 1] == '\r') line[--len] = '\0';
            if (len == 0) {
                g_free(line);
                continue;
            }
            host_log(app, "control line: %s", line);
            if (g_str_has_prefix(line, HOST_COMMAND_PREFIX)) {
                handle_host_command(app, line + strlen(HOST_COMMAND_PREFIX));
            } else {
                gchar *script = g_strdup_printf("window.__chronosDispatch(%s);", line);
                run_js_script(app, script);
                g_free(script);
            }
            g_free(line);
            if (app->closed) break;
        }
        if (app->closed) break;
    }
    fclose(file);
    return app->closed ? G_SOURCE_REMOVE : G_SOURCE_CONTINUE;
}

static gboolean gtk_init_noargs(void)
{
    int argc = 1;
    char *argv_storage[] = { (char *)"chronos-webview", NULL };
    char **argv = argv_storage;
    return gtk_init_check(&argc, &argv);
}

static gint run_pick_mode(gboolean folder)
{
    const gchar *test_path = g_getenv(folder ? "CHRONOS_WEBVIEW_PICKER_TEST"
                                              : "CHRONOS_WEBVIEW_PICKER_FILE_TEST");
    if (test_path && *test_path) {
        write_stdout_text(test_path);
        write_stdout_text("\n");
        return 0;
    }
    const gchar *cancel = g_getenv(folder ? "CHRONOS_WEBVIEW_PICKER_CANCEL"
                                          : "CHRONOS_WEBVIEW_PICKER_FILE_CANCEL");
    if (g_strcmp0(cancel, "1") == 0) return 0;
    if (!gtk_init_noargs()) {
        fprintf(stderr, "chronos-webview: pick %s failed: cannot open display\n",
                folder ? "folder" : "file");
        return 1;
    }
    gchar *picked = folder ? choose_folder(NULL) : choose_file(NULL);
    if (picked) {
        write_stdout_text(picked);
        write_stdout_text("\n");
        g_free(picked);
    }
    return 0;
}

static gchar *prepare_user_data_dir(void)
{
    const gchar *configured = g_getenv("CHRONOS_WEBVIEW_DATA");
    if (configured && *configured) {
        g_mkdir_with_parents(configured, 0700);
        return g_strdup(configured);
    }
    const gchar *xdg = g_getenv("XDG_DATA_HOME");
    gchar *preferred = (xdg && *xdg)
        ? g_build_filename(xdg, "chronospp", "webview", NULL)
        : g_build_filename(g_get_home_dir(), ".local", "share", "chronospp", "webview", NULL);
    if (g_mkdir_with_parents(preferred, 0700) == 0) return preferred;
    g_free(preferred);
    gchar *cwd = g_get_current_dir();
    gchar *fallback = g_build_filename(cwd, ".webview", NULL);
    g_free(cwd);
    g_mkdir_with_parents(fallback, 0700);
    return fallback;
}

static const gchar *arg_value(int argc, char **argv, const gchar *name, const gchar *fallback)
{
    for (int i = 0; i + 1 < argc; i++) {
        if (strcmp(argv[i], name) == 0) return argv[i + 1];
    }
    return fallback;
}

static gint arg_int(int argc, char **argv, const gchar *name, gint fallback)
{
    const gchar *text = arg_value(argc, argv, name, NULL);
    if (!text) return fallback;
    char *end = NULL;
    long value = strtol(text, &end, 10);
    if (end != text && *end == '\0') return (gint)value;
    return fallback;
}

static gboolean arg_present(int argc, char **argv, const gchar *name)
{
    for (int i = 0; i < argc; i++) {
        if (strcmp(argv[i], name) == 0) return TRUE;
    }
    return FALSE;
}

static HostApp *host_app_new(void)
{
    HostApp *app = g_new0(HostApp, 1);
    app->eval_scripts = g_ptr_array_new_with_free_func(g_free);
    app->eval_results = g_ptr_array_new_with_free_func(g_free);
    app->pending_js = g_queue_new();
    app->control_pending = g_string_new("");
    app->window_state = WIN_STATE_NORMAL;
    return app;
}

static void host_app_free(HostApp *app)
{
    if (!app) return;
    remove_timers(app);
    g_free(app->title);
    g_free(app->url);
    g_free(app->html_file);
    g_free(app->eval_out);
    g_free(app->messages_out);
    g_free(app->events_out);
    g_free(app->control_out);
    g_free(app->last_title);
    if (app->eval_scripts) g_ptr_array_free(app->eval_scripts, TRUE);
    if (app->eval_results) g_ptr_array_free(app->eval_results, TRUE);
    if (app->pending_js) {
        gchar *script;
        while ((script = g_queue_pop_head(app->pending_js)) != NULL) g_free(script);
        g_queue_free(app->pending_js);
    }
    if (app->control_pending) g_string_free(app->control_pending, TRUE);
    g_free(app);
}

static void connect_content_manager(HostApp *app, WebKitUserContentManager *manager)
{
    g_signal_connect(manager, "script-message-received::chronos",
                     G_CALLBACK(on_user_message), app);
    g_signal_connect(manager, "script-message-received::chronosPicker",
                     G_CALLBACK(on_picker_message), app);
    if (!webkit_user_content_manager_register_script_message_handler(manager, "chronos")) {
        fprintf(stderr, "chronos-webview: cannot register script message handler: chronos\n");
        app->exit_code = 1;
    }
    if (!webkit_user_content_manager_register_script_message_handler(manager, "chronosPicker")) {
        fprintf(stderr, "chronos-webview: cannot register script message handler: chronosPicker\n");
        app->exit_code = 1;
    }
    WebKitUserScript *script = webkit_user_script_new(
        BRIDGE_SCRIPT,
        WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
        WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START,
        NULL, NULL);
    webkit_user_content_manager_add_script(manager, script);
    webkit_user_script_unref(script);
}

static void build_host(HostApp *app)
{
    gchar *data_dir = prepare_user_data_dir();
    gchar *cache_dir = g_build_filename(data_dir, "cache", NULL);
    g_mkdir_with_parents(cache_dir, 0700);
    WebKitWebsiteDataManager *data_manager = webkit_website_data_manager_new(
        "base-data-directory", data_dir,
        "base-cache-directory", cache_dir,
        NULL);
    WebKitWebContext *context = webkit_web_context_new_with_website_data_manager(data_manager);
    g_object_unref(data_manager);
    app->webview = WEBKIT_WEB_VIEW(webkit_web_view_new_with_context(context));
    g_object_unref(context);
    app->content_manager = webkit_web_view_get_user_content_manager(app->webview);
    connect_content_manager(app, app->content_manager);

    WebKitSettings *settings = webkit_web_view_get_settings(app->webview);
    webkit_settings_set_enable_developer_extras(settings, FALSE);
    webkit_settings_set_enable_write_console_messages_to_stdout(settings, FALSE);
    webkit_settings_set_allow_file_access_from_file_urls(settings, TRUE);
    webkit_settings_set_allow_universal_access_from_file_urls(settings, FALSE);

    app->window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(app->window), app->title);
    gtk_window_set_default_size(GTK_WINDOW(app->window), app->width, app->height);
    gtk_widget_set_size_request(app->window, WINDOW_MIN_WIDTH, WINDOW_MIN_HEIGHT);
    gtk_window_set_position(GTK_WINDOW(app->window), GTK_WIN_POS_CENTER);
    gtk_container_add(GTK_CONTAINER(app->window), GTK_WIDGET(app->webview));
    app->last_title = g_strdup(app->title);

    g_signal_connect(app->window, "delete-event", G_CALLBACK(on_delete_event), app);
    g_signal_connect(app->window, "destroy", G_CALLBACK(on_window_destroy), app);
    g_signal_connect(app->window, "configure-event", G_CALLBACK(on_configure_event), app);
    g_signal_connect(app->window, "window-state-event", G_CALLBACK(on_window_state_event), app);
    g_signal_connect(app->window, "notify::title", G_CALLBACK(on_notify_title), app);
    g_signal_connect(app->webview, "load-changed", G_CALLBACK(on_load_changed), app);
    g_signal_connect(app->webview, "load-failed", G_CALLBACK(on_load_failed), app);
    g_signal_connect(app->webview, "context-menu", G_CALLBACK(on_context_menu), app);

    if (app->messages_out && *app->messages_out) {
        FILE *file = fopen(app->messages_out, "wb");
        if (!file) {
            fprintf(stderr, "chronos-webview: cannot open message file: %s\n", app->messages_out);
            app->exit_code = 1;
            host_close(app);
            g_free(data_dir);
            g_free(cache_dir);
            return;
        }
        fclose(file);
    }

    gtk_widget_show_all(app->window);
    app->visible = TRUE;
    gint actual_w = app->width, actual_h = app->height;
    gtk_window_get_size(GTK_WINDOW(app->window), &actual_w, &actual_h);
    app->last_width = actual_w > 0 ? actual_w : app->width;
    app->last_height = actual_h > 0 ? actual_h : app->height;
    app->window_state = WIN_STATE_NORMAL;
    app->events_ready = TRUE;
    /* 首次加载完成前不派发 configure 事件，避免把初始布局当成 resize。 */
    app->suppress_resize_until = G_MAXINT64;

    if (app->control_out && *app->control_out) {
        app->control_timer = g_timeout_add(15, poll_control, app);
    }

    if (app->html_file && *app->html_file) {
        gchar *full_path = g_canonicalize_filename(app->html_file, NULL);
        if (!g_file_test(full_path, G_FILE_TEST_IS_REGULAR)) {
            fprintf(stderr, "chronos-webview: cannot read HTML file: %s\n", app->html_file);
            app->exit_code = 1;
            host_close(app);
            g_free(full_path);
            g_free(data_dir);
            g_free(cache_dir);
            return;
        }
        gchar *uri = g_filename_to_uri(full_path, NULL, NULL);
        if (!uri) {
            fprintf(stderr, "chronos-webview: cannot read HTML file: %s\n", app->html_file);
            app->exit_code = 1;
            host_close(app);
        } else {
            webkit_web_view_load_uri(app->webview, uri);
        }
        g_free(uri);
        g_free(full_path);
    } else if (app->url && *app->url) {
        webkit_web_view_load_uri(app->webview, app->url);
    } else {
        webkit_web_view_load_uri(app->webview, "about:blank");
    }

    if (app->auto_close_ms > 0 && !app->closed) {
        gboolean has_stdout_callbacks = app->messages_stdout || app->events_stdout;
        if (app->eval_scripts->len == 0 && !(app->messages_out && *app->messages_out) &&
            !has_stdout_callbacks) {
            start_auto_close(app, app->auto_close_ms);
        } else {
            /* 慢速环境（CI/模拟器）首次加载可能较久；加载完成后会重置为 autoCloseMs。 */
            start_auto_close(app, app->auto_close_ms + 15000);
        }
    }
    g_free(data_dir);
    g_free(cache_dir);
}

int main(int argc, char **argv)
{
    if (arg_present(argc, argv, "--pick-folder")) return run_pick_mode(TRUE);
    if (arg_present(argc, argv, "--pick-file")) return run_pick_mode(FALSE);
    /* HTML 文件缺失时在初始化 GTK/WebKit 前直接报错，避免把 GL/EGL 警告混进错误文案。 */
    const gchar *pre_html_file = NULL;
    for (int i = 0; i + 1 < argc; i++) {
        if (strcmp(argv[i], "--html-file") == 0) {
            pre_html_file = argv[i + 1];
            break;
        }
    }
    if (pre_html_file && *pre_html_file) {
        gchar *full_path = g_canonicalize_filename(pre_html_file, NULL);
        gboolean exists = g_file_test(full_path, G_FILE_TEST_IS_REGULAR);
        g_free(full_path);
        if (!exists) {
            fprintf(stderr, "chronos-webview: cannot read HTML file: %s\n", pre_html_file);
            return 1;
        }
    }
    if (!gtk_init_noargs()) {
        fprintf(stderr, "chronos-webview: cannot initialize GTK (is DISPLAY set?)\n");
        return 1;
    }

    HostApp *app = host_app_new();
    const gchar *title = arg_value(argc, argv, "--title", "Chronospp");
    app->title = g_strdup(title ? title : "Chronospp");
    app->width = arg_int(argc, argv, "--width", 1024);
    app->height = arg_int(argc, argv, "--height", 700);
    if (app->width < 100) app->width = 100;
    if (app->height < 100) app->height = 100;
    const gchar *url = arg_value(argc, argv, "--url", NULL);
    app->url = g_strdup(url);
    const gchar *html_file = arg_value(argc, argv, "--html-file", NULL);
    app->html_file = g_strdup(html_file);
    for (int i = 0; i + 1 < argc; i++) {
        if (strcmp(argv[i], "--eval-js") == 0) {
            g_ptr_array_add(app->eval_scripts, g_strdup(argv[i + 1]));
        }
    }
    app->eval_out = g_strdup(g_getenv("CHRONOS_WEBVIEW_EVAL_OUT"));
    app->messages_out = g_strdup(g_getenv("CHRONOS_WEBVIEW_MESSAGES_OUT"));
    app->events_out = g_strdup(g_getenv("CHRONOS_WEBVIEW_EVENTS_OUT"));
    app->control_out = g_strdup(g_getenv("CHRONOS_WEBVIEW_CONTROL_OUT"));
    app->messages_stdout = g_strcmp0(g_getenv("CHRONOS_WEBVIEW_MESSAGES_STDOUT"), "1") == 0;
    app->events_stdout = g_strcmp0(g_getenv("CHRONOS_WEBVIEW_EVENTS_STDOUT"), "1") == 0;
    app->auto_close_ms = arg_int(argc, argv, "--auto-close-ms", 0);
    if (app->auto_close_ms <= 0) {
        const gchar *env_auto = g_getenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS");
        if (env_auto && *env_auto) app->auto_close_ms = (gint)strtol(env_auto, NULL, 10);
    }

    build_host(app);
    if (!app->closed) {
        app->in_main_loop = TRUE;
        gtk_main();
        app->in_main_loop = FALSE;
    }
    if (app->window) {
        GtkWidget *window = app->window;
        app->window = NULL;
        gtk_widget_destroy(window);
    }
    int code = app->exit_code;
    host_app_free(app);
    return code;
}
