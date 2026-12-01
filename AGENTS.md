# 在 AINT 仓库工作

`CLAUDE.md` 导入本文。启动与提交入口见 [CONTRIBUTING.md](CONTRIBUTING.md)，按功能找代码见[扩展指南](docs/architecture.md#8-扩展指南)。作者可见的文件格式集中在 [format.md](skills/aint-work/references/format.md)。

## 修改边界

- Go 后端只向下层依赖。在使用方定义接口，由 `internal/app` 装配实现。JSON 经 `internal/pkg/jsonx` 序列化，业务错误使用 `internal/pkg/errs`。
- 前后端随同一个程序分发。改动 HTTP 路由、事件、错误或类型时，同步更新 Go 和 `web/src/api` 的调用方。接口只保留一套定义。
- 玩家替换可执行文件后可继续使用原数据目录。数据库结构通过 `internal/store/migrations/` 的连续编号脚本升级，保留已发布脚本。用临时目录验证空库以及带存档的旧库升级。
- 存档绑定作品版本。设置和作品格式变动时同步维护示例、Schema 与格式参考。平台提示词文本变动时递增 `internal/prompts.Version`。
- 界面文案写在 `web/src/i18n/zh-CN.ts`。在 `web/` 目录内执行 pnpm，仓库根目录使用 Task。

## 文字的读者

注释、文档和提交信息用简体中文。代码注释写当前行为、约束和有依据的原因，尤其是并发、事务、缓存失效和协议边界。使用说明写读者要执行的操作和可看到的结果。提交、决策记录与发布说明写清变化、原因及影响。
