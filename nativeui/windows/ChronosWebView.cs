using System;
using System.Collections.Generic;
using System.Drawing;
using System.IO;
using System.Text;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace ChronosWebView
{
    public class HostForm : Form
    {
        private readonly string pageUrl;
        private readonly string htmlFile;
        private readonly int autoCloseMs;
        private readonly List<string> evalScripts;
        private readonly string evalOut;
        private readonly string messagesOut;
        private readonly string eventsOut;
        private readonly bool messagesStdout;
        private readonly bool eventsStdout;
        private readonly string controlOut;
        private WebView2 webView;
        private Timer autoCloseTimer;
        private Timer controlTimer;
        private long controlOffset;
        private readonly List<byte> controlPending = new List<byte>();
        private FormWindowState lastWindowState = FormWindowState.Normal;
        private int lastWidth;
        private int lastHeight;
        private bool windowEventsReady;
        private const string BridgeScript = @"(function(){
  window.chronos = window.chronos || {};
  window.chronos.send = function(message){ window.chrome.webview.postMessage(message); };
  window.chronos._pending = window.chronos._pending || {};
  window.chronos._nextId = window.chronos._nextId || 1;
  window.chronos._handlers = window.chronos._handlers || {};
  window.chronos.on = function(name, callback){
    if (typeof callback !== 'function') return function(){};
    var list = window.chronos._handlers[name] || (window.chronos._handlers[name] = []);
    list.push(callback);
    return function(){
      var index = list.indexOf(callback);
      if (index >= 0) list.splice(index, 1);
    };
  };
  if (!window.chronos._listening) {
    window.chrome.webview.addEventListener('message', function(event){
      var data = event.data;
      if (data && (data.type === 'chronos:pickFolderResult' || data.type === 'chronos:pickFileResult') && window.chronos._pending[data.id]) {
        var resolve = window.chronos._pending[data.id];
        delete window.chronos._pending[data.id];
        resolve(data.canceled ? null : data.path);
      }
      if (data && data.type === 'chronos:event') {
        var handlers = window.chronos._handlers[data.name];
        if (handlers) {
          for (var i = 0; i < handlers.length; i++) {
            try { handlers[i](data.data); } catch (err) { if (window.console) console.error(err); }
          }
        }
      }
    });
    window.chronos._listening = true;
  }
  window.chronos.pickFolder = function(){
    return new Promise(function(resolve){
      var id = window.chronos._nextId++;
      window.chronos._pending[id] = resolve;
      window.chrome.webview.postMessage({type:'chronos:pickFolder', id:id});
    });
  };
  window.chronos.pickFile = function(){
    return new Promise(function(resolve){
      var id = window.chronos._nextId++;
      window.chronos._pending[id] = resolve;
      window.chrome.webview.postMessage({type:'chronos:pickFile', id:id});
    });
  };
})();";

        public HostForm(string title, int width, int height, string url, string htmlFile, int autoCloseMs,
                        List<string> evalScripts, string evalOut, string messagesOut)
        {
            pageUrl = url;
            this.htmlFile = htmlFile;
            this.autoCloseMs = autoCloseMs;
            this.evalScripts = evalScripts;
            this.evalOut = evalOut;
            this.messagesOut = messagesOut;
            eventsOut = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_EVENTS_OUT");
            messagesStdout = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_MESSAGES_STDOUT") == "1";
            eventsStdout = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_EVENTS_STDOUT") == "1";
            controlOut = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_CONTROL_OUT");
            Text = title;
            Width = width;
            Height = height;
            MinimumSize = new Size(320, 240);
            StartPosition = FormStartPosition.CenterScreen;
            BackColor = Color.FromArgb(232, 237, 245);
            AutoScaleMode = AutoScaleMode.Dpi;
            Load += HostForm_Load;
            FormClosing += HostForm_FormClosing;
            Resize += HostForm_Resize;
        }

        private static void Log(string message)
        {
            try
            {
                string logPath = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_LOG");
                if (!String.IsNullOrEmpty(logPath))
                {
                    File.AppendAllText(logPath, DateTime.Now.ToString("HH:mm:ss.fff") + " " + message + "\r\n");
                }
            }
            catch
            {
            }
        }

        private void WriteEvent(string eventJson)
        {
            Log("event: " + eventJson + " out=" + (eventsOut ?? "<null>"));
            if (eventsStdout)
            {
                WriteStdoutUtf8("@chronos-event " + eventJson + "\n");
            }
            if (!String.IsNullOrEmpty(eventsOut))
            {
                try
                {
                    File.AppendAllText(eventsOut, eventJson + "\n");
                }
                catch (Exception ex)
                {
                    Log("event write error: " + ex);
                    Console.Error.WriteLine("chronos-webview: cannot write event: " + eventsOut);
                    Environment.ExitCode = 1;
                }
            }
        }

        private void HostForm_Resize(object sender, EventArgs e)
        {
            if (!windowEventsReady) return;
            if (WindowState != lastWindowState)
            {
                lastWindowState = WindowState;
                if (WindowState == FormWindowState.Minimized)
                {
                    WriteEvent("{\"type\":\"minimize\"}");
                }
                else if (WindowState == FormWindowState.Maximized)
                {
                    WriteEvent("{\"type\":\"maximize\"}");
                }
                else
                {
                    WriteEvent("{\"type\":\"restore\"}");
                }
            }
            if (Width != lastWidth || Height != lastHeight)
            {
                lastWidth = Width;
                lastHeight = Height;
                WriteEvent("{\"type\":\"resize\",\"width\":" + Width + ",\"height\":" + Height + "}");
            }
        }

        private static string DecodeBase64(string value)
        {
            return Encoding.UTF8.GetString(Convert.FromBase64String(value));
        }

        private async Task RunDynamicEvalAsync(string script)
        {
            try
            {
                string result = await webView.CoreWebView2.ExecuteScriptAsync(script);
                Log("eval: " + result);
            }
            catch (Exception ex)
            {
                Log("eval error: " + ex.Message);
                Console.Error.WriteLine("chronos-webview: eval failed: " + ex.Message);
                Environment.ExitCode = 1;
            }
        }

        private void HandleHostCommand(string command)
        {
            string[] parts = command.Split(new char[] { ' ' }, 3);
            if (parts.Length == 0) return;
            switch (parts[0])
            {
                case "setTitle":
                    if (parts.Length >= 2)
                    {
                        Text = DecodeBase64(parts[1]);
                        WriteEvent("{\"type\":\"title\",\"title\":" + JsonEscape(Text) + "}");
                    }
                    break;
                case "setSize":
                    if (parts.Length >= 3)
                    {
                        int w;
                        int h;
                        if (Int32.TryParse(parts[1], out w) && Int32.TryParse(parts[2], out h))
                        {
                            Size = new Size(Math.Max(100, w), Math.Max(100, h));
                        }
                    }
                    break;
                case "close":
                    Close();
                    break;
                case "minimize":
                    WindowState = FormWindowState.Minimized;
                    break;
                case "maximize":
                    WindowState = FormWindowState.Maximized;
                    break;
                case "restore":
                    if (!Visible)
                    {
                        Show();
                        WriteEvent("{\"type\":\"show\"}");
                    }
                    if (WindowState != FormWindowState.Normal)
                    {
                        WindowState = FormWindowState.Normal;
                    }
                    Activate();
                    break;
                case "hide":
                    Hide();
                    WriteEvent("{\"type\":\"hide\"}");
                    break;
                case "eval":
                    if (parts.Length >= 2)
                    {
                        RunDynamicEvalAsync(DecodeBase64(parts[1]));
                    }
                    break;
            }
        }

        private static void WriteStdoutUtf8(string text)
        {
            try
            {
                byte[] bytes = new UTF8Encoding(false).GetBytes(text);
                Stream stdout = Console.OpenStandardOutput();
                stdout.Write(bytes, 0, bytes.Length);
                stdout.Flush();
            }
            catch
            {
                Console.Out.Write(text);
                Console.Out.Flush();
            }
        }

        public static string ChooseFolder(IWin32Window owner)
        {
            string testPath = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_PICKER_TEST");
            if (!String.IsNullOrEmpty(testPath)) return testPath;
            if (Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_PICKER_CANCEL") == "1") return null;
            using (FolderBrowserDialog dialog = new FolderBrowserDialog())
            {
                dialog.Description = "选择文件夹";
                dialog.ShowNewFolderButton = true;
                if (dialog.ShowDialog(owner) == DialogResult.OK) return dialog.SelectedPath;
                return null;
            }
        }

        public static string ChooseFile(IWin32Window owner)
        {
            string testPath = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_PICKER_FILE_TEST");
            if (!String.IsNullOrEmpty(testPath)) return testPath;
            if (Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL") == "1") return null;
            using (OpenFileDialog dialog = new OpenFileDialog())
            {
                dialog.Title = "选择文件";
                dialog.CheckFileExists = true;
                dialog.Multiselect = false;
                if (dialog.ShowDialog(owner) == DialogResult.OK) return dialog.FileName;
                return null;
            }
        }

        private static string JsonEscape(string value)
        {
            StringBuilder sb = new StringBuilder();
            sb.Append('"');
            foreach (char c in value)
            {
                switch (c)
                {
                    case '\\': sb.Append("\\\\"); break;
                    case '"': sb.Append("\\\""); break;
                    case '\n': sb.Append("\\n"); break;
                    case '\r': sb.Append("\\r"); break;
                    case '\t': sb.Append("\\t"); break;
                    default:
                        if (c < ' ') sb.Append("\\u" + ((int)c).ToString("x4"));
                        else sb.Append(c);
                        break;
                }
            }
            sb.Append('"');
            return sb.ToString();
        }

        private static string FindWebViewBrowserFolder()
        {
            string configured = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_BROWSER");
            if (!String.IsNullOrEmpty(configured) && Directory.Exists(configured)) return configured;
            string[] roots = new string[] {
                Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86), "Microsoft", "EdgeWebView", "Application"),
                Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "Microsoft", "EdgeWebView", "Application"),
                Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86), "Microsoft", "EdgeCore")
            };
            foreach (string root in roots)
            {
                if (!Directory.Exists(root)) continue;
                string[] dirs = Directory.GetDirectories(root);
                Array.Sort(dirs);
                Array.Reverse(dirs);
                foreach (string dir in dirs)
                {
                    if (File.Exists(Path.Combine(dir, "msedgewebview2.exe"))) return dir;
                }
            }
            return null;
        }

        private static string PrepareUserDataFolder()
        {
            string configured = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_DATA");
            if (!String.IsNullOrEmpty(configured))
            {
                Directory.CreateDirectory(configured);
                return configured;
            }
            string preferred = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Chronospp", "WebView2");
            try
            {
                Directory.CreateDirectory(preferred);
                return preferred;
            }
            catch
            {
                string fallback = Path.Combine(AppDomain.CurrentDomain.BaseDirectory, ".webview2");
                Directory.CreateDirectory(fallback);
                return fallback;
            }
        }

        private async void HostForm_Load(object sender, EventArgs e)
        {
            try
            {
                Log("load title=" + Text);
                webView = new WebView2();
                webView.Dock = DockStyle.Fill;
                Controls.Add(webView);
                string userData = PrepareUserDataFolder();
                string browserFolder = FindWebViewBrowserFolder();
                Log("browser=" + (browserFolder ?? "(default)") + " data=" + userData);
                CoreWebView2Environment env;
                try
                {
                    env = await CoreWebView2Environment.CreateAsync(browserFolder, userData, null);
                }
                catch (Exception ex)
                {
                    if (String.IsNullOrEmpty(browserFolder))
                    {
                        Console.Error.WriteLine("chronos-webview: WebView2 Runtime not found; install Microsoft Edge WebView2 Runtime or set CHRONOS_WEBVIEW_BROWSER (" + ex.Message + ")");
                        Environment.ExitCode = 1;
                        Close();
                        return;
                    }
                    throw;
                }
                await webView.EnsureCoreWebView2Async(env);
                Log("webview2 ready");
                windowEventsReady = true;
                lastWindowState = WindowState;
                lastWidth = Width;
                lastHeight = Height;
                if (!String.IsNullOrEmpty(controlOut))
                {
                    controlTimer = new Timer();
                    controlTimer.Interval = 15;
                    controlTimer.Tick += (s, args) => PollControl();
                    controlTimer.Start();
                }
                if (!String.IsNullOrEmpty(messagesOut))
                {
                    try
                    {
                        File.WriteAllText(messagesOut, "");
                    }
                    catch (Exception ex)
                    {
                        Log("messages out error: " + ex);
                        Console.Error.WriteLine("chronos-webview: cannot open message file: " + messagesOut);
                        Environment.ExitCode = 1;
                        Close();
                        return;
                    }
                }
                await webView.CoreWebView2.AddScriptToExecuteOnDocumentCreatedAsync(BridgeScript);
                webView.CoreWebView2.WebMessageReceived += (s, args) =>
                {
                    string message = args.WebMessageAsJson;
                    Log("message: " + message);
                    if (!String.IsNullOrEmpty(message) &&
                        message.IndexOf("chronos:pickFolder", StringComparison.Ordinal) >= 0 &&
                        message.IndexOf("chronos:pickFolderResult", StringComparison.Ordinal) < 0)
                    {
                        string idJson = "null";
                        int idIdx = message.IndexOf("\"id\":", StringComparison.Ordinal);
                        if (idIdx >= 0)
                        {
                            int p = idIdx + 5;
                            while (p < message.Length && Char.IsWhiteSpace(message[p])) p++;
                            int start = p;
                            while (p < message.Length && (Char.IsDigit(message[p]) || message[p] == '-' ||
                                   message[p] == '+' || message[p] == '.' || message[p] == 'e' || message[p] == 'E')) p++;
                            if (p > start) idJson = message.Substring(start, p - start);
                        }
                        string picked = ChooseFolder(this);
                        string response = "{\"type\":\"chronos:pickFolderResult\",\"id\":" + idJson +
                            ",\"canceled\":" + (picked == null ? "true" : "false");
                        if (picked != null) response += ",\"path\":" + JsonEscape(picked);
                        response += "}";
                        webView.CoreWebView2.PostWebMessageAsJson(response);
                        return;
                    }
                    if (!String.IsNullOrEmpty(message) &&
                        message.IndexOf("chronos:pickFile", StringComparison.Ordinal) >= 0 &&
                        message.IndexOf("chronos:pickFileResult", StringComparison.Ordinal) < 0)
                    {
                        string idJson = "null";
                        int idIdx = message.IndexOf("\"id\":", StringComparison.Ordinal);
                        if (idIdx >= 0)
                        {
                            int p = idIdx + 5;
                            while (p < message.Length && Char.IsWhiteSpace(message[p])) p++;
                            int start = p;
                            while (p < message.Length && (Char.IsDigit(message[p]) || message[p] == '-' ||
                                   message[p] == '+' || message[p] == '.' || message[p] == 'e' || message[p] == 'E')) p++;
                            if (p > start) idJson = message.Substring(start, p - start);
                        }
                        string picked = ChooseFile(this);
                        string response = "{\"type\":\"chronos:pickFileResult\",\"id\":" + idJson +
                            ",\"canceled\":" + (picked == null ? "true" : "false");
                        if (picked != null) response += ",\"path\":" + JsonEscape(picked);
                        response += "}";
                        webView.CoreWebView2.PostWebMessageAsJson(response);
                        return;
                    }
                    if (messagesStdout)
                    {
                        WriteStdoutUtf8(message + "\n");
                    }
                    if (!String.IsNullOrEmpty(messagesOut))
                    {
                        try
                        {
                            File.AppendAllText(messagesOut, message + "\n");
                        }
                        catch (Exception ex)
                        {
                            Log("message write error: " + ex);
                            Console.Error.WriteLine("chronos-webview: cannot write message: " + messagesOut);
                            Environment.ExitCode = 1;
                        }
                    }
                };
                webView.CoreWebView2.NavigationCompleted += async (s, args) =>
                {
                    Log("navigation completed success=" + args.IsSuccess + " status=" + args.WebErrorStatus);
                    if (!args.IsSuccess)
                    {
                        Console.Error.WriteLine("chronos-webview: navigation failed: " + args.WebErrorStatus);
                        Environment.ExitCode = 1;
                        Close();
                        return;
                    }
                    WriteEvent("{\"type\":\"load\"}");
                    await RunEvalScriptsAsync();
                    StartAutoClose(autoCloseMs);
                };
                webView.CoreWebView2.Settings.AreDevToolsEnabled = false;
                webView.CoreWebView2.Settings.AreDefaultContextMenusEnabled = false;
                webView.CoreWebView2.Settings.IsStatusBarEnabled = false;
                if (!String.IsNullOrEmpty(htmlFile))
                {
                    string fullPath = Path.GetFullPath(htmlFile);
                    if (!File.Exists(fullPath))
                    {
                        Console.Error.WriteLine("chronos-webview: cannot read HTML file: " + htmlFile);
                        Environment.ExitCode = 1;
                        Close();
                        return;
                    }
                    webView.CoreWebView2.Navigate(new Uri(fullPath).AbsoluteUri);
                }
                else if (!String.IsNullOrEmpty(pageUrl))
                {
                    webView.Source = new Uri(pageUrl);
                }
                if (autoCloseMs > 0)
                {
                    if ((evalScripts == null || evalScripts.Count == 0) && String.IsNullOrEmpty(messagesOut))
                    {
                        StartAutoClose(autoCloseMs);
                    }
                    else
                    {
                        StartAutoClose(autoCloseMs + 5000);
                    }
                }
            }
            catch (Exception ex)
            {
                Log("error: " + ex);
                Console.Error.WriteLine("chronos-webview: " + ex.Message);
                Environment.ExitCode = 1;
                Close();
            }
        }

        private void StartAutoClose(int delayMs)
        {
            if (delayMs <= 0) return;
            if (autoCloseTimer == null)
            {
                autoCloseTimer = new Timer();
                autoCloseTimer.Tick += (s, args) =>
                {
                    autoCloseTimer.Stop();
                    Log("auto close");
                    Close();
                };
            }
            else
            {
                autoCloseTimer.Stop();
            }
            autoCloseTimer.Interval = delayMs;
            autoCloseTimer.Start();
        }

        private async Task RunEvalScriptsAsync()
        {
            if (evalScripts == null || evalScripts.Count == 0) return;
            List<string> results = new List<string>();
            foreach (string script in evalScripts)
            {
                try
                {
                    string result = await webView.CoreWebView2.ExecuteScriptAsync(script);
                    results.Add(result ?? "null");
                    Log("eval: " + result);
                }
                catch (Exception ex)
                {
                    Log("eval error: " + ex);
                    Console.Error.WriteLine("chronos-webview: eval failed: " + ex.Message);
                    Environment.ExitCode = 1;
                    results.Add("null");
                }
            }
            if (!String.IsNullOrEmpty(evalOut))
            {
                try
                {
                    File.WriteAllText(evalOut, String.Join("\n", results.ToArray()));
                }
                catch (Exception ex)
                {
                    Log("eval out error: " + ex);
                    Console.Error.WriteLine("chronos-webview: cannot write eval output: " + evalOut);
                    Environment.ExitCode = 1;
                }
            }
        }

        private void HostForm_FormClosing(object sender, FormClosingEventArgs e)
        {
            if (autoCloseTimer != null) autoCloseTimer.Stop();
            if (controlTimer != null) controlTimer.Stop();
            WriteEvent("{\"type\":\"close\"}");
            Log("closing");
        }

        private void PollControl()
        {
            if (webView == null || webView.CoreWebView2 == null || String.IsNullOrEmpty(controlOut)) return;
            try
            {
                if (!File.Exists(controlOut)) return;
                using (FileStream stream = new FileStream(controlOut, FileMode.Open, FileAccess.Read,
                                                          FileShare.ReadWrite | FileShare.Delete))
                {
                    if (stream.Length <= controlOffset) return;
                    stream.Seek(controlOffset, SeekOrigin.Begin);
                    byte[] buffer = new byte[stream.Length - controlOffset];
                    int read = stream.Read(buffer, 0, buffer.Length);
                    controlOffset += read;
                    for (int i = 0; i < read; i++)
                    {
                        byte b = buffer[i];
                        if (b == (byte)'\n')
                        {
                            byte[] lineBytes = controlPending.ToArray();
                            int length = lineBytes.Length;
                            if (length > 0 && lineBytes[length - 1] == (byte)'\r') length--;
                            controlPending.Clear();
                            if (length == 0) continue;
                            string line = Encoding.UTF8.GetString(lineBytes, 0, length);
                            Log("control line: " + line);
                            if (line.StartsWith("@chronos-host ", StringComparison.Ordinal))
                            {
                                try
                                {
                                    HandleHostCommand(line.Substring(14));
                                }
                                catch (Exception ex)
                                {
                                    Log("control command error: " + ex.Message);
                                }
                                continue;
                            }
                            try
                            {
                                webView.CoreWebView2.PostWebMessageAsJson(line);
                            }
                            catch (Exception ex)
                            {
                                Log("control post error: " + ex.Message);
                            }
                        }
                        else
                        {
                            controlPending.Add(b);
                        }
                    }
                }
            }
            catch (Exception ex)
            {
                Log("control read error: " + ex.Message);
            }
        }
    }

    public static class Program
    {
        private static void WriteStdoutUtf8(string text)
        {
            try
            {
                byte[] bytes = new UTF8Encoding(false).GetBytes(text);
                Stream stdout = Console.OpenStandardOutput();
                stdout.Write(bytes, 0, bytes.Length);
                stdout.Flush();
            }
            catch
            {
                Console.Out.Write(text);
                Console.Out.Flush();
            }
        }

        private static int RunPickFolder()
        {
            try
            {
                Application.EnableVisualStyles();
                Application.SetCompatibleTextRenderingDefault(false);
                string picked = HostForm.ChooseFolder(null);
                if (picked != null) WriteStdoutUtf8(picked + "\n");
                return 0;
            }
            catch (Exception ex)
            {
                Console.Error.WriteLine("chronos-webview: pick folder failed: " + ex.Message);
                return 1;
            }
        }

        private static int RunPickFile()
        {
            try
            {
                Application.EnableVisualStyles();
                Application.SetCompatibleTextRenderingDefault(false);
                string picked = HostForm.ChooseFile(null);
                if (picked != null) WriteStdoutUtf8(picked + "\n");
                return 0;
            }
            catch (Exception ex)
            {
                Console.Error.WriteLine("chronos-webview: pick file failed: " + ex.Message);
                return 1;
            }
        }

        private static string Arg(string[] args, string name, string fallback)
        {
            for (int i = 0; i + 1 < args.Length; i++)
            {
                if (args[i] == name) return args[i + 1];
            }
            return fallback;
        }

        private static int ArgInt(string[] args, string name, int fallback)
        {
            string text = Arg(args, name, null);
            int value;
            if (text != null && Int32.TryParse(text, out value)) return value;
            return fallback;
        }

        private static List<string> ArgsAll(string[] args, string name)
        {
            List<string> values = new List<string>();
            for (int i = 0; i + 1 < args.Length; i++)
            {
                if (args[i] == name) values.Add(args[i + 1]);
            }
            return values;
        }

        [STAThread]
        public static int Main(string[] args)
        {
            try { Console.OutputEncoding = new UTF8Encoding(false); } catch { }
            if (Array.IndexOf(args, "--pick-folder") >= 0)
            {
                return RunPickFolder();
            }
            if (Array.IndexOf(args, "--pick-file") >= 0)
            {
                return RunPickFile();
            }
            string title = Arg(args, "--title", "Chronospp");
            int width = ArgInt(args, "--width", 1024);
            int height = ArgInt(args, "--height", 700);
            string url = Arg(args, "--url", null);
            string htmlFile = Arg(args, "--html-file", null);
            List<string> evalScripts = ArgsAll(args, "--eval-js");
            string evalOut = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_EVAL_OUT");
            string messagesOut = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_MESSAGES_OUT");
            int autoClose = ArgInt(args, "--auto-close-ms", 0);
            if (autoClose <= 0)
            {
                string envAuto = Environment.GetEnvironmentVariable("CHRONOS_WEBVIEW_AUTO_CLOSE_MS");
                int parsed;
                if (envAuto != null && Int32.TryParse(envAuto, out parsed)) autoClose = parsed;
            }
            if (width < 100) width = 100;
            if (height < 100) height = 100;
            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);
            Application.Run(new HostForm(title, width, height, url, htmlFile, autoClose, evalScripts, evalOut, messagesOut));
            return Environment.ExitCode;
        }
    }
}
