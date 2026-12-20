using System.Buffers.Binary;
using System.Collections.Concurrent;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Threading.Channels;

namespace Aint;

// 与 internal/hostpipe/pipe.go 配对。页内 JSON 一律放在负载里，不能指定宿主选择的文件路径。
internal record Header(string Kind, int Id = 0, int Page = 0, string Value = "",
                       string Action = "", string File = "", int Status = 0, string Error = "");
internal record Frame(Header Header, byte[] Data);

internal sealed class CoreClient : IAsyncDisposable
{
    private const int MaxHeader = 256 << 10, MaxPayload = 256 << 20;
    private static readonly JsonSerializerOptions Json = new(JsonSerializerDefaults.Web)
    {
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingDefault
    };
    private readonly Process process;
    private readonly Channel<Frame> output = Channel.CreateBounded<Frame>(256);
    private readonly ConcurrentDictionary<int, TaskCompletionSource<Frame>> requests = new();
    private readonly TaskCompletionSource ready = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private readonly Task writer, reader;
    private readonly Task<string> errors;
    private int sequence;
    private Exception? failure;
    private volatile bool closing;
    public Task Ready => ready.Task;
    public event Action<int, string>? Message;
    public event Action<string>? Disconnected;

    public CoreClient(IEnumerable<string> args)
    {
        var start = new ProcessStartInfo(Path.Combine(AppContext.BaseDirectory, "aint-cli.exe"))
        {
            CreateNoWindow = true,
            UseShellExecute = false,
            RedirectStandardInput = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            StandardErrorEncoding = Encoding.UTF8
        };
        start.ArgumentList.Add("__desktop");
        foreach (var arg in args) start.ArgumentList.Add(arg);
        process = Process.Start(start) ?? throw new IOException("无法启动 AINT 核心");
        // 匿名管道在 Windows 上可能同步阻塞。读写各自在后台排队，窗口线程不等待磁盘或模型。
        errors = Task.Run(DrainErrorsAsync);
        writer = Task.Run(WriteAsync);
        reader = Task.Run(ReadAsync);
    }

    private async Task<string> DrainErrorsAsync()
    {
        // 只保留退出原因。长时间运行时不能在窗口进程里累积整份日志。
        const int limit = 4096;
        var tail = new StringBuilder(limit);
        var buffer = new char[1024];
        try
        {
            int count;
            while ((count = await process.StandardError.ReadAsync(buffer)) != 0)
            {
                tail.Append(buffer, 0, count);
                if (tail.Length > limit) tail.Remove(0, tail.Length - limit);
            }
        }
        catch (IOException) { }
        return tail.ToString().Trim();
    }

    public void Post(Header header, byte[]? data = null)
    {
        if (closing) return;
        if (!output.Writer.TryWrite(new(header, data ?? [])))
            Fail(new IOException("AINT 核心没有响应，请重新启动应用"));
    }

    public async Task<Frame> RequestAsync(Header header)
    {
        var id = Interlocked.Increment(ref sequence);
        var response = new TaskCompletionSource<Frame>(TaskCreationOptions.RunContinuationsAsynchronously);
        requests[id] = response;
        try
        {
            if (Volatile.Read(ref failure) is Exception error) throw error;
            ObjectDisposedException.ThrowIf(closing, this);
            Post(header with { Id = id });
            var frame = await response.Task.ConfigureAwait(false);
            if (!string.IsNullOrEmpty(frame.Header.Error)) throw new IOException(frame.Header.Error);
            return frame;
        }
        finally { requests.TryRemove(id, out _); }
    }

    private void Fail(Exception error)
    {
        if (Interlocked.CompareExchange(ref failure, error, null) is not null) return;
        output.Writer.TryComplete();
        foreach (var request in requests.Values) request.TrySetException(error);
        if (!ready.TrySetException(error) && !closing) Disconnected?.Invoke(error.Message);
    }

    private async Task WriteAsync()
    {
        using var stream = process.StandardInput.BaseStream;
        var sizes = new byte[8];
        try
        {
            await foreach (var (header, data) in output.Reader.ReadAllAsync())
            {
                var meta = JsonSerializer.SerializeToUtf8Bytes(header, Json);
                if (meta.Length > MaxHeader || data.Length > MaxPayload) throw new IOException("请求过大");
                BinaryPrimitives.WriteInt32LittleEndian(sizes, meta.Length);
                BinaryPrimitives.WriteInt32LittleEndian(sizes.AsSpan(4), data.Length);
                await stream.WriteAsync(sizes);
                await stream.WriteAsync(meta);
                if (data.Length != 0) await stream.WriteAsync(data);
            }
        }
        catch (Exception ex) { Fail(ex); }
    }

    private async Task ReadAsync()
    {
        var stream = process.StandardOutput.BaseStream;
        var sizes = new byte[8];
        try
        {
            while (true)
            {
                await stream.ReadExactlyAsync(sizes);
                int head = BinaryPrimitives.ReadInt32LittleEndian(sizes);
                int size = BinaryPrimitives.ReadInt32LittleEndian(sizes.AsSpan(4));
                if (head is <= 0 or > MaxHeader || size is < 0 or > MaxPayload)
                    throw new InvalidDataException("AINT 核心的消息长度无效");
                var meta = new byte[head];
                await stream.ReadExactlyAsync(meta);
                var header = JsonSerializer.Deserialize<Header>(meta, Json)
                    ?? throw new InvalidDataException("无法识别 AINT 核心消息");
                var data = new byte[size];
                if (size > 0) await stream.ReadExactlyAsync(data);
                switch (header.Kind)
                {
                    case "ready" when header.Value == "5": ready.TrySetResult(); break;
                    case "message": Message?.Invoke(header.Page, Encoding.UTF8.GetString(data)); break;
                    case "resource" or "document" or "web" or "update":
                        if (requests.TryGetValue(header.Id, out var request)) request.TrySetResult(new(header, data));
                        break;
                    default: throw new InvalidDataException("请使用同一版本的 AINT 和 aint-cli.exe");
                }
            }
        }
        catch (EndOfStreamException)
        {
            var reason = await errors;
            Fail(new IOException(string.IsNullOrEmpty(reason) ? "AINT 核心已停止运行" : reason));
        }
        catch (Exception ex) { Fail(ex); }
    }

    public async ValueTask DisposeAsync()
    {
        closing = true;
        output.Writer.TryComplete();
        // 先关闭输入，让 Go 中断生成、收拢事务和退出模板进程。
        try { await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(15)); }
        catch (TimeoutException) { if (!process.HasExited) process.Kill(entireProcessTree: true); }
        await Task.WhenAll(writer, reader);
        process.Dispose();
    }
}
