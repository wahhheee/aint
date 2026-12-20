using System.Diagnostics;
using System.IO;
using System.IO.Compression;
using System.Security.Cryptography;
using System.Text.RegularExpressions;

namespace Aint;

internal record UpdatePackage(string Path, string Version, string Sha256);

// 只更新发布清单里的文件。目标目录里还可能有用户的作品、资料库和其他工具。
internal sealed class PortableUpdate : IDisposable
{
    private const string CleanupKey = "AINT_PREVIOUS_WINDOW";
    private readonly string root;
    private readonly string stage;
    private readonly string id = Guid.NewGuid().ToString("N");
    private readonly List<string> files = [];
    private bool keepBackup;

    private PortableUpdate(string directory)
    {
        root = directory;
        stage = Path.Combine(root, ".aint-update-" + id);
        Directory.CreateDirectory(stage);
    }

    private static bool Allowed(string path) => path is "aint.exe" or "aint-cli.exe" or "LICENSE"
        or "使用说明.md" or "创作指南.md" or "skills/aint-work/SKILL.md" or "skills/aint-work/agents/openai.yaml" ||
        Regex.IsMatch(path, @"\A(examples/[a-z0-9-]+\.zip|schemas/[a-zA-Z0-9-]+(\.schema\.json|\.md)|skills/aint-work/references/[a-z0-9-]+\.md)\z");

    private string Destination(string file)
    {
        var current = root;
        foreach (var part in file.Split('/'))
        {
            current = Path.Combine(current, part);
            try
            {
                if (File.GetAttributes(current).HasFlag(FileAttributes.ReparsePoint))
                    throw new InvalidDataException("程序目录中包含链接，请改用手动更新。");
            }
            catch (FileNotFoundException) { }
            catch (DirectoryNotFoundException) { }
        }
        return current;
    }

    internal static PortableUpdate Prepare(UpdatePackage package, string directory, string data)
    {
        // 同一只读句柄完成复核和解压，防止校验后路径指向不同的文件。
        using var input = File.OpenRead(package.Path);
        if (!Convert.ToHexString(SHA256.HashData(input)).Equals(package.Sha256, StringComparison.OrdinalIgnoreCase))
            throw new InvalidDataException("更新包校验失败，请重新下载。");
        input.Position = 0;
        using var archive = new ZipArchive(input, ZipArchiveMode.Read);
        var update = new PortableUpdate(directory);
        try
        {
            var seen = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            long remaining = 512L << 20;
            var buffer = new byte[128 << 10];
            foreach (var entry in archive.Entries)
            {
                const string prefix = "AINT/";
                if (!entry.FullName.StartsWith(prefix, StringComparison.Ordinal))
                    throw new InvalidDataException("无法识别更新包的顶层目录。");
                var file = entry.FullName[prefix.Length..];
                if (!Allowed(file) || !seen.Add(file) || entry.Length <= 0 || entry.Length > remaining ||
                    seen.Count > 256 || ((entry.ExternalAttributes >> 16) & 0xf000) == 0xa000)
                    throw new InvalidDataException("更新包的文件清单有误，请改用手动更新。");
                var target = update.Destination(file);
                var relative = Path.GetRelativePath(data, target);
                if (!Path.IsPathRooted(relative) && !relative.StartsWith(@"..\", StringComparison.Ordinal))
                    throw new InvalidDataException("更新目标与资料库重叠，请改用手动更新。");
                var path = Path.Combine(update.stage, "new", file);
                Directory.CreateDirectory(Path.GetDirectoryName(path)!);
                using var source = entry.Open();
                using var output = new FileStream(path, FileMode.CreateNew, FileAccess.Write, FileShare.None);
                long length = 0;
                int n;
                while ((n = source.Read(buffer)) > 0)
                {
                    length += n;
                    if (length > entry.Length) throw new InvalidDataException("文件超过预期大小。");
                    output.Write(buffer, 0, n);
                }
                if (length != entry.Length) throw new InvalidDataException("更新文件不完整。");
                remaining -= length;
                update.files.Add(file);
            }
            if (!seen.Contains("aint.exe") || !seen.Contains("aint-cli.exe") || !seen.Contains("skills/aint-work/SKILL.md"))
                throw new InvalidDataException("更新包缺少必要的程序文件。");
            return update;
        }
        catch
        {
            update.Dispose();
            throw;
        }
    }

    // 在核心完全退出后执行。同卷移动避免二次复制。启动失败或文件被占用时按相反顺序复原。
    internal void Apply(Action restart)
    {
        // 同一套程序可配合多个 --data 实例。防止并发替换，也不改动仍在别处运行的核心。
        var undo = new Stack<(string Destination, string? Old)>();
        using var lease = new FileStream(Path.Combine(root, ".aint-update.lock"), FileMode.CreateNew,
            FileAccess.Write, FileShare.None, 1, FileOptions.DeleteOnClose);
        try
        {
            using (File.Open(Destination("aint-cli.exe"), FileMode.Open, FileAccess.ReadWrite, FileShare.None)) { }
            foreach (var file in files.OrderBy(f => f == "aint.exe"))
            {
                var destination = Destination(file);
                Directory.CreateDirectory(Path.GetDirectoryName(destination)!);
                string? old = null;
                if (File.Exists(destination))
                {
                    // Windows 可将正在运行的映像重命名，退出后由新窗口回收它。
                    old = file == "aint.exe" ? Previous(root, id) : Path.Combine(stage, "old", file);
                    Directory.CreateDirectory(Path.GetDirectoryName(old)!);
                    File.Move(destination, old);
                    undo.Push((destination, old));
                }
                File.Move(Path.Combine(stage, "new", file), destination);
                if (old == null) undo.Push((destination, null));
            }
            restart();
        }
        catch (Exception error)
        {
            foreach (var (dest, old) in undo)
            {
                try
                {
                    if (old == null) File.Delete(dest);
                    else File.Move(old, dest, overwrite: true);
                }
                catch (Exception) { keepBackup = true; }
            }
            if (keepBackup)
                throw new IOException($"部分文件未能复原，请保留 {stage} 和 {Previous(root, id)}，手动解压完整的安装包。", error);
            throw new IOException("更新未完成，已还原程序文件。请关闭其他 AINT 实例后重试。\n" + error.Message, error);
        }
    }

    internal void Restart(string[] args)
    {
        // 单文件 .NET 程序可从原路径延迟加载程序集。须在移动自身之前初始化进程组件。
        using var next = new Process { StartInfo = new ProcessStartInfo(Path.Combine(root, "aint.exe")) { UseShellExecute = false } };
        foreach (var arg in args) next.StartInfo.ArgumentList.Add(arg);
        next.StartInfo.Environment[CleanupKey] = id;
        Apply(() =>
        {
            if (!next.Start()) throw new IOException("无法启动新版 AINT。");
        });
    }

    private static string Previous(string dir, string token) => Path.Combine(dir, $".aint-{token}.old");

    internal static async Task CleanupAsync()
    {
        var token = Environment.GetEnvironmentVariable(CleanupKey);
        Environment.SetEnvironmentVariable(CleanupKey, null);
        if (!Guid.TryParseExact(token, "N", out var id)) return;
        var path = Previous(AppContext.BaseDirectory, id.ToString("N"));
        for (int i = 0; i < 40; i++)
        {
            try { File.Delete(path); return; }
            catch (Exception e) when (e is IOException or UnauthorizedAccessException) { await Task.Delay(250); }
        }
    }

    public void Dispose()
    {
        if (keepBackup) return;
        try { Directory.Delete(stage, recursive: true); }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
    }
}
