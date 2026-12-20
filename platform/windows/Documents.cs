using Aint.Skills;
using Microsoft.Win32;
using System.Diagnostics;
using System.Text.Json;

namespace Aint;

public partial class MainWindow
{
    private async Task<string> DocumentAsync(Command command)
    {
        if (choosing) throw new InvalidOperationException("请先完成当前文件操作");
        choosing = true;
        try
        {
            if (command.Action != "skillChange") return await SelectFileAsync(command);
            var change = JsonSerializer.Deserialize<SkillChange>(command.Value, JsonSerializerOptions.Web)
                ?? throw new ArgumentException("缺少技能操作");
            var result = await Task.Run(() => SkillInstaller.Current().ChangeAsync(change));
            return JsonSerializer.Serialize(result, JsonSerializerOptions.Web);
        }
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
                var open = new OpenFileDialog { Title = "选择 AINT 数据包或旧版数据 ZIP", Filter = "AINT 数据包和旧版 ZIP|*.zip" };
                if (open.ShowDialog(this) != true) return "";
                request = request with { File = open.FileName };
                break;
            case "previewFolder":
                var legacy = new OpenFolderDialog { Title = "选择含有 aint.db 的旧版 aint-data 文件夹" };
                if (legacy.ShowDialog(this) != true) return "";
                request = request with { File = legacy.FolderName };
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
