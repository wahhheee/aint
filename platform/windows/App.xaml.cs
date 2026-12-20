using System.IO;
using System.Security.Cryptography;
using System.Text;
using System.Windows;

namespace Aint;

public partial class App : Application
{
    private EventWaitHandle? activate;
    private EventWaitHandle? activated;
    private Mutex? lifetime;
    private bool owner;
    private RegisteredWaitHandle? registration;

    protected override void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);
        try
        {
            _ = PortableUpdate.CleanupAsync();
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
            if (!AcquireInstance(@"Local\AINT-" + key))
            {
                Shutdown();
                return;
            }
            var window = new MainWindow(data, args);
            MainWindow = window;
            registration = ThreadPool.RegisterWaitForSingleObject(activate!, (_, _) =>
                Dispatcher.InvokeAsync(() =>
                {
                    if (window.IsClosing) return;
                    if (window.WindowState == WindowState.Minimized) window.WindowState = WindowState.Normal;
                    window.Activate();
                    activated!.Set();
                }), null, Timeout.Infinite, false);
            window.Show();
        }
        catch (Exception ex)
        {
            MessageBox.Show(ex.GetBaseException().Message, "无法打开 AINT", MessageBoxButton.OK, MessageBoxImage.Error);
            Shutdown(1);
        }
    }

    // 退出中的旧窗口已不能响应激活。等它释放资料库后接手，避免把快速重开误判为重复启动。
    private bool AcquireInstance(string name)
    {
        lifetime = new Mutex(false, name + "-owner");
        activate = new EventWaitHandle(false, EventResetMode.AutoReset, name);
        activated = new EventWaitHandle(false, EventResetMode.AutoReset, name + "-ack");
        try
        {
            if (!lifetime.WaitOne(0))
            {
                activate.Set();
                if (WaitHandle.WaitAny([lifetime, activated], TimeSpan.FromSeconds(16)) != 0) return false;
            }
        }
        catch (AbandonedMutexException) { /* 前一实例异常退出，当前线程已取得互斥量。 */ }
        activate.Reset();
        activated.Reset();
        owner = true;
        return true;
    }

    protected override void OnExit(ExitEventArgs e)
    {
        registration?.Unregister(null);
        if (owner) lifetime?.ReleaseMutex();
        lifetime?.Dispose();
        activate?.Dispose();
        activated?.Dispose();
        base.OnExit(e);
    }
}
