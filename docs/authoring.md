# 创作指南

作品由文本文件和素材组成，用普通编辑器与 Git 管理。`work.yaml` 描述作品信息和功能，执笔指令定义文风、玩家身份与故事约定，开场提供故事起点。完整字段与默认值见[格式参考](../skills/aint-work/references/format.md)。

## 创建第一部作品

Windows 便携包中的 `.\aint-cli.exe` 提供创作者命令。下文以 Linux 和 macOS 的 `aint` 为例，在 Windows 上请替换为 `.\aint-cli.exe`，在源码仓库中可替换为 `go run ./cmd/aint`。

```bash
aint work init my-story
aint work validate my-story
aint work prompt my-story
```

`init` 接受新目录或空目录，生成最小作品。编辑 `work.yaml` 中的 `id`、`title`、`description`、`authors` 和 `license`，再写 `prompts/narrator.md`。作品 ID 建议使用 `作者.作品名`，公开后保持稳定。

最小清单如下，使用生成式开场：

```yaml
format: 1
engine: ">=3.0 <4.0"
id: local.my-story
version: 0.1.0
title: 山间旅店
description: 在山路尽头经营一间旅店，接待途经这里的旅人。
openings:
  - id: arrival
    title: 第一位客人
    mode: generate
```

在 `prompts/narrator.md` 中写清玩家是旅店主人、故事从什么时间开始、采用什么人称，以及人物和叙事的主要特点。平台负责工具用法、记忆维护和篇幅控制，作品指令着重描述本作的内容。

## 选择开场与组织设定

希望每次开局显示同一段正文时，编写静态开场，将清单中的开场设为 `mode: static` 并填写 `file: prompts/openings/arrival.md`。文件正文支持 Liquid，可用 `{{ state.player.name }}` 引用已经在 `state.yaml` 定义的初始状态。frontmatter 中的 `choices` 提供初始选项。

一部作品可以声明多个开场，每个开场有独立的介绍和初始状态覆盖。第一项为默认开场，首个玩家回合完成前可切换。字段、命令选项与覆盖顺序见[开场格式](../skills/aint-work/references/format.md#开场-openings)。

较长的资料放在 `lore/` 下，按人物、地点或情节组织 Markdown 文件。给每份资料写标题、摘要与阅读时机，模型通过索引按需读取。常驻资料使用 `load: always`。在设定正文里用 `[[id]]` 引用其他资料，例如 `[[old-chen]]`。模型在常驻正文和 `read` 结果里都能看到目标文件的完整路径。在执笔指令、命令模板和生成式开场指引里直接写 `/work/lore/…` 路径。

## 按需要添加功能

| 需要 | 文件与说明 |
| --- | --- |
| 名字、背景等开局设置 | `new_game.fields`，对应 `state.yaml` 中的字段 |
| 记录时间、物品、关系等 | `state.yaml`，每个字段写明类型、默认值和更新时机 |
| 斜杠命令、按钮或输入模式 | `commands/*.md`，正文为发送给模型的输入模板 |
| 显示状态 | `ui/layout.yaml` 与 Liquid 面板模板 |
| 特殊文字样式 | `ui/markup.yaml`，说明标签含义和使用位置 |
| 颜色、字体、背景和版式 | `ui/theme.yaml`、`custom.css` 和素材 |
| 插图、字体或常驻图片 | `assets/` 与 `assets.yaml` |
| 正文结束后补选项 | `features.force_choices: true`，见[选项行为](../skills/aint-work/references/format.md#正文结束后交还选项) |

《第一个故事（示例）》展示最小结构；[《倒悬的街角（示例）》](../examples/works/inverted-stars/)由项目提供的 `aint-work` skill 生成，包含多个开场、状态、面板和命令。两部作品的简介开头均有引用块说明示例用途。测试作品[《雾港来信》](../testdata/works/misty-harbor/)提供图片、标签和掷骰等格式示例。

## 在应用中创作

「创作」列出可编辑的稿件。未生成书架版本时，点稿件可以编辑和试玩，点右侧箭头查看详情。生成书架版本后，玩家也可以在「书架」点封面或书名打开作品。之后继续修改稿件，已有存档仍沿用原版本。

在「创作」中点「创建作品」，输入作品名即可开始写执笔指令。打开已有作品的详情页，点「编辑该作品」。内嵌示例会先提示另存，填写新的作品 ID 后即可编辑副本。Windows 上已链接开发目录的作品直接读写该目录。其他作品的可编辑文件保存在应用数据目录的 `drafts/` 下。

应用会在本机暂存尚未写入文件的编辑。遇到闪退或进程被系统回收，重新打开同一稿件检查恢复内容。主动选择「不保存」会丢弃这份临时副本。换设备前先保存全部文件，然后从「设置 → 存储」导出数据包。外部开发目录请另外备份。

文件树首次打开时只显示根目录。展开状态按作品记在当前设备上。新建文件或文件夹时，在目标目录内直接输入名称，按 Enter 或点击其他位置即可创建。留空或按 Esc 可取消。

拖动文件或文件夹时，蓝色范围标出目标目录。放到文件夹行上会移入该文件夹，放到文件行上会移入该文件所在的目录。指针在折叠的文件夹行上静止一秒会展开它。拖到文件树底部空白处可移回作品根目录。也可在行末菜单中选择「移动到…」。移动后可以在原标签里继续编辑，点「保存」会写入新路径。作品文件中引用旧路径的位置需要自行更新。

每个打开的文件都有独立标签，小圆点表示有未保存的改动。点「保存」或按 Ctrl/Cmd + S 写入当前文件，即使稿件还有格式错误也能保存。关掉有改动的标签时可以保存、放弃或取消。退出编辑器时可以一次保存全部改动，或放弃后按磁盘内容重新打开。点底栏的错误和警告计数查看问题，点选一项打开对应文件。「写法提示」打开当前文件的字段说明，也可通过「参考章节」查阅其他文件的写法，按 Esc 可回到原编辑位置。补全列表打开时按 Tab 接受选中项。

「试玩」和「生成书架版本」先检查所有标签中的内容。有错误时展开问题列表；通过且有未保存的文件时，列出这些文件，确认后才写入，取消可继续编辑。「试玩」按当前稿开局，相同内容再次进入时接最近一次试玩。「试玩记录」可以只查看已有正文，也可以选择「继续试玩」，用原进度验证新的执笔指令。试玩进度单独列在编辑器内。顶栏的「生成书架版本」把通过校验的文件存入书架，可在详情页开局或导出。

## 试玩与检查

1. 运行 `aint work validate <作品目录>`，按报告处理错误与警告。
2. 运行 `aint work prompt <作品目录> --opening <开场ID>`，检查模型收到的指令、资料索引与工具。多开场作品逐个检查。
3. 在 Windows 书架「导入作品 → 开发目录」选择本机作品文件夹。保存文件后自动校验，通过后更新作品，失败时保留上次有效内容并显示报告。手机端可直接用内置编辑器试玩。
4. 新建存档检查开场、表单和面板，再试玩选项、自由输入与作品命令。阅读页「调试」可查看模型请求、工具、状态和记忆。

校验报告按文件列出结构、引用与模板语法问题。即使作品清单无法解析，仍可查看状态定义、界面模板等文件中能够独立确定的问题。修好状态定义后再检查开场状态覆盖和表单字段引用。模板中的过滤器、状态字段、实际渲染，以及正文中的素材路径还需要在试玩时核对，见[校验覆盖](../skills/aint-work/references/format.md#校验覆盖)。编辑器补全配置见 [Schema 说明](../schemas/README.md)。

## 打包与更新

```bash
aint work pack my-story -o my-story.zip
```

输出路径放在作品目录之外，且使用尚不存在的文件名。打包会先校验，再按固定顺序生成 zip。玩家可以从书架导入 zip、公开 GitHub 仓库或 HTTPS 下载链接，桌面端还支持文件夹。作品 README 面向玩家介绍故事、身份、命令和面板。

更新已分发的作品时，保持作品、开场、文档和状态字段的 ID 稳定，递增 `version` 并填写 `changelog`。新状态字段提供默认值。玩家在版本页导入新版本，并在存档菜单选择升级；升级会先整理旧进度，再迁移状态，旧分支保留。开发目录直接重载当前开发版本。

将编辑器配置、草稿和制作记录写入 `.aintignore`。作者署名与许可证写进清单，第三方素材的来源与许可随作品附上。

## 使用 AI 创作技能

在 Windows 版 AINT 打开「设置 → 创作技能」，选择一个位置，点击「安装」。点击助手名称旁的命令可复制，在助手里输入该命令，再描述题材、玩家身份、文风和玩法。若助手没有发现新技能，重新加载技能或重启助手。

| 安装位置与官方说明 | 默认用户目录 | 手动调用 |
| --- | --- | --- |
| [Claude Code](https://code.claude.com/docs/en/skills) | `~/.claude/skills/aint-work` | `/aint-work` |
| [Codex 专用目录](https://github.com/openai/skills/blob/main/skills/.system/skill-installer/SKILL.md) | `~/.codex/skills/aint-work` | `$aint-work` |
| [OpenCode](https://opencode.ai/docs/skills/) | `~/.config/opencode/skills/aint-work` | `@aint-work` |
| [Pi](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/configuration.md) | `~/.pi/agent/skills/aint-work` | [`/skill:aint-work`](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/skills.md) |
| [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/subsystems/skills.md) | [`~/.dsh/skills/aint-work`](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/util/home-paths/README.md) | `/aint-work` |
| [通用全局目录](https://learn.chatgpt.com/docs/build-skills) | `~/.agents/skills/aint-work` | 按所用助手的方式调用 |

`~` 表示当前用户的主目录。若助手用了自定义配置目录，启动 AINT 时也要能读到相同的环境变量。AINT 识别 `CLAUDE_CONFIG_DIR`、`CODEX_HOME`、`OPENCODE_CONFIG_DIR`、`XDG_CONFIG_HOME`、`PI_CODING_AGENT_DIR` 和 `DSH_HOME`，操作前可在界面核对实际路径。

Codex 专用目录采用 OpenAI 官方安装器的默认位置。Codex 也支持通用全局目录，Pi、OpenCode 和 DeepSeek Harness 等助手可能共用它。若助手已找到技能，无需重复安装。卸载通用目录中的副本会影响所有读取它的助手。

**刷新和卸载**　点击「重新检测」只检查本机。安装和刷新优先使用程序旁的 `skills/aint-work`。若文件缺失，或开启「使用 GitHub 最新版」，点击安装或刷新时会从 [AINT 的 main 分支](https://github.com/wahhheee/aint/tree/main/skills/aint-work)获取。下载失败会保留原副本。刷新或卸载手动安装、有本地改动的技能时，确认后会将原目录移到 `skills` 之外。界面会显示备份位置。

也可以手动复制整个 [skills/aint-work](../skills/aint-work/SKILL.md) 目录，保留 `references/` 和 [`agents/openai.yaml`](../skills/aint-work/agents/openai.yaml)。技能文件声明 `disable-model-invocation: true`，Codex 策略设置 `allow_implicit_invocation: false`。请使用支持这些设置的助手版本。

[写作说明](../skills/aint-work/references/writing.md)涵盖执笔指令、开场、设定与命令文本；[设计说明](../skills/aint-work/references/design.md)涵盖状态、面板、视角与素材。技能与创作者文档共用同一份格式参考。
