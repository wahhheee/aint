using System.IO;
using System.Net.Http;

namespace Aint.Skills;

internal record SkillTarget(string Id, string Path, string State, bool Different = false, string? Issue = null);
internal record SkillStatus(bool Bundled, SkillTarget[] Targets, string? Issue = null);
internal record SkillChange(string Id, string Operation, bool GitHub, string State);
internal record SkillResult(string Source, string? Backup);

// 仅限 Windows 宿主使用。页面只能提交固定的目标标识，不接收任意 URL、文件名或用户目录。
internal sealed class SkillInstaller(string home, string packageDir, Func<string, string?> env, HttpClient http)
{
    private static readonly string[] Ids = ["claude", "codex", "opencode", "pi", "deepseek", "global"];
    private static readonly HttpClient Client = new(new HttpClientHandler { AllowAutoRedirect = false, UseCookies = false })
    {
        Timeout = TimeSpan.FromSeconds(25),
        MaxResponseContentBufferSize = 32 * 1024 * 1024
    };

    internal static SkillInstaller Current() => new(
        Environment.GetFolderPath(Environment.SpecialFolder.UserProfile),
        Path.Combine(AppContext.BaseDirectory, "skills", SkillPackage.Name),
        Environment.GetEnvironmentVariable, Client);

    private string Root(string id)
    {
        string? Config(string key)
        {
            var value = env(key)?.Trim();
            if (string.IsNullOrEmpty(value)) return null;
            if (value == "~") return home;
            if (value.StartsWith("~/") || value.StartsWith(@"~\")) value = Path.Join(home, value[2..]);
            if (!Path.IsPathFullyQualified(value))
                throw new InvalidOperationException($"{key} 需要使用绝对路径");
            return Path.GetFullPath(value);
        }

        if (!Path.IsPathFullyQualified(home)) throw new InvalidOperationException("无法确定当前用户的主目录");
        return id switch
        {
            "claude" => Config("CLAUDE_CONFIG_DIR") ?? Path.Combine(home, ".claude"),
            "codex" => Config("CODEX_HOME") ?? Path.Combine(home, ".codex"),
            "opencode" => Config("OPENCODE_CONFIG_DIR")
                ?? Path.Combine(Config("XDG_CONFIG_HOME") ?? Path.Combine(home, ".config"), "opencode"),
            "pi" => Config("PI_CODING_AGENT_DIR") ?? Path.Combine(home, ".pi", "agent"),
            "deepseek" => Config("DSH_HOME") ?? Path.Combine(home, ".dsh"),
            "global" => Path.Combine(home, ".agents"),
            _ => throw new ArgumentException("未知的技能安装位置")
        };
    }

    // 拒绝沿目录联接或符号链接替换其他位置的文件。权限错误不能被当作尚未安装。
    private static bool CheckDirectory(string path)
    {
        for (var dir = new DirectoryInfo(path); dir != null; dir = dir.Parent)
        {
            FileAttributes attributes;
            try { attributes = File.GetAttributes(dir.FullName); }
            catch (Exception e) when (e is DirectoryNotFoundException or FileNotFoundException) { continue; }
            if (attributes.HasFlag(FileAttributes.ReparsePoint))
                throw new IOException($"路径中有链接，请手动管理：{dir.FullName}");
            if (!attributes.HasFlag(FileAttributes.Directory))
                throw new IOException($"路径已被文件占用：{dir.FullName}");
        }
        return Directory.Exists(path);
    }

    private static bool LocalError(Exception e) =>
        e is IOException or UnauthorizedAccessException or InvalidOperationException or ArgumentException or InvalidDataException;

    internal SkillStatus Status()
    {
        SkillPackage? bundle = null;
        string? issue = null;
        try { bundle = SkillPackage.Bundled(packageDir); }
        catch (Exception e) when (LocalError(e)) { issue = e.Message; }
        return new SkillStatus(bundle != null, Ids.Select(id => Inspect(id, bundle)).ToArray(), issue);
    }

    private SkillTarget Inspect(string id, SkillPackage? bundle)
    {
        var target = "";
        try
        {
            target = Path.Combine(Root(id), "skills", SkillPackage.Name);
            if (string.Equals(target, packageDir, StringComparison.OrdinalIgnoreCase))
                return new(id, target, "blocked", Issue: "目标与随包技能目录相同，请先将 AINT 移到独立目录。");
            if (!CheckDirectory(target)) return new(id, target, "absent");
            var receipt = new FileInfo(Path.Combine(target, SkillPackage.Receipt));
            if (receipt.Exists && !receipt.Attributes.HasFlag(FileAttributes.ReparsePoint) && receipt.Length == 64)
            {
                var digest = File.ReadAllText(receipt.FullName);
                if (digest.All(char.IsAsciiHexDigit) && digest.Length == 64)
                {
                    if (SkillPackage.InstalledDigest(target) != digest) return new(id, target, "modified");
                    return new(id, target, "installed", bundle != null && bundle.Digest != digest);
                }
            }
            if (SkillPackage.IsManualCopy(target)) return new(id, target, "manual");
            return new(id, target, "blocked", Issue: "同名目录不属于 AINT，请移走或重命名后重试。");
        }
        catch (Exception e) when (LocalError(e)) { return new(id, target, "blocked", Issue: e.Message); }
    }

    internal async Task<SkillResult> ChangeAsync(SkillChange change)
    {
        if (!Ids.Contains(change.Id)) throw new ArgumentException("未知的技能安装位置");
        var current = Inspect(change.Id, null);
        if (current.Issue != null) throw new IOException(current.Issue);
        bool allowed = change.Operation switch
        {
            "install" => current.State == "absent",
            "refresh" or "uninstall" => current.State is "installed" or "manual" or "modified",
            _ => false
        };
        if (!allowed || change.State != current.State)
            throw new InvalidOperationException("安装状态已改变，请重新检测后再操作。");

        SkillPackage? package = null;
        string source = "";
        if (change.Operation != "uninstall")
        {
            package = change.GitHub ? null : SkillPackage.Bundled(packageDir);
            source = package == null ? "github" : "bundle";
            package ??= await SkillPackage.FromGitHubAsync(http);
        }

        return new SkillResult(source, Replace(current, package));
    }

    private string? Replace(SkillTarget current, SkillPackage? package)
    {
        var folder = Directory.GetParent(current.Path)!;
        string root = folder.Parent!.FullName;
        string token = Guid.NewGuid().ToString("N");
        // 临时目录和备份放在 skills 之外，避免助手递归发现重复的 SKILL.md。
        string stage = Path.Combine(root, ".aint-stage-" + token);
        string? backup = null;
        try
        {
            CheckDirectory(current.Path);
            if (package != null)
            {
                folder.Create();
                package.Write(stage);
            }
            // 联网或写盘期间用户可能修改了文件。检测结果改变时保留现状，重新征得用户确认。
            if (Inspect(current.Id, null) != current) throw new IOException("安装状态已改变，请重新检测后再操作。");
            if (current.State != "absent")
            {
                backup = Path.Combine(root, $".aint-work-backup-{DateTime.Now:yyyyMMdd-HHmmss}-{token[..8]}");
                Directory.Move(current.Path, backup);
            }
            try
            {
                if (package != null) Directory.Move(stage, current.Path);
            }
            catch (Exception e) when (backup != null)
            {
                try { Directory.Move(backup, current.Path); }
                catch (Exception restore) when (LocalError(restore))
                {
                    throw new IOException($"无法恢复原位置，原技能已保留在 {backup}", e);
                }
                throw;
            }
            if (backup != null && current.State == "installed")
            {
                // 只清理与安装收据一致的副本。手动安装、有改动或被占用时保留原目录。
                try
                {
                    if (SkillPackage.RemoveUnchanged(backup)) backup = null;
                }
                catch (Exception e) when (LocalError(e)) { }
            }
            return backup;
        }
        finally
        {
            if (Directory.Exists(stage)) Directory.Delete(stage, true);
        }
    }
}
