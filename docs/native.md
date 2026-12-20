# Windows 与 Android 应用

AINT 的主要入口是 Windows 窗口和 Android Activity。二者都能离线启动。作品、回合、模板、模型调用和数据库由本机 Go 核心处理。书架、阅读、创作和设置使用随包分发的 React 界面，分别由 WebView2 和系统 WebView 绘制。桌面窗口、系统返回、权限、文档选择、进程管理和启动恢复由所在平台实现。

## 按功能找代码

| 变更 | 入口 | 首先验证 |
| --- | --- | --- |
| 应用更新 | [版本和下载](../internal/update)、[设置](../web/src/features/settings/sections/UpdateSection.tsx)、[Windows](../platform/windows/PortableUpdate.cs)、[Android](../platform/android/src/main/kotlin/io/github/wahhheee/aint/Updates.kt) | 无更新、预发布、损坏包、拒绝安装、进程重建、替换失败及还原 |
| 标题栏、窗口、单实例 | [App.xaml.cs](../platform/windows/App.xaml.cs)、[MainWindow.xaml](../platform/windows/MainWindow.xaml)、[Caption.cs](../platform/windows/Caption.cs) | 恢复屏幕位置、分屏、缩放、Alt+F4、不同数据目录 |
| Windows 创作技能 | [设置页](../web/src/features/settings/sections/SkillSection.tsx)、[安装与备份](../platform/windows/Skills/SkillInstaller.cs)、[文件与手动调用策略](../platform/windows/Skills/SkillPackage.cs) | 在隔离目录验证安装、缺文件回退、手动副本和卸载 |
| 系统栏、返回键与生命周期 | [MainActivity.kt](../platform/android/src/main/kotlin/io/github/wahhheee/aint/MainActivity.kt)、[LocalView.kt](../platform/android/src/main/kotlin/io/github/wahhheee/aint/LocalView.kt) | 键盘、对话框、后台中断、被回收后重启 |
| 页面和布局 | [路由](../web/src/app/router.tsx)、[导航](../web/src/platform/navigation.ts)、[界面功能](../web/src/features) | 浏览器根路径、本机 `/app`、前进后退、窄屏 |
| 本机身份与可选 Web 服务 | [监听生命周期](../internal/app/web.go)、[认证](../internal/server/api_access.go)、[应用开关](../web/src/features/settings/sections/WebServiceGroup.tsx)、[Android 前台服务](../platform/android/src/main/kotlin/io/github/wahhheee/aint/WebService.kt) | 本机直达、浏览器会话、停服、权限拒绝、导入时断开 |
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

- `app.wire` 是装配入口。窗口进程不打开 SQLite，核心不弹对话框。本机请求通过 `ServeUI` 调用 `server.NewNative`，默认不监听端口。浏览器使用 `server.New`，入口可以是独立的 `serve` 进程或应用内按需启动的服务。两个入口保持相同的业务请求、错误和 SSE 事件格式。
- `https://aint.invalid/app` 及其子路径统一指向嵌入的入口文档。子路径由 React Router 解释，应用内跳转使用 `Link` 和 `navigate`。资源路径从源地址根目录起算。`internal/native/endpoint.go` 仅放行构建资源、图标、允许的图片字体和稿件预览。外部页面、素材和任意 API 不能取得页面消息端口。本机连接不创建登录会话，也不向页面传递密钥。
- 父进程使用标准输入输出独占管道。每帧以两个小端 uint32 指明 UTF-8 JSON 头及二进制负载长度，头部至多 256 KiB，单帧数据至多 256 MiB。诊断写标准错误。核心以 `ready` 和协议版本 `5` 握手。`attach` 绑定新文档并取消旧文档订阅，`page` 区分文档，`id` 区分并行请求。`detach` 和 EOF 负责收尾。协议改动同时检查 [Go](../internal/hostpipe/pipe.go)、[C#](../platform/windows/CoreClient.cs) 与 [Kotlin](../platform/android/src/main/kotlin/io/github/wahhheee/aint/Engine.kt)，不兼容变化递增握手版本。
- 页面按前缀将业务请求 `!` 和宿主命令 `@` 分开。普通 API 和事件使用 [Channel](../internal/native/channel.go)，上传按确认分块，取消传递到请求上下文。媒体直接传二进制。Android 对大于 2 MiB 的素材使用打开后即取消目录项的临时文件，关闭读端时释放空间。
- 文件操作由宿主向用户显示系统选择器。Windows 传选择结果给核心，Android 只把系统授予的 `content://` 流分块转发。页面只能请求已列明的操作，不得指定系统导出路径。Android 的原生备份页复用同一条导出通路。
- Android 导出只写入 [CreateDocument 新建的文件](https://developer.android.com/training/data-storage/shared/documents-files#create-file)。不同[文档提供方的写入模式](https://developer.android.com/reference/android/content/ContentResolver)有差异。默认 `w` 可用于空文件，不能假定会截断旧内容。写入失败后请重新选择位置，不要重用可能已部分写入的目标。

### 应用更新

- **版本来源**　核心匿名读取 [GitHub Releases 列表](https://docs.github.com/en/rest/releases/releases#list-releases)，按语义版本比较所有公开版本。`eligible` 集中决定可选版本，未来增加频道时在此筛选，保留共用的排序、平台选择和安装逻辑。只接受本平台固定文件名，忽略草稿和未上传完成的文件。开发构建没有可比较的发布标签时不自动更新。
- **限流和下载**　API 受限或连接失败时读取[近期公开订阅](https://github.com/wahhheee/aint/releases.atom)，从固定标签下的 `checksums.txt` 和安装包响应头取得摘要及大小。API 正常时使用发布文件的 `digest`。只跟随指定 GitHub 主机上的 HTTPS 跳转。包最大 512 MiB，大小和 SHA-256 均匹配后才提交下载。校验值与包由同一仓库发布，不能防止发布权限被盗。
- **宿主通道**　`update` 帧只存在于本机管道。`updateAuto` 按间隔检查，`updateCheck` 强制刷新，`updateStatus` 读取进度，`updateDownload` 和 `updateCancel` 控制单个下载。`updateInstall` 仅接受已校验的目标版本，核心复核文件后只向宿主返回路径和摘要。页面不能指定可执行路径或下载地址。Activity 重建可继续读取核心状态。进程重启后重新从仓库取得摘要，再判断能否复用缓存。
- **本机偏好**　`updatePreference` 写入或移除资料库中的 `cache/updates/automatic.disabled` 后再应答。即使系统随即结束应用进程，重新打开也能遵循已保存的选择。关闭自动检查不影响手动操作。该偏好和更新包不随资料库导出。
- **Windows**　[打包清单](../cmd/release-assets/main.go)与 [安装允许的文件](../platform/windows/PortableUpdate.cs)需同步。安装前从同一只读句柄复核并展开 `AINT/`，拒绝越界、重复、链接和资料库目标。窗口等核心退出后在程序目录内移动文件，沿用 `--data` 等参数重启。替换或创建新进程失败会逆序还原。进程已启动后的异常和断电需要手动解压完整包恢复。安装不会改写用户在外部助手中安装的技能。
- **Android**　只在用户选择安装时校验应用标识、版本名称、递增的安装版本号和签名。用 [系统设置](https://developer.android.com/reference/android/provider/Settings#ACTION_MANAGE_UNKNOWN_APP_SOURCES)请求安装来源权限，返回后重新校验。只把缓存中的 APK 以临时只读 URI 授权给系统安装器。拒绝、切后台和系统限制下均可稍后再试，保留手动覆盖安装路径。

### 访问与共享的边界

- 本机调用权限由[宿主消息通道](../internal/hostpipe/pipe.go)和[端点白名单](../internal/native/endpoint.go)决定。`Native` 不实现 `http.Handler`。浏览器请求不能通过回环地址、代理头或自定义标志取得本机权限。
- 只有宿主能发送 `webStatus`、`startWeb`、`stopWeb`。启动前选择回环或全部 IPv4 接口。对外开放需已有密码或用户明确同意免密。应用托管的浏览器服务始终限制直接指定系统路径。本机清除密码与启动监听互斥，清除前先停止局域网共享。
- 两个入口访问同一套服务和 SQLite 连接。关停先撤掉监听并取消请求上下文。整库恢复会断开浏览器，等待在途业务请求和订阅退出，再重建服务。普通导出遇到阻塞的网络上传会提示稍后重试。应用重启不恢复监听。

## 各平台独立处理的事

### Windows 11 x64

WPF 绘制圆角图标、前后导航、侧栏和系统按钮。标题栏根据页面声明的功能切换主导航、目录或文件树。窗口拖拽及边缘缩放由 `WindowChrome` 处理，最大化按钮参与 `WM_NCHITTEST`，以适配 [Windows 11 贴靠布局](https://learn.microsoft.com/en-us/windows/apps/desktop/modernize/ui/apply-snap-layout-menu)。通过 [PerMonitorV2 清单](https://learn.microsoft.com/en-us/windows/win32/hidpi/setting-the-default-dpi-awareness-for-a-process)交给系统按显示器呈现。保留 [DWM 圆角](https://learn.microsoft.com/en-us/windows/apps/desktop/modernize/ui/apply-rounded-corners)和[系统边框](https://learn.microsoft.com/en-us/dotnet/api/system.windows.shell.windowchrome.nonclientframeedges?view=windowsdesktop-10.0)，避免子窗口截获缩放手势。窗口主题和位置在 `cache/window.json`。普通窗口使用 [GetWindowPlacement 和 SetWindowPlacement 配套的工作区坐标](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-windowplacement)，最大化按当前屏幕工作区还原可见边界。WebView2 使用独立配置目录，禁用宿主对象、外部导航、默认下载和多余的浏览器菜单。按 [WebView2 线程模型](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/threading-model)，退出消息回调后才打开模态文件选择器。

字体枚举在用户主动打开[字体选择器](../platform/windows/Fonts.cs)时进行。[三类字体偏好](../web/src/platform/desktopFonts.ts)只保存在本机。图标源文件为 [favicon.svg](../web/public/favicon.svg)。在 `web` 目录执行 `pnpm icon:windows` 可更新多尺寸 ICO，安装所需的 Chromium 见[开发说明](development.md)。

默认数据目录是可执行文件旁的 `aint-data/`。双击时按目录唤醒窗口，同时由核心持有目录锁，避免 GUI、兼容服务和命令行导入同时写入。`aint-cli.exe` 既能独立提供创作者命令，也是窗口的核心进程。模板仍走可终止的工作进程。用户有未保存编辑或文件传输时处理关闭提示，退出后检查子进程是否一并释放。

「创作技能」只在 Windows 设置中显示。宿主用 `skillStatus` 检查本机，用 `skillChange` 按目标标识安装、刷新或卸载。页面不能指定写入路径或下载地址，Go 核心和 Web 服务均不提供这些操作。各助手的默认目录与调用方式见[创作指南](authoring.md#使用-ai-创作技能)。

安装优先使用程序旁的技能。文件缺失或用户选择 GitHub 时，从项目 main 分支的一份快照读取 `SKILL.md` 和三份参考文档。手动调用策略由宿主补齐。增减文件时同步检查 `SkillPackage` 的文档清单、[宿主项目](../platform/windows/Aint.csproj)和[打包清单](../cmd/release-assets/main.go)。安装收据只用于识别本地改动。替换时先移出旧目录，手动副本和有改动的副本保留在助手的配置目录中。

### Android 12 及以上

- APK 同时提供 `arm64-v8a` 和 `x86_64`，构建目标只包含 64 位。Go 通过 NDK 构建，使用系统域名解析、`mattn/go-sqlite3` 与 FTS5。桌面使用 `modernc.org/sqlite`，两端都启用 WAL、外键和同步写入。升级驱动时关注事务、整型与 JSON、全文检索和每个连接的 PRAGMA。
- [移动入口](../cmd/aint-mobile) 是放在安装器只读库目录下的 PIE 程序。`libaint.so` 这个文件名供安装器识别，运行方式为 `ProcessBuilder`。由内核初始化 Go 的独立进程，避免预加载进程中的共享库误判内存页大小。启动前核对宿主和 Go 报告的页大小，Go 核心的软内存上限为 192 MiB。模板使用同一程序的独立子进程。测试时同时检查 [16 KB ELF 加载段和 APK 对齐](https://developer.android.com/guide/practices/page-sizes)。
- 数据放在 `noBackupFilesDir/aint-data`，停用系统自动备份和设备传输。日常读写使用应用私有目录和系统文档选择器，按需处理通知和本地网络权限。界面端禁用任意本地路径、外站和嵌套文档，使用定向的消息端口。系统 WebView 需支持界面运行所用的 CSS 和 JS，启动时检查 Chromium 版本，最低 111。参阅 [本地内容加载](https://developer.android.com/develop/ui/views/layout/webapps/load-local-content)和[消息桥风险](https://developer.android.com/privacy-and-security/risks/insecure-webview-native-bridges)。
- `onStop` 在应用不可见时通知核心缩减缓存。未开启共享时同时中断生成。正常收到通知时，已生成的正文按中断回合提交。不要依赖所有设备都会调用生命周期回调。强杀时可能只保留最后成功提交的节点，重启不会自动重发计费请求。编辑器把未保存的改动暂存在本机 IndexedDB，恢复时带上原文件哈希，外部冲突仍需用户处理。临时副本不参与跨端迁移。
- [NetworkAccess](../platform/android/src/main/kotlin/io/github/wahhheee/aint/NetworkAccess.kt) 在用户授权访问局域网模型或开启局域网共享时按系统版本处理[本地网络权限](https://developer.android.com/privacy-and-security/local-network-permission)。[WebService](../platform/android/src/main/kotlin/io/github/wahhheee/aint/WebService.kt) 先取得[用户可见的前台服务](https://developer.android.com/develop/background-work/services/fgs/service-types)，再申请监听。通知提供停止入口，任务被移除时不重新启动。共享期间允许浏览器继续生成，停止服务时若应用仍在后台则中断。
- 启动器使用[自适应图标](https://developer.android.com/develop/ui/views/launch/icon_design_adaptive)。前景图案放在安全区内，外轮廓由启动器处理，深色界面保留纯黑底色。
- 渲染器异常时重建视图，连续失败则提供重试与导出。如果系统报告上次主进程原生崩溃，会在加载 WebView 前提供备份入口。也可长按支持[应用快捷方式](https://developer.android.com/develop/ui/views/launch/shortcuts/creating-shortcuts)的启动器图标，进入 [BackupActivity](../platform/android/src/main/kotlin/io/github/wahhheee/aint/BackupActivity.kt)。它只允许导出，不接受外部 Intent 传入的目标。用户必须亲自通过系统选择器指定保存目标。

## 数据包与回退

`.aint.zip` 是跨平台交换格式。它保留存档、所有分支、各节点的原作品版本、状态、记忆、上传图片、用量、模型配置、托管稿件和试玩。导入会整库替换，不能用于多设备增量同步。已有旧版目录或普通 ZIP 时见[直接导入旧版数据](usage.md#直接导入旧版-aint-data)。

### 加密备份

- `backup` 始终写普通包。`backupEncrypted` 接收 `{password, include_keys}`，用 [age](https://pkg.go.dev/filippo.io/age) 的 scrypt 口令模式流式写出 `.aint.age`，两端工作因子均为 17，读取时也限制上限。密码不写入配置、日志、文件名或系统选择器。Android 应急备份和 CLI 仍使用普通包。
- [加密内容](../internal/transfer/encrypted.go)从四字节大端长度开始，随后是至多 8 MiB 的 UTF-8 JSON 头和普通 v1 ZIP。头部为 `format=aint-backup`、`version=1` 和按供应商 ID 索引的 `keys`。只导出本机正在引用的 `provider:` 凭据，排除环境变量、设备授权、回退凭据和孤立条目。原密钥引用不会跨设备复用。
- `preview` 按文件内容识别。加密包先返回 `locked` 和临时确认号。`unlock` 接收 `{token, password}`，必须验证到流末尾并检查内层 ZIP 才签发新确认号。密码错误可重试。页面只能得到数量 `key_count` 和普通预览摘要。`restore` 接收 `{token, include_keys}`，旧的纯确认号仍按跳过密钥处理。`discard`、更换文件、恢复和退出清理暂存。
- [密钥切换](../internal/transfer/credentials.go)在导入事务内核对供应商 ID、协议、地址、请求头和选项，先原子写入新引用再提交数据库。失败时撤销新引用，成功后回收旧引用。回退 ZIP 仍是普通包，对应的凭据保留在本机 `secrets.json`，仅 `rollback` 可以关联。即使外部文件同名，也不能借用这些凭据。

### 旧版目录与普通 ZIP

- `previewFolder` 在 Windows 由系统选择器提供绝对路径。核心拒绝当前资料库，检查已有实例锁，并在复制前后核对数据库和 WAL 的文件信息。页面不能自行指定路径。
- Android 使用[系统目录选择器](https://developer.android.com/training/data-storage/shared/documents-files#grant-access-directory)。[LegacyTree](../platform/android/src/main/kotlin/io/github/wahhheee/aint/LegacyTree.kt) 按目录查询文档，把必要文件打成 ZIP 流交给现有 `preview` 通道。不持久化 URI 授权，不把系统路径传给 Go。读取中断时由尾帧标记失败。
- [旧库转换](../internal/transfer/legacy.go)识别 ZIP 根部或一层目录内的 `aint.db`。复制主库、`aint.db-wal`、`blobs` 和 `drafts`，在应用私有副本上核对[结构与完整性](../internal/store/snapshot.go)，应用内置迁移脚本，再生成标准数据包。同级 `secrets.json` 单独在内存中解析，损坏时提示并允许继续迁移作品。`legacy: true` 让界面默认关闭凭据导入。下次启动会清理中断时遗留的副本。

### 标准数据包与替换

1. [格式清单](../internal/transfer/format.go)定义 `format=aint`、`version=1`、表的固定列顺序及上限。`tables/*.jsonl` 每行是一组列值，`blobs/` 按内容哈希存放，`drafts/` 使用包内序号和相对路径。清单记录表行数、SHA-256 和稿件文件信息。稿件的摘要包含作品 ID、相对路径、目录标记与每个文件的 SHA-256。初版 v1 包未提供稿件摘要时仍核对 ZIP 文件大小与 CRC。总展开量限 8 GiB，条目数限 20 万。校验可发现内容损坏，无法证明来源可信。
2. 确认前把用户选中的流固定在本机私有临时目录。预览显示清单摘要，完整校验在导入时执行。页面只拿到单次确认号。导入要求运行时空闲，独占期间旧请求不会排队执行到新库。
3. [替换流程](../internal/transfer/replace.go)会先写入当前资料库的便携备份。备份失败则取消操作。写事务中按表依赖恢复，依次检查哈希、行数、外键、存档树、内容引用和设置。没有执行导入包中任意 SQL 的入口。稿件写进新建目录。提交后重新装配服务，清理旧连接和事件游标。失败回到原库。只在成功后轮换到最新一份自动备份，恢复上一次备份也遵循同样的替换流程。
4. 普通 ZIP 不携带 `secrets.json`、旧供应商密钥引用、浏览器监听范围、外部目录链接、缓存或设备授权。导入时为供应商分配新的密钥引用，防止其他设备的同名条目拿到本机密钥。未导入凭据时需核对服务地址后重新填写。自定义服务地址和额外请求头仍是配置的一部分，不能用整库备份分享作品。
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
| 100% 和 150% 跨屏切换 | 标题栏和正文均按当前 DPI 绘制，四边可调尺寸。普通与最大化状态重开后还原，断开外接屏后标题栏可见。 |
| 开启访问密码与 Web 服务 | 本机重开不要求密码。浏览器授权前不能使用模型。更改密码、退出全部浏览器、禁用共享、恢复整库均检查旧会话与事件连接。 |
| Android 正式 APK 覆盖安装 | 64 位设备选择本机 ABI，旧存档可读。验证 4 KB、16 KB，至少一台目标 ARM64 真机检查键盘、旋转、系统返回和后台回收。 |
| 开启流式生成后回桌面，强停后重开 | 正常中断保留已提交部分，突发退出无多余计费重试。当前进度可继续或重新生成。 |
| 导出、换设备导入、返回原平台 | 在两端读开场、最新正文、分支与旧版本，验证记忆、状态、稿件、图片和模型设置。比较有效载荷，排除导出时间和容器压缩差异。 |
| 文件选择取消、损坏包、存储空间不足 | 原库不变。未在系统选择器确认位置时不会写出备份。成功导入后能预览并恢复上次备份。 |
| WebView 或核心退出 | WebView 不可用时能使用原生导出入口。核心异常退出可重试，数据目录锁能释放。 |
| 升级 Go、NDK、SQLite、WebView 或 .NET | 运行[分层检查](development.md#4-测试)，重做对应平台的冷启动、长时间阅读、模型连接和双向迁移。记录设备、ABI、页大小和系统 WebView 版本，区分模拟器和真机结果。 |
