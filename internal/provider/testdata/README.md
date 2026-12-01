# 模型协议回放

`replay.json` 列出 SSE 夹具的预期停止原因与用量。响应正文位于 `internal/llm/{anthropic,openai,gemini}/testdata/`。

`TestCrossProtocolHistory` 用三种协议的响应覆盖九种协议组合的请求构建；同协议核对原生块，跨协议核对中立工具与结果。

手工 SSE 在各协议测试中明确标注，用来稳定触发拒答、暂停、坏参数、缺少 ID、流中错误、超限与断流等场景。运行器的 `TestProtocolContinuation` 经过三协议 HTTP 流验证自动续写与显示去重，`TestAnthropicPauseNative` 验证无正文的原生响应续发。测试不发起外网请求。
