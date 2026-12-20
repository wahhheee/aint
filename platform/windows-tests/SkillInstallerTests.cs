using Aint.Skills;
using System.IO.Compression;
using System.Net;
using Xunit;

namespace Aint.Windows.Tests;

public sealed class SkillInstallerTests : IDisposable
{
    private readonly DirectoryInfo root = Directory.CreateTempSubdirectory("aint-skill-");
    private readonly Dictionary<string, string> variables = [];
    private readonly GitHub github = new();
    private readonly HttpClient http;
    private readonly SkillInstaller installer;
    private readonly string home, bundle;

    public SkillInstallerTests()
    {
        home = Path.Combine(root.FullName, "测试 用户");
        bundle = Path.Combine(root.FullName, "便携版", "skills", "aint-work");
        var shipped = Path.Combine(AppContext.BaseDirectory, "skills", "aint-work");
        foreach (var file in Directory.GetFiles(shipped, "*", SearchOption.AllDirectories))
        {
            var copy = Path.Combine(bundle, Path.GetRelativePath(shipped, file));
            Directory.CreateDirectory(Path.GetDirectoryName(copy)!);
            File.Copy(file, copy);
        }
        http = new HttpClient(github);
        installer = new SkillInstaller(home, bundle, variables.GetValueOrDefault, http);
    }

    public void Dispose()
    {
        http.Dispose();
        root.Delete(true);
    }

    private SkillTarget Target(string id) => installer.Status().Targets.Single(t => t.Id == id);

    [Fact]
    public async Task LocalLifecycleKeepsOtherSkillsAndDetectsPackageUpdates()
    {
        var targets = new Dictionary<string, string>
        {
            ["claude"] = ".claude",
            ["codex"] = ".codex",
            ["opencode"] = ".config/opencode",
            ["pi"] = ".pi/agent",
            ["deepseek"] = ".dsh",
            ["global"] = ".agents"
        };
        var status = installer.Status();
        Assert.True(status.Bundled);
        Assert.False(Directory.Exists(home));
        Assert.Equal(targets.Count, status.Targets.Length);
        foreach (var item in status.Targets)
        {
            var skill = Path.GetFullPath(Path.Combine(home, targets[item.Id], "skills", "aint-work"));
            Assert.Equal(skill, item.Path);
            await installer.ChangeAsync(new(item.Id, "install", false, "absent"));
            Assert.Equal("installed", Target(item.Id).State);
            foreach (var file in Directory.GetFiles(bundle, "*", SearchOption.AllDirectories))
                Assert.Equal(File.ReadAllBytes(file), File.ReadAllBytes(Path.Combine(skill, Path.GetRelativePath(bundle, file))));
        }
        var before = Target("codex");
        Assert.False(before.Different);
        var other = Path.Combine(Directory.GetParent(before.Path)!.FullName, "another-skill");
        Directory.CreateDirectory(other);
        File.WriteAllText(Path.Combine(other, "SKILL.md"), "保留");
        File.AppendAllText(Path.Combine(bundle, "references", "format.md"), "\n新格式");
        Assert.True(Target("codex").Different);
        var refreshed = await installer.ChangeAsync(new("codex", "refresh", false, "installed"));
        Assert.Null(refreshed.Backup);
        Assert.False(Target("codex").Different);
        Assert.EndsWith("新格式", File.ReadAllText(Path.Combine(before.Path, "references", "format.md")));
        await installer.ChangeAsync(new("codex", "uninstall", false, "installed"));
        Assert.Equal("absent", Target("codex").State);
        Assert.Equal("installed", Target("global").State);
        Assert.Equal("保留", File.ReadAllText(Path.Combine(other, "SKILL.md")));
        Assert.Equal(0, github.Count);
    }

    [Fact]
    public async Task FallbackUsesOneSnapshotAndReinstatesManualOnlyPolicies()
    {
        File.Delete(Path.Combine(bundle, "references", "format.md"));
        Assert.False(installer.Status().Bundled);
        Assert.Equal(0, github.Count);
        github.Response = () => Snapshot();
        var result = await installer.ChangeAsync(new("pi", "install", false, "absent"));
        var path = Target("pi").Path;
        Assert.Equal("github", result.Source);
        Assert.Equal(1, github.Count);
        var text = File.ReadAllText(Path.Combine(path, "SKILL.md"));
        Assert.Contains("\ndisable-model-invocation: true\n", text);
        Assert.DoesNotContain("invocation: false", text);
        Assert.Contains("allow_implicit_invocation: false", File.ReadAllText(Path.Combine(path, "agents", "openai.yaml")));
        Assert.DoesNotContain("hooks:", text);
        Assert.False(File.Exists(Path.Combine(path, "run.exe")));
        Assert.False(File.Exists(Path.Combine(path, "..", "extra.md")));

        github.Response = () => Snapshot(incomplete: true);
        await Assert.ThrowsAsync<InvalidDataException>(() => installer.ChangeAsync(new("pi", "refresh", false, "installed")));
        github.Response = () => new HttpResponseMessage(HttpStatusCode.ServiceUnavailable);
        await Assert.ThrowsAsync<IOException>(() => installer.ChangeAsync(new("pi", "refresh", true, "installed")));
        Assert.Equal(text, File.ReadAllText(Path.Combine(path, "SKILL.md")));
        Assert.Equal("installed", Target("pi").State);
        await installer.ChangeAsync(new("pi", "uninstall", false, "installed"));
        Assert.Equal(3, github.Count);
    }

    [Fact]
    public async Task PreservesManualCopiesAndEditsDuringDownloadOutsideDiscovery()
    {
        variables["CLAUDE_CONFIG_DIR"] = Path.Combine(home, "Claude 自定义");
        var target = Target("claude");
        Assert.StartsWith(variables["CLAUDE_CONFIG_DIR"], target.Path);
        Directory.CreateDirectory(target.Path);
        var document = Path.Combine(target.Path, "SKILL.md");
        File.Copy(Path.Combine(bundle, "SKILL.md"), document);
        Assert.Equal("manual", Target("claude").State);
        var adopted = await installer.ChangeAsync(new("claude", "refresh", false, "manual"));
        Assert.Equal(variables["CLAUDE_CONFIG_DIR"], Directory.GetParent(adopted.Backup!)!.FullName);
        Assert.True(File.Exists(Path.Combine(adopted.Backup!, "SKILL.md")));

        github.Response = () =>
        {
            File.AppendAllText(document, "\n用户改动");
            return Snapshot();
        };
        await Assert.ThrowsAsync<IOException>(() => installer.ChangeAsync(new("claude", "refresh", true, "installed")));
        Assert.EndsWith("用户改动", File.ReadAllText(document));
        File.WriteAllText(Path.Combine(target.Path, "笔记.txt"), "私有笔记");
        Assert.Equal("modified", Target("claude").State);
        var removed = await installer.ChangeAsync(new("claude", "uninstall", false, "modified"));
        Assert.Equal("absent", Target("claude").State);
        Assert.Equal("私有笔记", File.ReadAllText(Path.Combine(removed.Backup!, "笔记.txt")));
        Assert.EndsWith("用户改动", File.ReadAllText(Path.Combine(removed.Backup!, "SKILL.md")));
    }

    [Fact]
    public async Task RejectsArbitraryPathsAndUnrelatedDirectories()
    {
        await Assert.ThrowsAsync<ArgumentException>(() => installer.ChangeAsync(new("../other", "install", false, "absent")));
        variables["PI_CODING_AGENT_DIR"] = "../other";
        Assert.Equal("blocked", Target("pi").State);
        variables["CODEX_HOME"] = Path.Combine(root.FullName, "便携版");
        Assert.Equal("blocked", Target("codex").State);
        variables["XDG_CONFIG_HOME"] = "relative";
        variables["OPENCODE_CONFIG_DIR"] = Path.Combine(home, "custom-opencode");
        Assert.Equal(Path.Combine(variables["OPENCODE_CONFIG_DIR"], "skills", "aint-work"), Target("opencode").Path);
        var target = Target("deepseek");
        Directory.CreateDirectory(target.Path);
        var file = Path.Combine(target.Path, "SKILL.md");
        File.WriteAllText(file, "---\nname: someone-else\ndescription: hello\n---\n私人文件");
        Assert.Equal("blocked", Target("deepseek").State);
        await Assert.ThrowsAsync<IOException>(() => installer.ChangeAsync(new("deepseek", "uninstall", false, "installed")));
        Assert.EndsWith("私人文件", File.ReadAllText(file));
    }

    private static HttpResponseMessage Snapshot(bool incomplete = false)
    {
        using var bytes = new MemoryStream();
        using (var zip = new ZipArchive(bytes, ZipArchiveMode.Create, true))
        {
            void Add(string path, string text)
            {
                using var file = new StreamWriter(zip.CreateEntry("aint-main/skills/aint-work/" + path).Open());
                file.Write(text);
            }
            Add("SKILL.md", "---\nname: aint-work\ndisable-model-invocation: false\ndescription: 旧技能\nhooks: {}\n---\n内容");
            Add("references/design.md", "设计");
            Add("references/format.md", "格式");
            if (!incomplete) Add("references/writing.md", "写作");
            Add("agents/openai.yaml", "policy:\n  allow_implicit_invocation: true");
            Add("run.exe", "忽略");
            Add("../extra.md", "忽略");
        }
        return new HttpResponseMessage(HttpStatusCode.OK) { Content = new ByteArrayContent(bytes.ToArray()) };
    }

    private sealed class GitHub : HttpMessageHandler
    {
        public int Count { get; private set; }
        public Func<HttpResponseMessage> Response { get; set; } = () => throw new InvalidOperationException("不应联网");

        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken token)
        {
            Assert.Equal(SkillPackage.Archive, request.RequestUri?.AbsoluteUri);
            Count++;
            return Task.FromResult(Response());
        }
    }
}
