# 开发与调试

## 1. 环境

安装 Go、Node.js、pnpm 和 [Task](https://taskfile.dev)。Go 工具链要求见 [`go.mod`](../go.mod)，pnpm 版本见 [`web/package.json`](../web/package.json) 的 `packageManager`。Node.js 可使用 [CI 的配置](../.github/workflows/ci.yml)。Go 静态检查需要 `golangci-lint`，版本见 [`.golangci-lint-version`](../.golangci-lint-version)。

## 2. 日常开发

```bash
task setup
```

```bash
task dev
```

- 访问 <http://localhost:5173>（Vite，热更新）；后端在 7860 端口，`/api` 由 Vite 代理过去。
- 后端默认使用**假模型**（`--fake-llm demo`），不需要 API Key；数据在 `.devdata/`，删掉即可从头开始。
- 改了 Go 代码需要重启后端（`task dev:server`）；VS Code 用户可以直接用 `.vscode/launch.json` 里的配置断点调试。
- 只想看构建后的效果：`task build`，然后运行 `bin/aint --data .devdata --fake-llm demo`。

### 2.1 连接模型服务

```bash
task dev:server:real
```

- 在设置 → 模型中添加供应商（协议、Base URL、API Key），勾选或手动添加模型，向导最后会做一次连接测试（真实调用，会产生少量费用）。
  第一个添加的模型自动设为主笔。密钥只写入 `.devdata/secrets.json`，不进数据库、不发给浏览器。
- 中转站：Base URL 按站点文档填写（OpenAI 协议一般以 `/v1` 结尾）；有分组倍率时填在供应商的"价格倍率"里，模型单价照抄站点标价。
- DeepSeek 的 Responses 与 Anthropic 兼容接口均可能把工具调用写成正文 XML；回合运行时会隔离这类标签并请求原生调用，每回合最多纠正两次，仍失败时保留正文并提示。后续请求会清理历史中的伪调用示范；检查器的原始响应仍保留错误输出，应以之后请求的上下文判断是否继续回传。
- 轻量模型（可选）：模型列表中某个模型的"⋯" → 设为轻量模型；之后可以在设置 → 上下文中改用轻量模型独立整理（不复用主笔的缓存）。
- 模型预设随应用版本维护，模型设置中显示预设版本。“应用预设能力参数”填写窗口、输出上限与能力；“填入官方价格”单独填写价格。
  两项操作都先填入表单，保存后生效；更新应用不会覆盖已配置模型，中转站报价也不会随能力参数更新。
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
- `instance.json` 用于单实例检测；进程异常退出后残留的文件会在下次启动时被识别并覆盖。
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
| 回合失败"请求被模型服务拒绝" | 看 `<数据目录>/logs/llm-trace/raw/` 中该次请求的 `.resp.txt`：中转站常把上游故障也返回成 400；用 curl 重放 `.req.json` 可以判断是请求问题还是上游问题 |
| 拉取新代码后启动报迁移错误，或数据表缺列 | 核对启动日志中的迁移编号和数据目录。预览版数据由连续编号的 SQL 脚本升级，自动数据库备份位于数据目录的 `backup/`。迁移失败时修正日志指出的问题后重新启动 |
| 提交输入返回 409，或操作提示"正在整理上下文" | 同一存档同时只有一个写者：回合进行中不能再提交或改存档，整理期间输入排队（至多一个）。提交冲突会提示原因并重新同步会话；重新进入或换设备会恢复正在生成的正文与停止入口。默认 10 分钟回合时限会取消阻塞的模型流并保留已有正文 |

## 4. 测试

`task check` 运行静态检查、Go 测试和前端单元测试。Go 测试使用临时数据库，协议适配器回放本地 SSE 夹具。叙事标记的 Go 和 TypeScript 解析器共用 [`testdata/markup`](../testdata/markup) 下的测试向量。

首次运行浏览器测试，在 `web/` 执行 `pnpm exec playwright install chromium`，再从仓库根目录执行 `task test:e2e`。Playwright 使用独立数据目录与假模型。定位单个流程时，可在 `web/` 执行 `pnpm exec playwright test operations.spec.ts --project=desktop`。失败追踪保存在 `web/test-results/`。

## 5. 构建与发布

```bash
task build
```

- `task build` 构建本机桌面程序，不需要 Android NDK。Windows、macOS、Linux 的 amd64 / arm64 均关闭 CGO；七个平台共用 `modernc.org/sqlite`。
- Android/arm64 启用 CGO，以 Android API 24 为编译目标，域名由 Android 系统的 `getaddrinfo` 解析。Termux 使用独立的 Android 构建，不使用 Linux/arm64 包。
- `task build:android` 单独构建 Android，包含前端，产物为 `dist/aint-android-arm64`；`task build:cross` 构建全部七个目标。两者都需要先配置下方的 NDK。
- 版本号由 `git describe` 注入 `internal/buildinfo`。

Android 构建机通过 SDK Manager 安装 [CI 使用的 NDK](../.github/actions/android-ndk/action.yml)，将 `toolchains/llvm/prebuilt/<宿主>/bin` 加入 `PATH`。宿主目录按构建机选择 `linux-x86_64`、`darwin-x86_64` 或 `windows-x86_64`，可用 `aarch64-linux-android24-clang --version` 核对工具链。

### 5.1 发布包

`.goreleaser.yaml` 定义 Windows、macOS、Linux 的 amd64 / arm64，以及 Android/arm64 共七种产物。Android 包名为 `aint_<版本>_android_arm64.tar.gz`，面向 Termux。每份压缩包包含可执行文件、许可证、使用说明、创作指南、作品 Schema、aint-work 技能和两部示例 zip；`checksums.txt` 覆盖发布压缩包。

### 5.2 本地验证

使用[发布工作流](../.github/workflows/release.yml)指定的 GoReleaser。先运行 `task check` 和 `task build:web`，再运行 `goreleaser check` 与 `goreleaser release --snapshot --clean`。快照不会上传发布页，不需要模型密钥。构建产物位于 `dist/`，示例暂存于 `.release/`。Schema 变更后运行 `go run ./cmd/schema-gen`；测试会检查定义与已提交的文件一致。

验证七份包均有可执行文件、使用与创作说明、10 个 Schema、完整技能与两部示例 zip。在本机解压后使用临时数据目录启动，确认静态页面、`version` 和示例导入可用。

Android CI 检查可执行文件的 `GOOS=android`、`GOARCH=arm64`、`CGO_ENABLED=1` 以及对系统 `getaddrinfo` 的动态引用，并上传 `aint-android-arm64` 测试产物。

### 5.3 GitHub Actions

`release.yml` 在推送 `v*` 标签时运行检查并创建 **草稿发布**。维护者检查产物、补齐发布说明和预览阶段数据变更提示后，再手动发布草稿。手动运行 workflow 只生成 snapshot 并上传 Actions artifact，不创建 Release。

发布流程需要仓库自带 `GITHUB_TOKEN` 的 contents 写权限，不读取 `.local/`、个人模型密钥或运行时数据。

## 6. 分发与创作者工具调试

```bash
go run ./cmd/aint work init /path/to/new-story
go run ./cmd/aint work validate /path/to/new-story --json
go run ./cmd/aint work pack /path/to/new-story -o /path/to/story.zip
go run ./cmd/schema-gen
```

`init` 只接受新目录或空目录；`pack` 先校验，输出必须在作品目录之外且不覆盖已有包。浏览器「导入 → 开发目录」填写服务端所在电脑的路径；错误报告位于作品详情的校验页，校验失败保留之前可用内容。保存新目录中的文件、编辑器原子替换、恢复上次有效内容均受监听。

GitHub 导入只支持公开仓库，带斜杠的 ref 可自动消歧（最多五次尝试）；深层路径在高级选项明确填写 ref 和子目录。下载失败先用 curl 验证 API 与 codeload 的状态及 DNS；不要把令牌输出到日志或放进 URL。测试可使用临时公开仓库里的合成作品。默认下载预算为 120 秒 / 528 MiB，解压仍受原有 512 MiB / 5,000 文件限制。

密码排查只查看 `/api/v1/auth/status`，不打印 secrets.json。服务停止后可运行 `aint password set|clear --data <目录>`；设置通过隐藏输入读取，`--stdin` 只供自动化。密码错误 401，登录过频 429，跨站请求 403。密码修改会撤销全部会话；开放局域网而未设密码时显示警告。
