using System.IO;
using System.Security.Cryptography;
using System.Text;
using System.Windows;

namespace Aint;

public partial class App : Application
{
    private EventWaitHandle? activate;
    private RegisteredWaitHandle? registration;

    protected override void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);
        try
        {
            var data = Path.Combine(AppContext.BaseDirectory, "aint-data");
            var args = new List<string>();
            for (int i = 0; i < e.Args.Length; i++)
            {
                var parts = e.Args[i].Split('=', 2);
                var name = parts[0].TrimStart('-');
                if (name is not ("data" or "fake-llm" or "log-level") || (parts.Length == 1 && i + 1 >= e.Args.Length))
                    throw new ArgumentException("支持的启动参数为 --data、--fake-llm 和 --log-level。");
                var value = parts.Length == 2 ? parts[1] : e.Args[++i];
                if (name == "data") data = Path.GetFullPath(value);
                else args.AddRange(["--" + name, value]);
            }
            data = Path.TrimEndingDirectorySeparator(data);
            args.AddRange(["--data", data]);
            var key = Convert.ToHexString(SHA256.HashData(Encoding.UTF8.GetBytes(data.ToUpperInvariant())));
            // 同目录的第二次双击只唤醒窗口。实际的跨程序互斥仍由核心的数据目录锁负责。
            activate = new EventWaitHandle(false, EventResetMode.AutoReset, @"Local\AINT-" + key, out bool first);
            if (!first)
            {
                activate.Set();
                Shutdown();
                return;
            }
            var window = new MainWindow(data, args);
            MainWindow = window;
            registration = ThreadPool.RegisterWaitForSingleObject(activate, (_, _) =>
                Dispatcher.InvokeAsync(() =>
                {
                    if (window.WindowState == WindowState.Minimized) window.WindowState = WindowState.Normal;
                    window.Activate();
                }), null, Timeout.Infinite, false);
            window.Show();
        }
        catch (Exception ex)
        {
            MessageBox.Show(ex.GetBaseException().Message, "无法打开 AINT", MessageBoxButton.OK, MessageBoxImage.Error);
            Shutdown(1);
        }
    }

    protected override void OnExit(ExitEventArgs e)
    {
        registration?.Unregister(null);
        activate?.Dispose();
        base.OnExit(e);
    }
}
