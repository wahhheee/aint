using System.Runtime.InteropServices;
using System.Windows;

namespace Aint;

internal static class WindowFrame
{
    [StructLayout(LayoutKind.Sequential)]
    private struct PixelRect
    {
        public int Left, Top, Right, Bottom;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct MonitorInfo
    {
        public int Size;
        public PixelRect Bounds, Work;
        public uint Flags;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct Placement
    {
        public int Size, Flags, Show, MinX, MinY, MaxX, MaxY;
        public PixelRect Normal;
    }

    [DllImport("user32.dll")]
    private static extern bool GetWindowPlacement(nint hwnd, ref Placement placement);

    [DllImport("user32.dll")]
    private static extern bool SetWindowPlacement(nint hwnd, ref Placement placement);

    [DllImport("user32.dll")]
    private static extern nint MonitorFromWindow(nint hwnd, uint flags);

    [DllImport("user32.dll")]
    private static extern bool GetMonitorInfoW(nint monitor, ref MonitorInfo info);

    [DllImport("user32.dll")]
    private static extern bool GetWindowRect(nint hwnd, out PixelRect bounds);

    [DllImport("user32.dll")]
    private static extern uint GetDpiForWindow(nint hwnd);

    [StructLayout(LayoutKind.Sequential)]
    private struct MouseTracking
    {
        public int Size, Flags;
        public nint Window;
        public int HoverTime;
    }

    [DllImport("user32.dll")]
    private static extern bool TrackMouseEvent(ref MouseTracking tracking);

    public static void TrackCaptionLeave(nint hwnd)
    {
        const int leave = 0x2, nonClient = 0x10;
        var tracking = new MouseTracking { Size = Marshal.SizeOf<MouseTracking>(), Flags = leave | nonClient, Window = hwnd };
        TrackMouseEvent(ref tracking);
    }

    // 不同缩放比例的屏幕可能有重叠的 WPF 逻辑坐标。成对使用系统工作区像素坐标，
    // 由 Windows 在外接屏断开、分辨率或任务栏位置改变后校正窗口。
    public static Rect NormalBounds(nint hwnd)
    {
        var p = new Placement { Size = Marshal.SizeOf<Placement>() };
        if (!GetWindowPlacement(hwnd, ref p)) return Rect.Empty;
        var r = p.Normal;
        return new Rect(new Point(r.Left, r.Top), new Point(r.Right, r.Bottom));
    }

    public static void Restore(nint hwnd, Rect bounds)
    {
        var p = new Placement
        {
            Size = Marshal.SizeOf<Placement>(),
            Show = 0, // 此时窗口仍隐藏，显示与最大化交给 WPF。
            Normal = new PixelRect
            {
                Left = (int)bounds.Left,
                Top = (int)bounds.Top,
                Right = (int)bounds.Right,
                Bottom = (int)bounds.Bottom
            }
        };
        var dpi = GetDpiForWindow(hwnd);
        // 跨屏时 WPF 会在 WM_DPICHANGED 中按比例调整尺寸。切换完 DPI 后按记录的像素复位。
        if (SetWindowPlacement(hwnd, ref p) && GetDpiForWindow(hwnd) != dpi)
            SetWindowPlacement(hwnd, ref p);
    }

    // 最大化会把不可见的缩放边框留在工作区外。WindowChrome 将它纳入客户区，
    // 用当前屏幕的实际像素差还原四边，不能套用主屏的边框宽度。
    public static Thickness MaximizedInsets(nint hwnd)
    {
        const uint nearest = 2;
        var monitor = MonitorFromWindow(hwnd, nearest);
        var info = new MonitorInfo { Size = Marshal.SizeOf<MonitorInfo>() };
        var dpi = GetDpiForWindow(hwnd);
        if (dpi == 0 || !GetMonitorInfoW(monitor, ref info) || !GetWindowRect(hwnd, out var window))
            return SystemParameters.WindowResizeBorderThickness;
        double Dip(int pixels) => Math.Max(0, pixels) * 96.0 / dpi;
        var work = info.Work;
        return new Thickness(Dip(work.Left - window.Left), Dip(work.Top - window.Top),
            Dip(window.Right - work.Right), Dip(window.Bottom - work.Bottom));
    }
}
