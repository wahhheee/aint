<h1 align="center"><img src="web/public/favicon.svg" width="64" height="64" alt="" align="middle"> AINT</h1>

<p align="center"><strong><a href="https://www.bilibili.com/video/BV1GRxF6dEd5">介绍视频</a> · <a href="https://www.bilibili.com/video/BV1Bd4A61EQV">AINT 格式作品创作指南</a></strong></p>

<p align="center">AINT Is Not Tavern，也读作 <i>Agentic Interactive Narrative Theatre</i>。</p>

AINT 是一款在本机运行的 AI 互动小说与角色扮演工具。你可以点选故事给出的选项，也可以直接写下想说的话、想做的事。模型会根据作品设定和当前存档续写。想试试另一种选择时，可以回到之前的回合，保留两个分支。

## 第一次游玩

1. 在[发布页](https://github.com/wahhheee/aint/releases)选择对应的安装包。Windows 11 x64 解压 `aint-windows-x64.zip`，打开 `AINT` 文件夹并双击 `aint.exe`。Android 12 及以上的 64 位设备直接安装 `aint-android.apk`。两端均在本机运行，无需另开服务。
2. 打开「设置 → 模型」，填写模型服务商的 API 地址和密钥，选一个支持工具调用的模型来生成正文。模型服务商按其规则计费。
3. 回到书架，打开一部内置作品，新建存档并选择开场。作品、设置和存档都保存在本机。

**换设备前先备份。** 在「设置 → 存储」导出 `.aint.zip`，到另一台设备预览并确认替换。存档的作品版本、分支、记忆、图片和已保存的稿件会一起迁移。请在新设备重新填写模型密钥。

如需在浏览器中使用，打开应用的「设置 → 访问与分发 → Web 服务」。默认只开放给本机。共享给其他设备前请先设置[浏览器访问密码](docs/usage.md#访问密码)。本机应用打开时无需登录。

**手里只有旧版 `aint-data` 时**，先退出旧程序。在 Windows 或 Android 的「设置 → 存储 → 导入数据」中选择整个文件夹，或选择直接压缩它得到的普通 ZIP。Android 可在手机上完成[旧版迁移](docs/usage.md#直接导入旧版-aint-data)。

**更新应用**　书架会提醒有新版本，也可从「设置 → 应用更新」检查、下载和安装。包含预发布版。旧版没有这个入口时，Windows 请将新包 `AINT` 文件夹里的内容复制到旧程序所在目录，保留 `aint-data`。Android 请直接覆盖安装。详见[升级说明](docs/usage.md#应用更新)。

## 一个回合是怎么写出来的

AINT 把 Agent 的思路用在了故事续写上。每个回合要查什么、读到什么程度，由模型根据剧情自己判断。作者可以在设定文档的 `summary` 字段里写一句摘要，告诉模型这份资料讲什么、什么时候用得上。比如你问起一个角色的来历，模型可以先看设定索引。如果摘要已经够用，它就直接往下写。要是还缺一段人物经历，它会主动调用工具，打开相应的档案来读。

存档里的记忆也由模型维护。它会根据剧情和作品的记忆约定，判断哪些事值得留下。比如你和角色约好了下次见面的时间，模型可以更新当前分支的笔记，把约定的要点写进记忆索引。以后你再提起这件事，索引里的要点够用就能接着写，缺了细节再翻笔记。通常只有需要核对当时的原话，才会顺着笔记里的回合号去看原文。

## 作品怎么组织

一部作品就是一个文件夹。最简单的作品只需要两个文件。`work.yaml` 写作品信息和开场方式，`prompts/narrator.md` 用普通文字说明玩家扮演谁、故事用什么视角和文风来写。人物、地点和背景设定可以拆成多个 Markdown 文件，放进 `lore/`。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/work-tree-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/work-tree.svg">
  <img src="docs/images/work-tree.svg" alt="作品目录树：作品清单、给玩家的说明、写作和记忆指令、设定、状态、命令、界面、可选的初始笔记和素材。">
</picture>

如果有些事希望模型一直记得，可以在 `prompts/memory.md` 里写清楚，比如哪些人物关系要跟踪、哪些线索要保留、笔记该怎么分类。`prompts/compaction.md` 则用于故事太长、需要整理上下文的时候：你可以指定哪些细节要保留在摘要里。

如果作品要记录物品、关系或任务进度，可以在 `state.yaml` 里定义字段，用 `ui/` 下的 Liquid 模板把它们显示在面板上。打开「创作」就能边写边试玩。也可以用文本编辑器和 Git 管理这些文件，写好后打成 zip 分享。

Windows 用户还可以在「设置 → 创作技能」把 `aint-work` 安装到常用的编程助手。点击助手旁的命令即可复制，粘贴到助手里再描述作品需求。详见[安装位置和手动调用方式](docs/authoring.md#使用-ai-创作技能)。

[创作指南](docs/authoring.md) · [作品格式参考](skills/aint-work/references/format.md) · [AI 创作技能](skills/aint-work/SKILL.md)

## 模型怎么查设定、记住进度

每回合，模型会收到你的输入、作品的写作要求和近期的故事内容。遇到需要核对的细节，它可以通过虚拟文件系统（VFS）列目录、搜索关键词、打开文件。下面是模型在一个回合里能看到的目录。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/reader-vfs-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/reader-vfs.svg">
  <img src="docs/images/reader-vfs.svg" alt="每回合的虚拟文件系统。模型可以读作品设定、按回合查原文、看玩家附图，并在当前分支读写记忆笔记。">
</picture>

### 从作品到存档

游玩时，模型通过 `/work/lore/` 查阅作者写的设定，把需要记住的事写入当前分支的 `/memory/`。其中的 `index.md` 是笔记索引，通常由模型在游玩中创建和更新。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/work-to-save-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/work-to-save.svg">
  <img src="docs/images/work-to-save.svg" alt="模型在写作时查阅作者设定，按记忆约定更新存档笔记。回合保存后，后续回合可以读笔记或检索原文。">
</picture>

如果希望每个新存档一开始就有几份笔记，可以把它们放在作品文件夹的 `memory/` 里。AINT 会在开局时复制一份，之后各个存档分别更新。

故事写长后，AINT 会整理较早的回合，保留摘要和近期原文。若要核对某句对话，模型仍可以在 `/transcript` 里找到当时的玩家输入和正文。回到以前的回合另开分支时，模型接着那个时间点的记忆和状态继续写。

## 参与项目

[贡献指南](CONTRIBUTING.md) · [文档索引](docs/README.md) · [Discord 交流群](https://discord.gg/RM4F8SxfF)

## 许可

运行时代码、文档和技能采用 [Apache-2.0](LICENSE)。随仓库提供的作品各自声明许可，见对应 `work.yaml` 中的 `license` 字段。
