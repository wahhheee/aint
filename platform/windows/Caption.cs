using System.IO;
using System.Runtime.InteropServices;
using System.Text.Json;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Shell;

namespace Aint;

public partial class MainWindow
{
    private bool dark, maxPressed, maxHover;
    private string WindowFile => Path.Combine(data, "cache", "window.json");
    private Rect workBounds = Rect.Empty;
    private bool maximizeOnShow;
    private record Placement(double Left, double Top, double Width, double Height, bool Maximized, bool Dark, bool Pixels = false);

    private void RestoreWindow()
    {
        try
        {
            var p = JsonSerializer.Deserialize<Placement>(File.ReadAllBytes(WindowFile));
            if (p == null) return;
            if (p.Pixels)
            {
                if (p.Width is < 1 or > 65535 || p.Height is < 1 or > 65535 ||
                    Math.Abs(p.Left) > 65535 || Math.Abs(p.Top) > 65535) return;
                workBounds = new Rect(p.Left, p.Top, p.Width, p.Height);
                WindowStartupLocation = WindowStartupLocation.Manual;
            }
            else
            {
                // 升级前的缓存用设备无关单位，下一次关闭时自动转换。
                var bounds = new Rect(SystemParameters.VirtualScreenLeft, SystemParameters.VirtualScreenTop,
                    SystemParameters.VirtualScreenWidth, SystemParameters.VirtualScreenHeight);
                if (bounds.Contains(new Point(p.Left + 80, p.Top + 18)))
                {
                    WindowStartupLocation = WindowStartupLocation.Manual;
                    Left = p.Left;
                    Top = p.Top;
                }
                Width = Math.Clamp(p.Width, MinWidth, Math.Max(MinWidth, bounds.Width));
                Height = Math.Clamp(p.Height, MinHeight, Math.Max(MinHeight, bounds.Height));
            }
            maximizeOnShow = p.Maximized;
            SetTheme(p.Dark);
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException or JsonException or ArgumentException) { }
    }

    private void SaveWindow()
    {
        var r = WindowFrame.NormalBounds(new WindowInteropHelper(this).Handle);
        if (r.IsEmpty) return;
        try
        {
            var p = new Placement(r.X, r.Y, r.Width, r.Height, WindowState == WindowState.Maximized, dark, true);
            File.WriteAllBytes(WindowFile, JsonSerializer.SerializeToUtf8Bytes(p));
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
    }

    protected override void OnSourceInitialized(EventArgs e)
    {
        base.OnSourceInitialized(e);
        var source = (HwndSource)PresentationSource.FromVisual(this);
        if (!workBounds.IsEmpty) WindowFrame.Restore(source.Handle, workBounds);
        if (maximizeOnShow) WindowState = WindowState.Maximized;
        UpdateIconFrames(VisualTreeHelper.GetDpi(this));
        DpiChanged += (_, change) => UpdateIconFrames(change.NewDpi);
        source.AddHook(HandleCaption);
        WindowChrome.SetWindowChrome(this, new WindowChrome
        {
            CaptionHeight = 38,
            ResizeBorderThickness = new Thickness(6),
            // 由系统先命中三条边，避免 WebView2 的子窗口截走窗口缩放手势。
            NonClientFrameEdges = NonClientFrameEdges.Left | NonClientFrameEdges.Right | NonClientFrameEdges.Bottom,
            // 保留系统边框和 DWM 合成。厚度全为零会让 WPF 设置矩形窗口区域，失去系统圆角。
            GlassFrameThickness = new Thickness(1),
            UseAeroCaptionButtons = false
        });
        const int dwmWindowCornerPreference = 33;
        int round = 2;
        DwmSetWindowAttribute(source.Handle, dwmWindowCornerPreference, ref round, sizeof(int));
        UpdateState(this, EventArgs.Empty);
        SetTheme(dark);
    }

    private void UpdateIconFrames(DpiScale dpi)
    {
        // WPF 直接把 ICO 用作 Image 时会取 16 像素的首帧。按实际像素选帧，非标准缩放优先缩小大图。
        if (Icon is not BitmapFrame { Decoder: { } decoder })
        {
            CaptionIcon.Source = StartupIcon.Source = Icon;
            return;
        }
        var frames = decoder.Frames.OrderBy(frame => frame.PixelWidth).ToArray();
        BitmapFrame Pick(double width) =>
            frames.FirstOrDefault(frame => frame.PixelWidth >= Math.Round(width * dpi.DpiScaleX)) ?? frames[^1];
        CaptionIcon.Source = Pick(CaptionIcon.Width);
        StartupIcon.Source = Pick(StartupIcon.Width);
    }

    [DllImport("dwmapi.dll")]
    private static extern int DwmSetWindowAttribute(nint hwnd, int attribute, ref int value, int size);

    private void SetTheme(bool night)
    {
        dark = night;
        var paper = night ? Color.FromRgb(13, 13, 14) : Color.FromRgb(250, 250, 248);
        Background = new SolidColorBrush(paper);
        // 与界面的 --window-chrome 对齐，标题栏和导航形成连续底色。
        CaptionBar.Background = new SolidColorBrush(night ? Color.FromRgb(18, 18, 20) : Color.FromRgb(241, 241, 238));
        Foreground = new SolidColorBrush(night ? Color.FromRgb(236, 233, 227) : Color.FromRgb(25, 25, 27));
        Web.DefaultBackgroundColor = System.Drawing.Color.FromArgb(paper.R, paper.G, paper.B);
        Resources["Hover"] = new SolidColorBrush(night ? Color.FromArgb(30, 255, 255, 255) : Color.FromArgb(18, 0, 0, 0));
        Resources["Pressed"] = new SolidColorBrush(night ? Color.FromArgb(48, 255, 255, 255) : Color.FromArgb(34, 0, 0, 0));
        int value = night ? 1 : 0;
        if (PresentationSource.FromVisual(this) is HwndSource source)
            DwmSetWindowAttribute(source.Handle, 20, ref value, sizeof(int));
    }

    // 原生 HTMAXBUTTON 命中测试让系统显示贴靠布局，拖动、双击标题栏和边缘缩放交给 WindowChrome。
    private nint HandleCaption(nint hwnd, int msg, nint wParam, nint lParam, ref bool handled)
    {
        const int windowPosChanged = 0x47;
        if (msg == windowPosChanged && WindowState == WindowState.Maximized)
            Layout.Margin = WindowFrame.MaximizedInsets(hwnd);
        const int hitTest = 0x84, ncMove = 0xA0, ncDown = 0xA1, ncUp = 0xA2, ncLeave = 0x2A2, max = 9;
        if (msg == hitTest && MaximizeButton.IsLoaded)
        {
            var p = MaximizeButton.PointFromScreen(new Point((short)lParam, (short)(lParam >> 16)));
            if (p.X >= 0 && p.X < MaximizeButton.ActualWidth && p.Y >= (WindowState == WindowState.Maximized ? 0 : 5)
                && p.Y < MaximizeButton.ActualHeight)
            {
                handled = true;
                return max;
            }
        }
        if (msg == ncDown && wParam == max)
        {
            MaximizeButton.SetResourceReference(BackgroundProperty, "Pressed");
            maxPressed = handled = true;
        }
        else if (msg == ncUp && wParam == max)
        {
            if (maxPressed) ToggleMaximize(this, new RoutedEventArgs());
            maxPressed = maxHover = false;
            handled = true;
            MaximizeButton.ClearValue(BackgroundProperty);
        }
        else if (msg == ncMove && wParam == max && !maxHover)
        {
            // 指针可能直接进入 WebView2 子窗口或移出整个窗口，父窗口收不到下一次客户区移动。
            maxHover = true;
            WindowFrame.TrackCaptionLeave(hwnd);
            if (!maxPressed) MaximizeButton.SetResourceReference(BackgroundProperty, "Hover");
        }
        else if ((maxHover || maxPressed) && (msg == ncLeave || (msg == ncMove && wParam != max) || msg == 0x200))
        {
            maxPressed = maxHover = false;
            MaximizeButton.ClearValue(BackgroundProperty);
        }
        return 0;
    }

    private void UpdateState(object? sender, EventArgs e)
    {
        bool maximized = WindowState == WindowState.Maximized;
        MaximizeButton.Content = maximized ? "\uE923" : "\uE922";
        AutomationProperties.SetName(MaximizeButton, maximized ? "还原" : "最大化");
        var border = SystemParameters.WindowResizeBorderThickness;
        Layout.Margin = maximized ? WindowFrame.MaximizedInsets(new WindowInteropHelper(this).Handle)
            : new Thickness(border.Left, 0, border.Right, border.Bottom);
    }

    private void ToggleMaximize(object sender, RoutedEventArgs e)
    {
        if (WindowState == WindowState.Maximized) SystemCommands.RestoreWindow(this);
        else SystemCommands.MaximizeWindow(this);
    }
    private void Minimize(object sender, RoutedEventArgs e) => SystemCommands.MinimizeWindow(this);
    private void Exit(object sender, RoutedEventArgs e) => Close();
    private void ToggleSidebar(object sender, RoutedEventArgs e) => SendCommand("sidebar");
    private void SidebarLabel(string label)
    {
        SidebarButton.IsEnabled = !string.IsNullOrEmpty(label);
        SidebarButton.ToolTip = SidebarButton.IsEnabled ? label + " (Ctrl+B)" : null;
        AutomationProperties.SetName(SidebarButton, SidebarButton.IsEnabled ? label : "切换侧栏");
    }
    private void Back(object sender, RoutedEventArgs e) => SendCommand("back");
    private void Forward(object sender, RoutedEventArgs e) => SendCommand("forward");
}
