using System.IO.Compression;
using System.Security.Cryptography;
using Xunit;

namespace Aint.Windows.Tests;

public sealed class PortableUpdateTests : IDisposable
{
    private readonly DirectoryInfo root = Directory.CreateTempSubdirectory("升级 副本-");
    private string Data => Path.Join(root.FullName, "aint-data");
    private string FileAt(string name) => Path.Join(root.FullName, name);

    public PortableUpdateTests()
    {
        Directory.CreateDirectory(Data);
        File.WriteAllText(FileAt("aint.exe"), "旧窗口");
        File.WriteAllText(FileAt("aint-cli.exe"), "旧核心");
        File.WriteAllText(FileAt("aint-data/aint.db"), "保留");
        File.WriteAllText(FileAt("笔记.md"), "玩家的笔记");
    }

    public void Dispose() => root.Delete(true);

    private UpdatePackage Package(params string[] extra)
    {
        var file = FileAt("download.zip");
        using (var zip = new ZipArchive(File.Create(file), ZipArchiveMode.Create))
        {
            string[] files = ["AINT/aint.exe", "AINT/aint-cli.exe", "AINT/skills/aint-work/SKILL.md", .. extra];
            foreach (var name in files)
            {
                using var writer = new StreamWriter(zip.CreateEntry(name).Open());
                writer.Write("新版");
            }
        }
        return new UpdatePackage(file, "v0.5.0-alpha.10", Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(file))));
    }

    [Fact]
    public void FailedRestartRestoresAllOriginalsAndRemovesOnlyNewFiles()
    {
        using var stage = PortableUpdate.Prepare(Package(), root.FullName, Data);
        bool reachedRestart = false;
        Assert.Throws<IOException>(() => stage.Apply(() =>
        {
            reachedRestart = File.ReadAllText(FileAt("aint.exe")) == "新版"
                && File.ReadAllText(FileAt("aint-cli.exe")) == "新版"
                && File.ReadAllText(FileAt("skills/aint-work/SKILL.md")) == "新版";
            throw new IOException("模拟启动失败");
        }));
        Assert.True(reachedRestart);
        Assert.False(File.Exists(FileAt("skills/aint-work/SKILL.md")));
        Assert.Equal("旧核心", File.ReadAllText(FileAt("aint-cli.exe")));
        Assert.Equal("旧窗口", File.ReadAllText(FileAt("aint.exe")));
        Assert.Equal("保留", File.ReadAllText(FileAt("aint-data/aint.db")));
        Assert.Equal("玩家的笔记", File.ReadAllText(FileAt("笔记.md")));
    }

    [Fact]
    public void LockedFileAfterCoreReplacementRollsBackWithoutRestart()
    {
        File.WriteAllText(FileAt("LICENSE"), "原文");
        using var stage = PortableUpdate.Prepare(Package("AINT/LICENSE"), root.FullName, Data);
        using var held = File.Open(FileAt("LICENSE"), FileMode.Open, FileAccess.Read, FileShare.None);
        bool restarted = false;
        Assert.Throws<IOException>(() => stage.Apply(() => restarted = true));
        Assert.False(restarted);
        Assert.Equal("旧核心", File.ReadAllText(FileAt("aint-cli.exe")));
        Assert.False(File.Exists(FileAt("skills/aint-work/SKILL.md")));
    }

    [Theory]
    [InlineData("AINT/aint-data/aint.db")]
    [InlineData("AINT/examples/../../outside.zip")]
    [InlineData("AINT/aint.exe")]
    [InlineData("AINT/skills/aint-work/postinstall.exe")]
    [InlineData("aint.exe")]
    public void RejectsInvalidPackageBeforeReplacingAnything(string extra)
    {
        var package = Package(extra);
        Assert.Throws<InvalidDataException>(() => PortableUpdate.Prepare(package, root.FullName, Data));
        Assert.Equal("旧核心", File.ReadAllText(FileAt("aint-cli.exe")));
        Assert.Equal("保留", File.ReadAllText(FileAt("aint-data/aint.db")));
    }
}
