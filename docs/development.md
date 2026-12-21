# 开发与调试

## 1. 环境

公共部分使用 [Go](../go.mod)、Node.js 24、[pnpm](../web/package.json) 的 `packageManager` 指定版本和 [Task](https://taskfile.dev)。静态检查使用 [golangci-lint](../.golangci-lint-version)。在项目根目录运行 `task setup`，按需安装目标平台的工具。直接使用 pnpm 时先进入 `web/`。

| 要调试的部分 | 额外工具 |
| --- | --- |
| 核心、创作者命令或共享界面 | 仅跑 Go 测试无需安装其他工具。浏览器端到端测试首次先在 `web/` 运行 `pnpm exec playwright install chromium`。 |
| Windows 11 x64 | .NET 10 SDK 和 WebView2 Runtime。根目录的 [global.json](../global.json) 允许 [10.0 系列稳定 SDK](https://learn.microsoft.com/en-us/dotnet/core/tools/global-json)。 |
| Android | JDK 21、Android SDK Platform 37、Build Tools 36.0.0、NDK 30.0.16248370。使用仓库的 Gradle Wrapper，Android Studio 可打开 `platform/android/`。 |

设置 `ANDROID_HOME` 和 `JAVA_HOME`。Windows 的 Task 命令也会检查当前用户的默认 SDK 路径和 Android Studio 自带的 JBR。SDK 的包名以 [CI 安装脚本](../.github/actions/android-ndk/action.yml) 为准。连接设备调试时另装 `platform-tools`。首次构建需要联网下载各工具的依赖。

## 2. 日常开发

| 命令 | 用途 |
| --- | --- |
| `task dev:windows` | 构建并运行 Windows 窗口，以演示模型读写 `.devdata/`。 |
| `task dev:android` | 输出 `dist/aint-android-demo.apk`。用 `adb install -r dist/aint-android-demo.apk` 装到测试设备，在「AINT 演示」中体验脚本回合。 |
| `task build:android` | 输出 `dist/aint-android-debug.apk`。安装后是「AINT 调试」，连接自行配置的模型。演示、调试和正式版使用独立的包名与存储。 |
| `task dev` | 调试共用界面与兼容服务。浏览器访问 <http://localhost:5173>，Vite 代理到 7860，默认使用演示模型。 |
| `task build:cli` | 构建 `bin/aint-cli`，Windows 上带 `.exe` 后缀。用 `serve` 子命令单独运行浏览器服务。 |

`task dev` 修改界面可热更新，改动 Go 代码后需要重启服务。窗口和浏览器演示共用 `.devdata/`，在两者之间切换前先退出上一实例。如需并行调试，可用 `task dev:windows DATA=.devdata/window`。调试旧库前先复制整个已关闭的数据目录，勿向测试环境提供真实模型密钥和私人存档。

### 2.1 连接模型服务

```bash
task dev:server:real
```

- 在设置 → 模型中添加供应商（协议、Base URL、API Key），勾选或手动添加模型，向导最后会做一次连接测试（真实调用，会产生少量费用）。
  第一个添加的模型自动设为主笔。密钥只写入 `.devdata/secrets.json`，不进数据库、不发给浏览器。
- 第三方供应商：Base URL 按其文档填写（OpenAI 协议一般以 `/v1` 结尾）；有分组倍率时填在供应商的"价格倍率"里，模型单价照抄其标价。
- DeepSeek 的 Responses 与 Anthropic 兼容接口均可能把工具调用写成正文 XML；回合运行时会隔离这类标签并请求原生调用，每回合最多纠正两次，仍失败时保留正文并提示。后续请求会清理历史中的伪调用示范；检查器的原始响应仍保留错误输出，应以之后请求的上下文判断是否继续回传。
- 轻量模型（可选）：模型列表中某个模型的"⋯" → 设为轻量模型；之后可以在设置 → 上下文中改用轻量模型独立整理（不复用主笔的缓存）。
- 模型预设随应用版本维护，模型设置中显示预设版本。“应用预设能力参数”填写窗口、输出上限与能力；“填入官方价格”单独填写价格。
  两项操作都先填入表单，保存后生效；更新应用不会覆盖已配置模型，第三方供应商的报价也不会随能力参数更新。
- `--trace-llm` 除中立追踪外，还会把**协议原始请求与响应**写到 `<数据目录>/logs/llm-trace/raw/`（鉴权头脱敏），
  排查"适配器发出去的到底是什么"、制作回放夹具都用它。

## 3. 调试手册

### 3.1 日志

- 终端是人类可读的文本；`<数据目录>/logs/aint-YYYY-MM-DD.log` 是 JSON 行，便于 `grep` / `jq`。
- `--log-level debug` 打开调试日志（`task dev` 默认开启）。
- **关联 ID**：每个请求有 `request_id`（响应头 `X-Request-ID`、错误响应体里都有），每个回合的日志都带 `save_id` 与 `turn_id`：

  ```bash
  grep 01a159a8-cfad-770a .devdata/logs/aint-*.log
  ```

- 新代码写日志请用 `slog.InfoContext(ctx, …)`，并在入口处用 `logx.With(ctx, "key", value)` 放入关联字段。

### 3.2 模型为什么这样写？

| 手段 | 说明 |
| --- | --- |
| `task prompt -- <作品目录> [--opening ID] [--vision] [--helpers] [--json]` | 按所选开场打印系统提示词、初始上下文、生成指引、工具定义，以及每个片段的启用情况与原因；默认选择第一项 |
| `--trace-llm` | 每次模型调用的**完整中立请求 + 全部流事件（带毫秒时间戳）+ 错误**写成一个 JSON：`<数据目录>/logs/llm-trace/` |
| 节点 meta | 数据库 `nodes.meta`：模型、停止原因、调用次数、续写次数、耗时、错误、前缀哈希、提示词版本、`context_tokens`（这个节点之后的上下文规模）；整理节点另有 `compact_reason`、`summary_from` / `summary_to`、`keep_from_turn` |
| 用量与费用 | `GET /api/v1/usage?save_id=…`（也可用 `work_id`、`node_id` 组合，都省略为全局）：合计与按用途（narrate / continue / compact / probe 等）、按模型的小计；原始记录在 `usage_log`，每次模型调用一行，费用在写入时按当时的单价固化 |
| 检查器 | 阅读页用量环右侧的图标打开检查器，查看模型输出与明文推理、上下文、工具参数与结果、状态变化、VFS 前后快照、脱敏的原始 HTTP 请求头 / 请求体 / 响应头 / 响应体；重试、续写与整理均可见 |

前缀哈希（`meta.prefix_hash`）在相邻回合间变化，说明缓存被重建了——看 `task prompt` 的片段列表找原因。

**游玩调试操作**：「设置 → 开发者选项 → 游玩时自动开启调试记录」默认开启，每次进入存档时先开启记录，再开始生成开场。关闭此设置后，进入存档不改变该存档当前的记录状态。顶栏“调试”只切换当前存档的记录，开启时亮起；手动暂停保持至下一次进入存档。用量环右侧、分隔符左侧的“检查器”图标或回合菜单中的“检查器”打开记录页；关闭检查器不影响记录。面板内也可暂停 / 开始记录；已开始的调用会记录至结束。
列表按调用时间排列，可搜索回合、模型、用途；“跟随最新”自动选中新调用，手动选中历史记录时关闭跟随。
没有记录时也可以从顶栏打开检查器并开始记录。按 `Esc` 收起面板，查看面板时数字键不会选择故事选项。

记录只在本次后端进程中保留，不写入存档或数据库；全局最多 100 次调用、64 MiB，单次最多 8 MiB，达到上限时显示淘汰或截断提示。
VFS 快照固定在调用前和工具执行后，记忆内容不会随之后的写入、分支切换或删除而改变；文本按字符分页，图片可预览。
假模型没有 HTTP 报文，仍能检查上下文、工具、状态和文件。原始报文中密钥、令牌、Cookie、URL 中的鉴权字段脱敏；响应体保留已读取的原文。
错误响应只读取开头约 64 KiB，超过时在对应 HTTP 尝试中标明截断。
可读推理只展示供应商实际返回的明文或摘要，加密推理保留在原始报文中。完整文件追踪可另用 `--trace-llm`。

### 3.3 复现问题：假模型脚本

把出问题的模型输出写成脚本（格式见 `internal/llm/fake/script.go`），稳定重放：

```bash
go run ./cmd/aint serve --data .devdata --fake-llm testdata/fake/my-case.yaml
```

脚本可以模拟：任意正文与叙事标记、工具调用、截断（`stop: max_tokens`）、错误（`error: rate_limited`）、首字延迟；
`ooc:` 段是玩家场外发言时的回应，`compact:` 段是上下文整理时依次使用的回复（先写记忆、再给摘要；内置的 `demo` 脚本都有示例）。
`operations:` 按用途（如 `rewrite`、`choices`）列出响应序列，每个存档分别计数，耗尽后沿用最后一项。
响应设置 `wait_for_cancel: true` 时在正文输出后等待取消，不发工具与结束事件；可用于验证刷新后恢复与停止操作。
正文与工具参数中的字符串都可以写 `{{input}}`（换成玩家最近一次输入），方便每回合写入不同的记忆。

### 3.4 上下文整理与分支

- **很快触发整理**：新建存档时把预算调低（存档设置覆盖全局设置），例如
  `POST /api/v1/saves {"work_id": "aint.inverted-stars", "settings": {"context_budget": 16000, "keep_recent": 2000}}`，
  具体触发回合数取决于作品常驻内容与已生成正文；也可以点用量环里的"立即整理"或输入 `/compact`。全局默认值在设置 → 上下文。
- **整理做了什么**：日志 `交接摘要已生成`（原因、方式、摘要掉的回合区间、保留起点、记忆改动数量、整理前后的上下文规模、调用次数）。是否采用以 `compaction.done` 及其节点为准；
  整理节点的 `epoch_block` 是新阶段块（blob，文本），`messages` 是整理过程的全部消息（不进入之后的上下文）；`--trace-llm` 中用途为 `compact` 的调用。
- **之后的请求长什么样**：`--trace-llm` 中整理之后的第一个 `narrate` 请求，首条消息是新阶段块，后接保留的回合（推理与协议原生内容已去掉）。
- **状态与索引**：整理中的 `update_state` 结果只随整理成功提交；检查器可查看各次工具后的状态。新阶段的 `<memory_index path="/memory/index.md">` 包含整理后的完整索引，文件不存在时才使用自动目录。回合内整理拒绝修改当前回合已写入的路径及其上下级，其他修改与草稿结果合并。
- **整理方式**：设置 → 上下文。轻量模型在设置 → 模型的"⋯"菜单中设定；没有轻量模型时 separate 自动改用 inline。
- **分支**：`GET /api/v1/saves/{id}/tree` 看分叉点与各段；`GET /api/v1/saves/{id}/timeline` 的 `has_later` 表示 head 在较早的回合；
  修改正文、移动 head、编辑记忆或状态等操作完成后，存档事件流推送 `timeline.changed`。

### 3.5 前端

- 控制台执行 `localStorage.debugSSE = 1` 后刷新：打印每一条 SSE 事件。
- 失败的请求会在控制台打印 `method path → status code` 与 `request_id`。
- 阅读页的事件处理是纯函数 `reduceEvent`（`web/src/stores/reader.ts`），可以直接写单测复现。
- 渲染出错会进入路由错误页，显示错误信息与请求编号。

### 3.6 数据

- `aint.db` 是普通 SQLite（WAL），可以用任意 SQLite 工具只读打开查看；表结构见 `internal/store/migrations/`。
- 大于 64 KiB 的 blob 在 `blobs/ab/cd/<sha256>`，小的内联在 `blobs` 表。
- 结构迁移前会自动备份到 `backup/`；用旧程序打开新数据会拒绝启动（防止破坏数据）。
- 所有写入方式共用数据目录锁。浏览器模式另外用 `instance.json` 记录服务地址，异常退出后下次启动会识别残留文件。
- 导入作品是两段式的：解析后的文件暂存在 `tmp/imports/<任务 ID>/`（按内容哈希命名），确认、放弃或 30 分钟后删除，启动时整个清空。
  想知道一个 zip 包为什么导入失败，用 `aint work validate <zip 包>`：与导入走同一条流水线（作品根定位、忽略规则、安全限制、校验）。

### 3.7 常见问题

| 现象 | 原因与处理 |
| --- | --- |
| `go run` 启动提示"检测到通过 go run 启动" | 数据目录默认在可执行文件旁，`go run` 的可执行文件在临时目录：加 `--data ./.devdata` |
| 打开 7860 端口看到"前端未构建" | 二进制里没有嵌入前端：开发时访问 5173；发布前先 `task build:web` |
| 请求返回 403"请通过 IP 地址或 localhost 访问" | Host 校验（防 DNS 重绑定）：用 `127.0.0.1` 或 `localhost` 访问 |
| 请求返回 403"跨站请求已被拒绝" | 有副作用的请求 Origin 与 Host 不一致；Vite 代理需保持 `changeOrigin: false` |
| 从仓库根执行 `pnpm -C web …` 报"configured to use yarn" | 上层目录的 `package.json` 声明了别的包管理器：进入 `web/` 再执行，或用 `task` |
| 连接测试"模型列表"一项显示跳过 | 不少兼容接口不提供模型列表，不影响使用；手动填写模型 ID 即可 |
| 回合失败"请求被模型服务拒绝" | 看 `<数据目录>/logs/llm-trace/raw/` 中该次请求的 `.resp.txt`：第三方供应商常把上游故障也返回成 400；用 curl 重放 `.req.json` 可以判断是请求问题还是上游问题 |
| 拉取新代码后启动报迁移错误，或数据表缺列 | 核对启动日志中的迁移编号和数据目录。预览版数据由连续编号的 SQL 脚本升级，自动数据库备份位于数据目录的 `backup/`。迁移失败时修正日志指出的问题后重新启动 |
| 提交输入返回 409，或操作提示"正在整理上下文" | 同一存档同时只有一个写者：回合进行中不能再提交或改存档，整理期间输入排队（至多一个）。提交冲突会提示原因并重新同步会话；重新进入或换设备会恢复正在生成的正文与停止入口。默认 10 分钟回合时限会取消阻塞的模型流并保留已有正文 |

## 4. 测试

- `task check` 检查 Go 模块、静态分析、Go 测试、界面类型、格式和单元测试。Go 测试使用临时数据库，模型适配器回放本地 SSE 夹具。Go 与 TypeScript 解析器共用 [叙事标记向量](../testdata/markup)。
- `task check:windows` 将编译警告视为错误，并检查 C# 格式。在 Windows 上还会运行[创作技能安装测试](../platform/windows-tests/SkillInstallerTests.cs)，使用临时主目录和模拟下载，无需安装或启动任何编程助手。
- `task check:android` 构建双架构调试包并检查调试和正式两个变体的 Android Lint。
- `task test:e2e` 串行验证窄屏、桌面和手机交互。定位单个流程时可在 `web/` 运行 `pnpm test:e2e studio.spec.ts --project=mobile`。包装脚本等待服务退出后清理独立的临时目录，失败追踪保存在 `web/test-results/`。排版、系统文件选择器、窗口交互与输入法使用[本机验收清单](native.md#升级与验收)人工检查。
- 变更事件、取消、互斥或数据迁移时，在有 C 编译工具链的环境运行 `go test -race -timeout=300s ./internal/native ./internal/hostpipe ./internal/app ./internal/transfer ./internal/work ./internal/runtime`。用 `go test -run '^$' -bench '^BenchmarkShelf' -benchmem ./internal/work` 分别观察重复查询和每次清空封面索引时的开销。

## 5. 构建与发布

### 5.1 本机构建

`task build` 在 Windows 调用 `task build:windows`，在其他平台调用 `task build:cli`。两个原生宿主均从 Go 二进制读取嵌入资源，不依赖开发服务器。单独执行 `package:` 开头的任务前要先运行 `task build:web`。`VERSION` 默认为 Git 描述，`VERSION_CODE` 是 Android 安装器使用的整数，发布新包时必须递增。以下版本仅作本地构建示例。

```sh
task build:web
task package:windows VERSION=v0.5.0-alpha.6
task package:android VERSION=v0.5.0-alpha.6 VERSION_CODE=6
```

Windows 文件在 `bin/windows/`。Windows ZIP 和命令行 tar.gz 都只有一个顶层 `AINT/` 目录。Windows 包仅从显式文件清单构建，不包含运行时目录。APK 暂存为 `dist/aint-android-unsigned.apk`，签名后才能安装。`task clean` 保留发布包以及开发数据。改动作品格式后运行 `go run ./cmd/schema-gen` 并检查示例、文档和 Schema 的差异。

**发布更新**　保持 `aint-windows-x64.zip`、`aint-android.apk` 和 `checksums.txt` 这三个文件名稳定。两端使用与发布标签相同的版本，APK 还要延续原签名并递增安装版本号。正式公开前检查清单、应用文件和标签来自同一构建。客户端会跳过草稿、同版本重打包和低版本。改变安装包布局前，请先让上一版更新器识别新布局，参见[更新协议](native.md#应用更新)。

### 5.2 Android 签名与换机

**首次选择的签名决定同包名应用以后能否覆盖安装。** 已有发布密钥时复用原密钥，先核对证书指纹。请勿提交密钥文件、密码或编码后的副本。

- 已有密钥可在构建环境提供 `AINT_KEYSTORE`、`AINT_STORE_PASS`。别名默认 `aint`，密钥密码默认同密钥库。可分别用 `AINT_KEY_ALIAS`、`AINT_KEY_PASS` 覆盖。`task release:android VERSION_CODE=5` 重新构建并签名。若已经生成待签名的包，运行 `task sign:android` 即可。
- Windows 本地可使用 PowerShell 7.2 以上版本。只有从未创建过本地密钥时才执行 `pwsh -File scripts/sign-local.ps1 -CreateKey`。每次签名用 `pwsh -File scripts/sign-local.ps1`，产物为 `dist/aint-android.apk`。脚本会校验 APK 的 16 KB 对齐和签名，并显示证书指纹。
- `.exclude/native/signing/` 内的 PKCS#12 以及 DPAPI 密码文件依赖当前 Windows 用户环境。在更换电脑、重装或清理仓库前执行 `pwsh -File scripts/sign-local.ps1 -Backup 'D:\离线保管\aint.p12'`，改用自己的安全路径。目录需已存在，目标文件须为新文件。在控制台为离线副本设置独立密码，妥善保管。换机后按第一项使用离线副本并核对签名。

### 5.3 本地快照与自动构建

仓库使用 [GoReleaser 配置](../.goreleaser.yaml) 生成 Linux 和 macOS 的 amd64、arm64 命令行包。模拟完整发布时，先构建界面，确保 `.release/apps/` 只放本次的 Windows zip 和**已签名** APK，再运行 `goreleaser check` 与 `goreleaser release --snapshot --clean`。快照不上传。只清理 `dist/release/`，该目录的 `checksums.txt` 应覆盖四个命令行包及两个应用包。把六份文件放到同一目录后核对校验值。Windows 构建尚未配置 Authenticode 签名。

[CI](../.github/workflows/ci.yml) 和[发布工作流](../.github/workflows/release.yml) 复用[应用构建](../.github/workflows/apps.yml)。手动运行发布工作流可以演练打包和校验，Android 使用调试包名，不签正式包、不建草稿。

1. 在 `docs/releases/<标签>.md` 写从上一次公开发布以来的用户可见变化。第一行写 `# AINT <标签> · 本次主题`，空一行后写正文。合入 `main`，等该提交的 CI 通过后再推送对应的 `v*` 标签。
2. 标签构建会检查提交属于 `main`、说明与标签一致，再从同一提交构建两端。Android 安装版本号为 `10000 + GITHUB_RUN_NUMBER`，更换工作流或构建机时要确认它高于已分发的版本。仅标签构建的独立签名任务使用仓库机密 `ANDROID_KEYSTORE_BASE64` 和 `ANDROID_STORE_PASS`，可选 `ANDROID_KEY_ALIAS` 和 `ANDROID_KEY_PASS`。必须沿用原签名，缺少密钥或证书指纹不符都会中止发布。
3. GoReleaser 只打包和计算校验值。流水线核对六份分发包及 `checksums.txt`，将同一组文件上传到 `release-artifacts` 和 GitHub 发布草稿。带预发布后缀的标签自动标记为预发布。仅创建草稿的任务需要 `contents: write`。
4. 从草稿下载文件，按[升级与验收](native.md#升级与验收)核对内容、安装和旧版升级，确认发布说明、预发布标记与附件都正确后再公开。

## 6. 分发与创作者工具调试

```bash
go run ./cmd/aint work init /path/to/new-story
go run ./cmd/aint work validate /path/to/new-story --json
go run ./cmd/aint work pack /path/to/new-story -o /path/to/story.zip
go run ./cmd/schema-gen
```

`init` 只接受新目录或空目录；`pack` 先校验，输出必须在作品目录之外且不覆盖已有包。Windows 在导入时选择开发目录，浏览器兼容模式填写服务端所在电脑的路径。错误报告位于作品详情的校验页，校验失败保留之前可用内容。保存新目录中的文件、编辑器原子替换、恢复上次有效内容均受监听。

GitHub 导入只支持公开仓库，带斜杠的 ref 可自动消歧（最多五次尝试）；深层路径在高级选项明确填写 ref 和子目录。下载失败先用 curl 验证 API 与 codeload 的状态及 DNS；不要把令牌输出到日志或放进 URL。测试可使用临时公开仓库里的合成作品。默认下载预算为 120 秒 / 528 MiB，解压仍受原有 512 MiB / 5,000 文件限制。

浏览器密码排查只查看 `/api/v1/auth/status`，请勿打印 `secrets.json`。本机页面无需密码。应用开启的 Web 服务和独立进程 `serve` 都会校验浏览器会话。密码错误返回 401，登录过频返回 429，跨站请求返回 403。修改密码后会撤销全部浏览器会话。也可以在停止服务后运行 `aint password set|clear --data <目录>`，其中 `set` 使用隐藏输入，`--stdin` 只供自动化。

桌面端修改图标后，在 `web` 目录安装 Playwright Chromium 并执行 `pnpm icon:windows`。字体和窗口的手动验收应覆盖 100% 与分数缩放跨屏、移除外接屏、切换浅深主题、标题栏导航、文件树拖动、立即重开。Android 开启共享后请实测通知栏停止、拒绝权限、切到后台和强制停止。详见[本机应用](native.md)。
