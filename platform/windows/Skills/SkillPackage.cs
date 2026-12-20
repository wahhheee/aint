using System.IO;
using System.IO.Compression;
using System.Net.Http;
using System.Security.Cryptography;
using System.Text;

namespace Aint.Skills;

// 只接受创作指南和指定的参考文档。文件名由宿主确定，归档中的其他文件、脚本和路径都不会落盘。
internal sealed class SkillPackage
{
    internal const string Name = "aint-work";
    internal const string Policy = "agents/openai.yaml";
    internal const string Receipt = ".aint-work.sha256";
    internal const string Archive = "https://codeload.github.com/wahhheee/aint/zip/refs/heads/main";
    private const int MaxFile = 2 * 1024 * 1024;
    private static readonly UTF8Encoding Utf8 = new(false, true);
    private static readonly string[] Documents =
        ["SKILL.md", "references/design.md", "references/format.md", "references/writing.md"];
    private readonly Dictionary<string, byte[]> files;

    private SkillPackage(Dictionary<string, byte[]> files)
    {
        this.files = files;
        Digest = Fingerprint(files);
    }

    internal string Digest { get; }

    private static string Fingerprint(Dictionary<string, byte[]> files)
    {
        var inventory = files.OrderBy(f => f.Key, StringComparer.Ordinal)
            .Select(f => f.Key + " " + Convert.ToHexString(SHA256.HashData(f.Value)));
        return Convert.ToHexString(SHA256.HashData(Utf8.GetBytes(string.Join('\n', inventory))));
    }

    private static byte[] Read(Stream stream)
    {
        using var buffer = new MemoryStream();
        var chunk = new byte[16384];
        int n;
        while ((n = stream.Read(chunk)) != 0)
        {
            if (buffer.Length + n > MaxFile) throw new InvalidDataException("技能文件过大");
            buffer.Write(chunk, 0, n);
        }
        if (buffer.Length == 0) throw new InvalidDataException("技能文件为空");
        return buffer.ToArray();
    }

    internal static SkillPackage? Bundled(string directory)
    {
        try
        {
            return Load(file => File.OpenRead(Path.Combine(directory, file)));
        }
        catch (Exception e) when (e is FileNotFoundException or DirectoryNotFoundException)
        {
            return null;
        }
    }

    internal static async Task<SkillPackage> FromGitHubAsync(HttpClient client)
    {
        try
        {
            // 一次下载固定分支的同一份快照，避免跨提交混用主文件和参考文档。
            using var bytes = new MemoryStream(await client.GetByteArrayAsync(Archive));
            using var zip = new ZipArchive(bytes, ZipArchiveMode.Read);
            return Load(file => zip.GetEntry($"aint-main/skills/{Name}/{file}")?.Open()
                ?? throw new InvalidDataException($"GitHub 上的技能缺少 {file}"));
        }
        catch (Exception e) when (e is HttpRequestException or TaskCanceledException)
        {
            throw new IOException("无法从 GitHub 下载创作技能，请检查网络，或从安装包恢复 skills/aint-work 后重试。", e);
        }
    }

    private static SkillPackage Load(Func<string, Stream> open)
    {
        var files = new Dictionary<string, byte[]>();
        foreach (string file in Documents)
        {
            using var stream = open(file);
            var bytes = Read(stream);
            string text = Utf8.GetString(bytes).TrimStart('\uFEFF').ReplaceLineEndings("\n");
            if (string.IsNullOrWhiteSpace(text) || text.Contains('\0') || text.StartsWith("version https://git-lfs."))
                throw new InvalidDataException($"技能文件无效：{file}");
            files[file] = Utf8.GetBytes(file == "SKILL.md" ? ManualOnly(text) : text);
        }
        // 旧版压缩包和仓库可能还没有 Codex 策略，统一使用随宿主编译的手动调用策略。
        using var policy = typeof(SkillPackage).Assembly.GetManifestResourceStream("Aint.CodexPolicy")!;
        files[Policy] = Read(policy);
        return new SkillPackage(files);
    }

    // 只沿用本项目的一行式描述与正文。旧版本缺少手动调用标记，也不能用其他元数据覆盖该策略。
    private static string ManualOnly(string text)
    {
        var end = text.IndexOf("\n---\n", StringComparison.Ordinal);
        if (!text.StartsWith("---\n", StringComparison.Ordinal) || end <= 4 || string.IsNullOrWhiteSpace(text[(end + 5)..]))
            throw new InvalidDataException("SKILL.md 缺少有效的文件头或正文");
        var header = text[4..end].Split('\n');
        var description = header.FirstOrDefault(s => s.StartsWith("description: ", StringComparison.Ordinal));
        if (!header.Contains("name: aint-work") || description == null || description.Trim() == "description:")
            throw new InvalidDataException("没有找到有效的 aint-work 技能");
        return $"---\nname: {Name}\ndisable-model-invocation: true\n{description}\n" + text[(end + 1)..];
    }

    internal void Write(string directory)
    {
        Directory.CreateDirectory(Path.Combine(directory, "agents"));
        Directory.CreateDirectory(Path.Combine(directory, "references"));
        foreach (var (file, bytes) in files) File.WriteAllBytes(Path.Combine(directory, file), bytes);
        File.WriteAllText(Path.Combine(directory, Receipt), Digest);
    }

    internal static string? InstalledDigest(string directory)
    {
        // 除了核对内容，还要识别用户添加的文件。只列举已知的两级目录，不递归进入其他内容。
        var entries = new Dictionary<string, byte[]>();
        foreach (string folder in new[] { "", "references", "agents" })
        {
            string path = Path.Combine(directory, folder);
            if (!Directory.Exists(path)) return null;
            foreach (var entry in new DirectoryInfo(path).EnumerateFileSystemInfos())
            {
                if (entry.Attributes.HasFlag(FileAttributes.ReparsePoint)) return null;
                if (folder == "" && entry is DirectoryInfo && entry.Name is "references" or "agents") continue;
                if (folder == "" && entry.Name == Receipt && entry is FileInfo) continue;
                var file = folder == "" ? entry.Name : $"{folder}/{entry.Name}";
                if (entry is not FileInfo { Length: > 0 and <= MaxFile } info ||
                    file != Policy && !Documents.Contains(file)) return null;
                using var content = info.OpenRead();
                entries[file] = Read(content);
            }
        }
        return entries.Count == Documents.Length + 1 ? Fingerprint(entries) : null;
    }

    internal static bool IsManualCopy(string path)
    {
        var file = new FileInfo(Path.Combine(path, "SKILL.md"));
        if (!file.Exists || file.Attributes.HasFlag(FileAttributes.ReparsePoint) || file.Length > MaxFile) return false;
        using var stream = file.OpenRead();
        try
        {
            _ = ManualOnly(Utf8.GetString(Read(stream)).TrimStart('\uFEFF').ReplaceLineEndings("\n"));
            return true;
        }
        catch (Exception ex) when (ex is InvalidDataException or DecoderFallbackException) { return false; }
    }

    internal static bool RemoveUnchanged(string directory)
    {
        var digest = InstalledDigest(directory);
        if (digest == null || digest != File.ReadAllText(Path.Combine(directory, Receipt))) return false;
        // 核对后仍可能有其他进程写入文件。只移除已知文件和空目录，绝不递归清空用户目录。
        foreach (var file in Documents) File.Delete(Path.Combine(directory, file));
        File.Delete(Path.Combine(directory, Policy));
        File.Delete(Path.Combine(directory, Receipt));
        Directory.Delete(Path.Combine(directory, "references"));
        Directory.Delete(Path.Combine(directory, "agents"));
        Directory.Delete(directory);
        return true;
    }
}
