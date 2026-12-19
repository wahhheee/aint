# Windows 与 Android 应用

AINT 的主要入口是 Windows 窗口和 Android Activity。二者都能离线启动。作品、回合、模板、模型调用和数据库由本机 Go 核心处理。书架、阅读、创作和设置使用随包分发的 React 界面，分别由 WebView2 和系统 WebView 绘制。桌面窗口、系统返回、权限、文档选择、进程管理和启动恢复由所在平台实现。

## 按功能找代码

| 变更 | 入口 | 首先验证 |
| --- | --- | --- |
| 标题栏、窗口、单实例 | [App.xaml.cs](../platform/windows/App.xaml.cs)、[MainWindow.xaml](../platform/windows/MainWindow.xaml)、[Caption.cs](../platform/windows/Caption.cs) | 恢复屏幕位置、分屏、缩放、Alt+F4、不同数据目录 |
| 系统栏、返回键与生命周期 | [MainActivity.kt](../platform/android/src/main/kotlin/io/github/wahhheee/aint/MainActivity.kt)、[LocalView.kt](../platform/android/src/main/kotlin/io/github/wahhheee/aint/LocalView.kt) | 键盘、对话框、后台中断、被回收后重启 |
| 页面和布局 | [路由](../web/src/app/router.tsx)、[导航](../web/src/platform/navigation.ts)、[界面功能](../web/src/features) | 浏览器根路径、本机 `/app`、前进后退、窄屏 |
| 业务操作、事件和错误 | [Go 路由](../internal/server/routes.go)、[客户端](../web/src/api) | 同一套处理器经过本机通道和 HTTP 都能使用 |
| 文件选择和新宿主能力 | [页面消息](../web/src/platform/bridge.ts)、[Windows 选择器](../platform/windows/Documents.cs)、[Android 选择器](../platform/android/src/main/kotlin/io/github/wahhheee/aint/Documents.kt) | 取消、未授权、无空间、文档提供方中断、恢复后旧回调 |
| 存档迁移与离线工具 | [本机文档](../internal/app/documents.go)、[数据包](../internal/transfer)、[命令行](../internal/cli) | 全新库、旧库、跨驱动往返、损坏包回滚 |
| 编译和签名 | [Taskfile](../Taskfile.yml)、[应用工作流](../.github/workflows/apps.yml)、[构建说明](development.md#5-构建与发布) | 安装产物，检查包名、版本、证书和包内架构 |

## 宿主与核心的边界

```text
Windows 11                                 Android
WPF 窗口 + WebView2                        Activity + 系统 WebView
CoreClient.cs / Documents.cs               Engine.kt / Documents.kt
     ↕ 匿名管道                                 ↕ 匿名管道
aint-cli.exe                               libaint.so（独立 PIE 可执行文件）
     └────────────── internal/hostpipe ──────────┘
                     internal/native
                     internal/app.Native
        ┌───────────────┴───────────────────┐
        Go 处理器与领域服务                导入导出、恢复
        SQLite、blob、模板子进程           internal/transfer
```

- `app.wire` 是装配入口。窗口进程不打开 SQLite，核心不弹对话框。普通请求交给已有的 `http.Handler`，宿主模式不绑定 TCP 端口。HTTP 状态、请求编号和 SSE 事件保持兼容。浏览器开发和可选局域网服务才通过 `serve` 启动监听器。
- `https://aint.invalid/app` 及其子路径统一指向嵌入的入口文档。子路径由 React Router 解释，应用内跳转使用 `Link` 和 `navigate`。资源路径从源地址根目录起算。`internal/native/endpoint.go` 仅放行构建资源、图标、允许的图片字体和稿件预览。外部页面、素材和任意 API 不能取得页面消息端口。会话 Cookie 和密钥留在 Go 端，页面只接收业务结果。
- 父进程使用标准输入输出独占管道。每帧以两个小端 uint32 指明 UTF-8 JSON 头及二进制负载长度，头部至多 256 KiB，单帧数据至多 256 MiB。诊断写标准错误。核心以 `ready` 和协议版本 `2` 握手。`attach` 绑定新文档并取消旧文档订阅，`page` 区分文档，`id` 区分并行请求。`detach` 和 EOF 负责收尾。协议改动同时检查 [Go](../internal/hostpipe/pipe.go)、[C#](../platform/windows/CoreClient.cs) 与 [Kotlin](../platform/android/src/main/kotlin/io/github/wahhheee/aint/Engine.kt)，不兼容变化递增握手版本。
- 页面按前缀将业务请求 `!` 和宿主命令 `@` 分开。普通 API 和事件使用 [Channel](../internal/native/channel.go)，上传按确认分块，取消传递到请求上下文。媒体直接传二进制。Android 对大于 2 MiB 的素材使用打开后即取消目录项的临时文件，关闭读端时释放空间。
- 文件操作由宿主向用户显示系统选择器。Windows 传选择结果给核心，Android 只把系统授予的 `content://` 流分块转发。页面只能请求已列明的操作，不得指定系统导出路径。Android 的紧急备份授权只接受原生备份页发起的请求。
- Android 导出只写入 [CreateDocument 新建的文件](https://developer.android.com/training/data-storage/shared/documents-files#create-file)。不同[文档提供方的写入模式](https://developer.android.com/reference/android/content/ContentResolver)有差异。默认 `w` 可用于空文件，不能假定会截断旧内容。写入失败后请重新选择位置，不要重用可能已部分写入的目标。

## 各平台独立处理的事

### Windows 11 x64

WPF 绘制图标、前后导航和系统按钮。窗口拖拽及边缘缩放由 `WindowChrome` 处理，最大化按钮参与 `WM_NCHITTEST`，以适配 [Windows 11 贴靠布局](https://learn.microsoft.com/en-us/windows/apps/desktop/modernize/ui/apply-snap-layout-menu)。窗口位置和主题在数据目录下的 `cache/window.json`。WebView2 使用独立配置目录，禁用宿主对象、外部导航、默认下载和多余的浏览器菜单。按 [WebView2 线程模型](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/threading-model)，退出消息回调后才打开模态文件选择器。

默认数据目录是可执行文件旁的 `aint-data/`。双击时按目录唤醒窗口，同时由核心持有目录锁，避免 GUI、兼容服务和命令行导入同时写入。`aint-cli.exe` 既能独立提供创作者命令，也是窗口的核心进程。模板仍走可终止的工作进程。用户有未保存编辑或文件传输时处理关闭提示，退出后检查子进程是否一并释放。

### Android 12 及以上

- APK 同时提供 `arm64-v8a` 和 `x86_64`，构建目标只包含 64 位。Go 通过 NDK 构建，使用系统域名解析、`mattn/go-sqlite3` 与 FTS5。桌面使用 `modernc.org/sqlite`，两端都启用 WAL、外键和同步写入。升级驱动时关注事务、整型与 JSON、全文检索和每个连接的 PRAGMA。
- [移动入口](../cmd/aint-mobile) 是放在安装器只读库目录下的 PIE 程序。`libaint.so` 这个文件名供安装器识别，运行方式为 `ProcessBuilder`。由内核初始化 Go 的独立进程，避免预加载进程中的共享库误判内存页大小。启动前核对宿主和 Go 报告的页大小，Go 核心的软内存上限为 192 MiB。模板使用同一程序的独立子进程。测试时同时检查 [16 KB ELF 加载段和 APK 对齐](https://developer.android.com/guide/practices/page-sizes)。
- 数据放在 `noBackupFilesDir/aint-data`，停用系统自动备份和设备传输。只声明联网权限。界面端禁用任意本地路径、外站和嵌套文档，使用定向的消息端口。系统 WebView 需支持界面运行所用的 CSS 和 JS，启动时检查 Chromium 版本，最低 111。参阅 [本地内容加载](https://developer.android.com/develop/ui/views/layout/webapps/load-local-content)和[消息桥风险](https://developer.android.com/privacy-and-security/risks/insecure-webview-native-bridges)。
- `onStop` 在应用不可见时通知核心中断生成并缩减缓存。正常收到通知时，已生成的正文按中断回合提交。不要依赖所有设备都会调用生命周期回调。强杀时可能只保留最后成功提交的节点，重启不会自动重发计费请求。编辑器把未保存的改动暂存在本机 IndexedDB，恢复时带上原文件哈希，外部冲突仍需用户处理。临时副本不参与跨端迁移。
- 渲染器异常时重建视图，连续失败则提供重试与导出。如果系统报告上次主进程原生崩溃，会在加载 WebView 前提供备份入口。也可长按支持[应用快捷方式](https://developer.android.com/develop/ui/views/launch/shortcuts/creating-shortcuts)的启动器图标，进入 [BackupActivity](../platform/android/src/main/kotlin/io/github/wahhheee/aint/BackupActivity.kt)。它只允许导出，不接受外部 Intent 传入的目标。即便主窗口已登录，也需独立验证访问密码。确认号有效期 5 分钟，使用一次、会话变更或核心重启即失效。

## 数据包与回退

`.aint.zip` 是跨平台交换格式。它保留存档、所有分支、各节点的原作品版本、状态、记忆、上传图片、用量、模型配置、托管稿件和试玩。导入会整库替换，不能用于多设备增量同步。使用步骤和旧版 Termux 的迁移命令见[使用说明](usage.md)。

1. [格式清单](../internal/transfer/format.go)定义 `format=aint`、`version=1`、表的固定列顺序及上限。`tables/*.jsonl` 每行是一组列值，`blobs/` 按内容哈希存放，`drafts/` 使用包内序号和相对路径。清单记录表行数、SHA-256 和稿件文件信息。稿件的摘要包含作品 ID、相对路径、目录标记与每个文件的 SHA-256。初版 v1 包未提供稿件摘要时仍核对 ZIP 文件大小与 CRC。总展开量限 8 GiB，条目数限 20 万。校验可发现内容损坏，无法证明来源可信。
2. 确认前把用户选中的流固定在本机私有临时目录。预览显示清单摘要，完整校验在导入时执行。页面只拿到单次确认号。导入要求运行时空闲，独占期间旧请求不会排队执行到新库。
3. [替换流程](../internal/transfer/replace.go)会先写入当前资料库的便携备份。备份失败则取消操作。写事务中按表依赖恢复，依次检查哈希、行数、外键、存档树、内容引用和设置。没有执行导入包中任意 SQL 的入口。稿件写进新建目录。提交后重新装配服务，清理旧连接和事件游标。失败回到原库。只在成功后轮换到最新一份自动备份，恢复上一次备份也遵循同样的替换流程。
4. 不携带 `secrets.json`、旧供应商密钥引用、浏览器监听范围、外部目录链接、缓存或设备授权。导入时为供应商分配新的密钥引用，防止其他设备的同名条目拿到本机密钥。用户需核对服务地址后重新填写密钥。自定义服务地址和额外请求头仍是配置的一部分。包未加密，不能用整库备份分享作品。
5. 托管稿件在本机使用 `drafts/work-数字` 目录。读取旧的绝对路径时以当前数据根目录定位托管副本。导入后仅回收与备份逐项一致的原托管文件，发现额外内容或符号链接时保留目录。开发目录始终由作者管理。

### 修改格式时

- **SQLite** 沿用 [连续编号脚本](../internal/store/migrations)，保留旧脚本。使用临时目录分别验证空库、带分支旧库、升级失败和旧程序拒开更新的库。
- **便携数据包** 与数据库版本独立。增加字段时要给原有列序与字段缺省值保留读法。若无法向后兼容，显式提高格式版本并保留旧解码器。后续版本读不懂的包必须在覆盖之前拒绝。
- **作品格式** 保留原始文件和历史版本。更换版本只影响显式迁移的进度，旧分支可回到原作。同步更新示例、Schema 和[格式参考](../skills/aint-work/references/format.md)。修改模板、模型适配器和存档结构分别验证，避免把故障混在一次不可逆升级里。

## 升级与验收

上游依赖有不兼容变化时，先在对应宿主或驱动边界适配，再验证跨平台数据。生产升级前保留同一签名的上版 APK、上版 Windows 便携包和一份无私人内容的旧库副本。不要用真实玩家目录反复做替换测试。

| 检查 | 可观察结果 |
| --- | --- |
| Windows 解压到带空格或中文的目录 | 只有一个同目录窗口，窗口激活、拖拽、最大化、贴靠、还原、键盘导航、暗色和缩放正常。关闭后能离线导出。 |
| Android 正式 APK 覆盖安装 | 64 位设备选择本机 ABI，旧存档可读。验证 4 KB、16 KB，至少一台目标 ARM64 真机检查键盘、旋转、系统返回和后台回收。 |
| 开启流式生成后回桌面，强停后重开 | 正常中断保留已提交部分，突发退出无多余计费重试。当前进度可继续或重新生成。 |
| 导出、换设备导入、返回原平台 | 在两端读开场、最新正文、分支与旧版本，验证记忆、状态、稿件、图片和模型设置。比较有效载荷，排除导出时间和容器压缩差异。 |
| 文件选择取消、损坏包、存储空间不足 | 原库不变。未授权的备份入口不会写出数据。成功导入后能预览并恢复上次备份。 |
| WebView 或核心退出 | WebView 不可用时能使用原生导出入口。核心异常退出可重试，数据目录锁能释放。 |
| 升级 Go、NDK、SQLite、WebView 或 .NET | 运行[分层检查](development.md#4-测试)，重做对应平台的冷启动、长时间阅读、模型连接和双向迁移。记录设备、ABI、页大小和系统 WebView 版本，区分模拟器和真机结果。 |
