using System;
using System.Drawing;
using System.IO;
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
        private WebView2 webView;
        private Timer autoCloseTimer;

        public HostForm(string title, int width, int height, string url, string htmlFile, int autoCloseMs)
        {
            pageUrl = url;
            this.htmlFile = htmlFile;
            this.autoCloseMs = autoCloseMs;
            Text = title;
            Width = width;
            Height = height;
            MinimumSize = new Size(320, 240);
            StartPosition = FormStartPosition.CenterScreen;
            BackColor = Color.FromArgb(232, 237, 245);
            AutoScaleMode = AutoScaleMode.Dpi;
            Load += HostForm_Load;
            FormClosing += HostForm_FormClosing;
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
                CoreWebView2Environment env = await CoreWebView2Environment.CreateAsync(browserFolder, userData, null);
                await webView.EnsureCoreWebView2Async(env);
                Log("webview2 ready");
                webView.CoreWebView2.NavigationCompleted += (s, args) =>
                {
                    Log("navigation completed success=" + args.IsSuccess + " status=" + args.WebErrorStatus);
                    if (!args.IsSuccess)
                    {
                        Console.Error.WriteLine("chronos-webview: navigation failed: " + args.WebErrorStatus);
                        Environment.ExitCode = 1;
                    }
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
                    autoCloseTimer = new Timer();
                    autoCloseTimer.Interval = autoCloseMs;
                    autoCloseTimer.Tick += (s, args) =>
                    {
                        autoCloseTimer.Stop();
                        Log("auto close");
                        Close();
                    };
                    autoCloseTimer.Start();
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

        private void HostForm_FormClosing(object sender, FormClosingEventArgs e)
        {
            if (autoCloseTimer != null) autoCloseTimer.Stop();
            Log("closing");
        }
    }

    public static class Program
    {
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

        [STAThread]
        public static int Main(string[] args)
        {
            string title = Arg(args, "--title", "Chronospp");
            int width = ArgInt(args, "--width", 1024);
            int height = ArgInt(args, "--height", 700);
            string url = Arg(args, "--url", null);
            string htmlFile = Arg(args, "--html-file", null);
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
            Application.Run(new HostForm(title, width, height, url, htmlFile, autoClose));
            return Environment.ExitCode;
        }
    }
}
