# 参与 AINT 开发

## 在本机跑通一次回合

按[开发环境](docs/development.md#1-环境)安装工具，在仓库根目录运行 `task setup`。选择一条路径开始。

- Windows 上运行 `task dev:windows`，在窗口中从书架选择一个示例。
- Android 上运行 `task dev:android`，用 `adb install -r dist/aint-android-demo.apk` 安装，打开「AINT 演示」。
- 想快速修改共享界面时运行 `task dev`，打开终端显示的前端地址。修改界面会热更新，修改 Go 后重启服务。

这些入口都用脚本回答模型请求。Windows 窗口和开发服务器默认共用 `.devdata/`，不要同时打开同一目录。手机演示版使用独立私有目录。

## 找到修改入口

| 想改什么 | 从哪里看起 |
| --- | --- |
| 标题栏、系统返回、文件选择或进程 | [本机应用](docs/native.md)、[Windows](platform/windows)、[Android](platform/android) |
| 旧存档升级、换设备或恢复备份 | [数据库迁移](internal/store/migrations)、[便携数据包](internal/transfer) |
| 阅读、书架、设置或创作界面 | [前端功能目录](web/src/features)、[界面文案](web/src/i18n/zh-CN.ts) |
| 回合、存档与分支 | [回合生命周期](docs/architecture.md#3-一个回合的生命周期)、[存档服务](internal/save) |
| 工具、模型接入与作品格式 | [扩展指南](docs/architecture.md#8-扩展指南)、[作品格式](skills/aint-work/references/format.md) |
| 玩家或作者文档 | [使用说明](docs/usage.md)、[创作指南](docs/authoring.md) |

## 提交修改

描述玩家或作者可以观察到的结果。修复问题时附上复现步骤、预期表现和验证方式。涉及存档时，说明已有数据如何升级。复现模型响应可使用[假模型脚本](docs/development.md#33-复现问题假模型脚本)；提交夹具前移除密钥和私人故事内容。

根目录的 `task fmt` 和 `task check` 负责 Go 与共享界面。交互流程使用 `task test:e2e`。改动宿主时运行对应的 `task check:windows` 或 `task check:android`，并按[平台验收清单](docs/native.md#升级与验收)记录实窗、模拟器和真机分别验证了哪些行为。提交信息使用简体中文，例如 `fix(reader): 保留加载上一页时的阅读位置`。
