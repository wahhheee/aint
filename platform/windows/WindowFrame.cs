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

    [DllImport("user32.dll")]
    private static extern nint MonitorFromWindow(nint hwnd, uint flags);

    [DllImport("user32.dll")]
    private static extern bool GetMonitorInfoW(nint monitor, ref MonitorInfo info);

    [DllImport("user32.dll")]
    private static extern bool GetWindowRect(nint hwnd, out PixelRect bounds);

    [DllImport("user32.dll")]
    private static extern uint GetDpiForWindow(nint hwnd);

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
