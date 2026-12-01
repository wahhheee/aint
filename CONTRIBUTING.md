# 参与 AINT 开发

## 在本机跑通一次回合

按照[开发环境](docs/development.md#1-环境)安装工具，在仓库根目录执行：

```sh
task setup
task dev
```

打开终端显示的前端地址，从书架选一个示例并开始游玩。开发服务器用脚本回答模型请求，数据写入 `.devdata/`。修改前端会热更新，修改 Go 后重启后端。

## 找到修改入口

| 想改什么 | 从哪里看起 |
| --- | --- |
| 阅读、书架、设置或创作界面 | [前端功能目录](web/src/features)、[界面文案](web/src/i18n/zh-CN.ts) |
| 回合、存档与分支 | [回合生命周期](docs/architecture.md#3-一个回合的生命周期)、[存档服务](internal/save) |
| 工具、模型接入与作品格式 | [扩展指南](docs/architecture.md#8-扩展指南)、[作品格式](skills/aint-work/references/format.md) |
| 玩家或作者文档 | [使用说明](docs/usage.md)、[创作指南](docs/authoring.md) |

## 提交修改

描述玩家或作者可以观察到的结果。修复问题时附上复现步骤、预期表现和验证方式。涉及存档时，说明已有数据如何升级。复现模型响应可使用[假模型脚本](docs/development.md#33-复现问题假模型脚本)；提交夹具前移除密钥和私人故事内容。

在仓库根目录运行 `task fmt` 和 `task check`。涉及浏览器交互时，用 `task test:e2e` 验证。提交信息使用简体中文，例如 `fix(reader): 保留加载上一页时的阅读位置`。
