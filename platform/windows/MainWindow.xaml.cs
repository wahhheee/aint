using Aint.Skills;
using Microsoft.Web.WebView2.Core;
using System.ComponentModel;
using System.IO;
using System.Text;
using System.Text.Json;
using System.Windows;
using System.Windows.Threading;

namespace Aint;

public partial class MainWindow : Window
{
    private const string Origin = "https://aint.invalid/";
    private readonly string data;
    private readonly string[] args;
    private readonly Task<CoreWebView2Environment> webEnvironment;
    private CoreClient? client;
    private PortableUpdate? update;
    private int page;
    private readonly DispatcherTimer startup = new() { Interval = TimeSpan.FromSeconds(30) };
    private bool dirty, closing, failed, choosing;
    internal bool IsClosing => closing;
    private record Command(int Id, string Action, string Value);

    public MainWindow(string data, IEnumerable<string> args)
    {
        this.data = data;
        this.args = args.ToArray();
        // 提前启动浏览器进程，与窗口布局并行。控制器仍待窗口加载后才绑定。
        webEnvironment = CreateEnvironment(data);
        InitializeComponent();
        Width = Math.Min(Width, SystemParameters.WorkArea.Width * .9);
        Height = Math.Min(Height, SystemParameters.WorkArea.Height * .9);
        RestoreWindow();
    }

    private static async Task<CoreWebView2Environment> CreateEnvironment(string data) =>
        await CoreWebView2Environment.CreateAsync(null, Path.Combine(data, "cache", "WebView2"));

    private async void OnLoaded(object sender, RoutedEventArgs e)
    {
        try
        {
            startup.Tick += (_, _) =>
            {
                startup.Stop();
                Fail("应用界面未能完成加载。请确认两个程序文件来自同一版本，再重新打开 AINT。");
            };
            startup.Start();
            client = new CoreClient(args);
            client.Message += (source, message) => Dispatcher.InvokeAsync(() => Post(source, message));
            client.Disconnected += error => Dispatcher.InvokeAsync(() => Fail(error));
            // 核心打开资料库时并行初始化 WebView2，不让两个进程串行等待。
            var environment = await webEnvironment;
            if (closing) return;
            await Task.WhenAll(client.Ready, Web.EnsureCoreWebView2Async(environment));
            if (closing) return;
            var view = Web.CoreWebView2;
            view.Settings.AreDevToolsEnabled = false;
            view.Settings.AreBrowserAcceleratorKeysEnabled = false;
            view.Settings.AreHostObjectsAllowed = false;
            view.Settings.IsSwipeNavigationEnabled = false;
            view.Settings.IsZoomControlEnabled = false;
            view.Settings.IsStatusBarEnabled = false;
            view.Settings.IsGeneralAutofillEnabled = false;
            view.Settings.IsPasswordAutosaveEnabled = false;
            view.Settings.IsPinchZoomEnabled = false;
            view.Settings.IsBuiltInErrorPageEnabled = false;
            view.Settings.AreDefaultScriptDialogsEnabled = false;
            view.NavigationStarting += (_, nav) =>
            {
                if (!IsPage(nav.Uri)) { nav.Cancel = true; return; }
                client.Post(new("attach", Page: ++page));
                startup.Stop();
                startup.Start();
            };
            view.NavigationCompleted += (_, nav) =>
            {
                // 隐藏窗口里的渲染进度会受系统节流。文档就绪即可显示，避免等页面的首帧通知才解除隐藏。
                if (nav.IsSuccess) ShowContent();
                else if (nav.WebErrorStatus != CoreWebView2WebErrorStatus.OperationCanceled)
                    Dispatcher.InvokeAsync(() => Fail("页面载入失败，请重新打开应用。"));
            };
            view.DOMContentLoaded += (_, _) => ShowContent();
            void UpdateNavigation()
            {
                // 替换当前路由不会增加历史记录。首项位于子页面时，界面仍可返回所属的书架或创作页。
                BackButton.IsEnabled = view.CanGoBack ||
                    (IsPage(view.Source) && new Uri(view.Source).AbsolutePath.TrimEnd('/') != "/app");
                ForwardButton.IsEnabled = view.CanGoForward;
            }
            view.HistoryChanged += (_, _) => UpdateNavigation();
            view.SourceChanged += (_, _) => UpdateNavigation();
            view.FrameNavigationStarting += (_, nav) => nav.Cancel = true;
            view.NewWindowRequested += (_, popup) => popup.Handled = true;
            view.DownloadStarting += (_, download) => download.Cancel = true;
            view.PermissionRequested += (_, permission) => permission.State = CoreWebView2PermissionState.Deny;
            view.ContextMenuRequested += (_, menu) =>
            {
                if (!menu.ContextMenuTarget.IsEditable && !menu.ContextMenuTarget.HasSelection) menu.Handled = true;
            };
            view.ProcessFailed += (_, failure) =>
            {
                if (failure.ProcessFailedKind is CoreWebView2ProcessFailedKind.BrowserProcessExited
                    or CoreWebView2ProcessFailedKind.RenderProcessExited)
                    Dispatcher.InvokeAsync(() => Fail("界面进程已退出。请重新打开 AINT，已保存的进度不受影响。"));
            };
            view.AddWebResourceRequestedFilter("*", CoreWebView2WebResourceContext.All,
                CoreWebView2WebResourceRequestSourceKinds.All);
            view.WebResourceRequested += ResourceRequested;
            view.WebMessageReceived += MessageReceived;
            view.Navigate(Origin + "app");
        }
        catch (WebView2RuntimeNotFoundException) { Fail("请安装 Microsoft Edge WebView2 运行时，然后重新启动 AINT。"); }
        catch (Exception ex) { Fail(ex.Message); }
    }

    private void ShowContent()
    {
        if (closing || Web.Visibility == Visibility.Visible) return;
        Web.Visibility = Visibility.Visible;
        if (IsActive) Web.Focus();
    }

    private static bool IsPage(string uri)
    {
        if (!uri.StartsWith(Origin, StringComparison.Ordinal) || !Uri.TryCreate(uri, UriKind.Absolute, out var parsed))
            return false;
        var path = parsed.AbsolutePath;
        return path == "/app" || path.StartsWith("/app/", StringComparison.Ordinal);
    }

    private async void ResourceRequested(object? sender, CoreWebView2WebResourceRequestedEventArgs e)
    {
        var pending = e.GetDeferral();
        try
        {
            if (closing || client == null) return;
            var uri = e.Request.Uri;
            var env = Web.CoreWebView2.Environment;
            if (e.Request.Method != "GET" || !uri.StartsWith(Origin, StringComparison.Ordinal))
            {
                e.Response = env.CreateWebResourceResponse(null, 403, "Forbidden", "");
                return;
            }
            var (header, bytes) = await client.RequestAsync(new("resource", Value: uri));
            if (closing) return;
            // WebView2 在回调结束后才读取响应流，不能在此处释放。
            e.Response = env.CreateWebResourceResponse(new MemoryStream(bytes, false), header.Status,
                header.Status == 200 ? "OK" : "Error", header.Value ?? "");
        }
        catch (Exception ex) { _ = Dispatcher.InvokeAsync(() => Fail(ex.Message)); }
        finally { pending.Complete(); }
    }

    private async void MessageReceived(object? sender, CoreWebView2WebMessageReceivedEventArgs e)
    {
        if (closing || !IsPage(e.Source) || client == null) return;
        int source = page;
        string message;
        try { message = e.TryGetWebMessageAsString(); }
        catch (ArgumentException) { return; }
        if (string.IsNullOrEmpty(message)) return;
        if (message[0] == '!')
        {
            client.Post(new("message", Page: source), Encoding.UTF8.GetBytes(message[1..]));
            return;
        }
        if (message[0] != '@') return;
        Command? command;
        try { command = JsonSerializer.Deserialize<Command>(message.AsSpan(1), JsonSerializerOptions.Web); }
        catch (JsonException) { return; }
        if (command == null) return;
        switch (command.Action)
        {
            case "ready":
                startup.Stop();
                ShowContent();
                break;
            case "title":
                startup.Stop();
                Title = command.Value;
                break;
            case "dirty": dirty = command.Value == "1"; break;
            case "sidebar": SidebarLabel(command.Value); break;
            case "uiFont": SetCaptionFont(command.Value); break;
            case "theme": SetTheme(command.Value == "dark"); break;
            case "minimize": SystemCommands.MinimizeWindow(this); break;
            default:
                if (command.Id <= 0) return;
                // 系统文件选择器会启动嵌套消息循环，须在 WebView2 回调退出之后打开。
                await Dispatcher.Yield();
                if (closing || source != page) return;
                await HandleCommandAsync(source, command);
                break;
        }
    }

    private async Task HandleCommandAsync(int source, Command command)
    {
        void Reply(string op, string body) =>
            Post(source, JsonSerializer.Serialize(new { id = command.Id, op, body }));
        try
        {
            string result = command.Action switch
            {
                "webViewInfo" => "Microsoft Edge WebView2 " + Web.CoreWebView2.Environment.BrowserVersionString,
                "fonts" => await Task.Run(SystemFontsJson),
                "skillStatus" => await Task.Run(() => JsonSerializer.Serialize(
                    SkillInstaller.Current().Status(), JsonSerializerOptions.Web)),
                "webStatus" or "startWeb" or "stopWeb" =>
                    (await client!.RequestAsync(new("web", Action: command.Action, Value: command.Value))).Header.Value,
                "updateAuto" or "updateStatus" or "updateCheck" or "updateDownload" or "updateCancel" or "updatePreference" =>
                    (await client!.RequestAsync(new("update", Action: command.Action, Value: command.Value))).Header.Value,
                "updateInstall" => await PrepareUpdateAsync(command.Value),
                _ => await DocumentAsync(command)
            };
            Reply("response", result);
        }
        catch (Exception ex) { Reply("error", ex.Message); }
    }

    private async Task<string> PrepareUpdateAsync(string version)
    {
        if (choosing || dirty) throw new InvalidOperationException("请先完成文件操作并保存改动，再安装更新。");
        if (MessageBox.Show(this, $"要重启并更新至 {version} 吗？请确认生成任务已经结束。", "AINT",
            MessageBoxButton.OKCancel, MessageBoxImage.Question, MessageBoxResult.Cancel) != MessageBoxResult.OK)
            return "";
        choosing = true;
        Web.IsEnabled = false;
        try
        {
            var reply = await client!.RequestAsync(new("update", Action: "updateInstall", Value: version));
            var package = JsonSerializer.Deserialize<UpdatePackage>(reply.Header.Value, JsonSerializerOptions.Web);
            if (package == null || package.Version != version) throw new InvalidDataException("请重新检查版本。");
            update = await Task.Run(() => PortableUpdate.Prepare(package, AppContext.BaseDirectory, data));
        }
        finally
        {
            choosing = false;
            if (!closing) Web.IsEnabled = true;
        }
        if (!closing && !failed && !dirty) Close();
        if (update != null && (!closing || failed))
        {
            update.Dispose();
            update = null;
            throw new InvalidOperationException("应用未能正常关闭，更新已暂停。");
        }
        return "";
    }

    private void Post(int source, string message)
    {
        if (!closing && source == page && Web.CoreWebView2 is { } view && IsPage(view.Source))
            view.PostWebMessageAsString(message);
    }

    private void SendCommand(string body)
    {
        Post(page, JsonSerializer.Serialize(new { op = "command", body }));
        Web.Focus();
    }

    private void Fail(string error)
    {
        if (closing || failed) return;
        failed = true;
        MessageBox.Show(this, error, "AINT", MessageBoxButton.OK, MessageBoxImage.Error);
        Close();
    }

    private void OnClosing(object? sender, CancelEventArgs e)
    {
        if (closing) return;
        if (!failed && choosing)
        {
            e.Cancel = true;
            MessageBox.Show(this, "请等待当前文件操作完成后再关闭。", "AINT");
            return;
        }
        if (!failed && dirty && MessageBox.Show(this, "有改动尚未保存，仍要关闭 AINT 吗？", "AINT",
            MessageBoxButton.YesNo, MessageBoxImage.Warning, MessageBoxResult.No) != MessageBoxResult.Yes)
        {
            e.Cancel = true;
            return;
        }
        closing = true;
        startup.Stop();
        SaveWindow();
    }

    protected override async void OnClosed(EventArgs e)
    {
        base.OnClosed(e);
        // 让系统完成原生关闭动效。持有实例锁直到写入和模板进程全部收尾。
        try
        {
            Web.Dispose();
            if (client != null) await client.DisposeAsync();
            if (update != null && !failed) await Task.Run(() => update.Restart(args));
        }
        catch (Exception error) when (update != null)
        {
            MessageBox.Show(error.Message, "AINT 更新未完成", MessageBoxButton.OK, MessageBoxImage.Warning);
        }
        finally
        {
            update?.Dispose();
            Application.Current.Shutdown();
        }
    }
}
