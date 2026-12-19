using Microsoft.Win32;
using System.Diagnostics;

namespace Aint;

public partial class MainWindow
{
    private async Task<string> DocumentAsync(Command command)
    {
        if (choosing) throw new InvalidOperationException("请先完成当前文件操作");
        choosing = true;
        try { return await SelectFileAsync(command); }
        finally
        {
            choosing = false;
            if (!closing) Web.Focus();
        }
    }

    private async Task<string> SelectFileAsync(Command command)
    {
        var request = new Header("document", Action: command.Action, Value: command.Value);
        switch (command.Action)
        {
            case "openData" or "openLogs":
                var folder = (await client!.RequestAsync(request)).Header.Value;
                Process.Start(new ProcessStartInfo(folder) { UseShellExecute = true })?.Dispose();
                return "ok";
            case "folder":
                await client!.RequestAsync(request);
                var picker = new OpenFolderDialog { Title = "选择包含 work.yaml 的作品文件夹" };
                return picker.ShowDialog(this) == true ? picker.FolderName : "";
            case "preview":
                var open = new OpenFileDialog { Title = "选择 AINT 数据包", Filter = "AINT 数据包|*.aint.zip;*.zip" };
                if (open.ShowDialog(this) != true) return "";
                request = request with { File = open.FileName };
                break;
            case "backup" or "download":
                bool backup = command.Action == "backup";
                var save = new SaveFileDialog
                {
                    Title = backup ? "导出 AINT 数据" : "导出作品版本",
                    Filter = "ZIP 压缩包|*.zip",
                    FileName = backup ? $"AINT-{DateTime.Now:yyyyMMdd-HHmmss}.aint.zip" : "AINT-作品.zip",
                    DefaultExt = ".zip",
                    AddExtension = true,
                    OverwritePrompt = true
                };
                if (save.ShowDialog(this) != true) return "";
                request = request with { File = save.FileName };
                break;
            case "restore" or "discard" or "rollback": break;
            default: throw new ArgumentException("未知的文件操作");
        }
        return (await client!.RequestAsync(request)).Header.Value ?? "";
    }
}
