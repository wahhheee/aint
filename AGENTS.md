# 在 AINT 仓库工作

`CLAUDE.md` 导入本文。启动与提交入口见 [CONTRIBUTING.md](CONTRIBUTING.md)，按功能找代码见[扩展指南](docs/architecture.md#8-扩展指南)。作者可见的文件格式集中在 [format.md](skills/aint-work/references/format.md)。

## 修改边界

- Go 后端只向下层依赖。在使用方定义接口，由 `internal/app` 装配实现。JSON 经 `internal/pkg/jsonx` 序列化，业务错误使用 `internal/pkg/errs`。
- 业务接口、事件、错误和类型同步更新 Go 与 `web/src/api`。窗口、系统选择器和生命周期分别在 `platform/windows` 与 `platform/android` 处理。跨进程契约和验收步骤见[本机应用](docs/native.md)。
- 玩家替换可执行文件后可继续使用原数据目录。数据库结构通过 `internal/store/migrations/` 的连续编号脚本升级，保留已发布脚本。用临时目录验证空库以及带存档的旧库升级。
- 存档绑定作品版本。设置和作品格式变动时同步维护示例、Schema 与格式参考。平台提示词文本变动时递增 `internal/prompts.Version`。
- 通用界面文案写在 `web/src/i18n/zh-CN.ts`。宿主启动失败等场景使用平台自己的文案。在 `web/` 目录内执行 pnpm，仓库根目录使用 Task。
- 修改数据库时同时检查 `internal/transfer` 的表清单和旧包兼容性。使用隔离的临时目录验证两种 SQLite 驱动之间的导入导出，勿把真实存档、日志或签名材料放进提交。

## 文字的读者

注释、文档和提交信息用简体中文。代码注释写当前行为、约束和有依据的原因，尤其是并发、事务、缓存失效和协议边界。使用说明写读者要执行的操作和可看到的结果。提交、决策记录与发布说明写清变化、原因及影响。
