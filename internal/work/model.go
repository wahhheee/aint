package work

import "github.com/wahhheee/aint/internal/state"

// Model 是作品某个版本编译后的只读内存模型。创建后不得修改（多个存档并发读取）。
type Model struct {
	IsPreview bool // 编辑器试玩专用的运行内容。
	WorkID    string
	VersionID string
	TreeHash  string
	IsDev     bool // 来自开发目录（D-37）；阅读页据此默认显示开发者工具（D-31）
	Manifest  Manifest

	Narrator        string    // 执笔指令原文（prompts/narrator.md）
	Openings        []Opening // 与清单顺序一致，第一项为默认开场
	MemoryGuide     string    // prompts/memory.md
	CompactionGuide string    // prompts/compaction.md
	Readme          string    // README.md（只展示给玩家，不发给 AI）

	Docs     []Doc         // lore/ 下的设定文档，按路径排序
	State    *state.Schema // 未定义状态时为空 Schema（Empty() 为真）
	Commands []Command     // 按名称排序
	Tags     []TagDef      // ui/markup.yaml 中的样式标签，按名称排序
	Layout   Layout        // ui/layout.yaml
	Assets   []Asset       // assets/ 下的素材（assets.yaml 补充元数据），按 ID 排序

	// Files 是作品文件索引：路径 → blob 引用（VFS /work 读取、素材服务、记忆模板复制时按需取内容）。
	Files map[string]FileRef
	// Partials 是 ui/ 下的全部 .liquid 模板（路径 → 源码）：渲染作品模板时提供给 {% render %}（tmpl.RenderWith）。
	Partials map[string]string
	// Theme 是作品主题（ui/theme.yaml 与 custom.css）编译后的 CSS 与排版数值；没有主题时为零值。
	Theme Theme

	uiAssets map[string]bool // 只给界面用的素材路径（见 UIOnly）
}

// FileRef 引用作品中的一个文件（内容在 blob 存储中）。
type FileRef struct {
	Blob string `json:"blob"`
	Size int    `json:"size"`
}

// Asset 是一个素材（《03-作品格式规范》第 13 节）。
type Asset struct {
	ID          string `json:"id"`
	Path        string `json:"path"` // 相对作品根，如 assets/bg/harbor-night.webp
	Kind        string `json:"kind"` // image | audio | font
	Role        string `json:"role"` // background | cg | avatar | bgm | sfx | font | reference
	Description string `json:"description,omitzero"`
	Pin         bool   `json:"pin,omitzero"` // 常驻 AI 上下文（多模态，模型能看图时进入 L3）
	Blob        string `json:"blob"`
	Width       int    `json:"width,omitzero"` // 图片尺寸（编译时读取文件头）
	Height      int    `json:"height,omitzero"`
}

// UIOnly 判断素材是否只给界面用：作品封面（work.yaml 的 cover）与主题背景图。它们不出现在 AI 的素材索引中，
// 也不启用 <cg> 等标签。
func (m *Model) UIOnly(a Asset) bool { return m.uiAssets[a.Path] }

// PinnedImages 返回常驻 AI 上下文的图片（L3）：assets.yaml 中 pin: true 的图片（按 ID），
// 再加上 pin_images 文档的关联图片（按文档顺序）；同一张图片只出现一次。
func (m *Model) PinnedImages() []Asset {
	var out []Asset
	seen := map[string]bool{}
	add := func(a Asset) {
		if a.Kind == "image" && !seen[a.Path] {
			seen[a.Path] = true
			out = append(out, a)
		}
	}
	for _, a := range m.Assets {
		if a.Pin {
			add(a)
		}
	}
	for _, d := range m.Docs {
		if !d.PinImages {
			continue
		}
		for _, ref := range d.Images {
			if a, ok := m.Asset(ref); ok {
				add(a)
			}
		}
	}
	return out
}

// DocByPath 按路径（相对作品根，如 lore/characters/lin.md）查找设定文档。
func (m *Model) DocByPath(p string) (Doc, bool) {
	for _, d := range m.Docs {
		if d.Path == p {
			return d, true
		}
	}
	return Doc{}, false
}

// SpeakerName 把 <say who> 的值换成人物名：值是设定文档的 ID 时返回文档标题，否则原样返回。
func (m *Model) SpeakerName(who string) string {
	for _, d := range m.Docs {
		if d.ID == who && d.Title != "" {
			return d.Title
		}
	}
	return who
}

// Asset 按 ID 或路径查找素材（规范：含 / 的引用视为路径）。
func (m *Model) Asset(ref string) (Asset, bool) {
	for _, a := range m.Assets {
		if a.ID == ref || a.Path == ref {
			return a, true
		}
	}
	return Asset{}, false
}

// Opening 是编译后的开场，正文为静态叙事或生成指引。
type Opening struct {
	OpeningConf
	Body    string   `json:"body"` // Liquid 模板，以所选开场的初始状态渲染
	Choices []Choice `json:"choices,omitzero"`
}

// Choice 是开场的初始选项（仅 static 模式）。Command 是选中即执行的命令，如 "/follow 林舟"，
// 与模型给出的选项一致：作品命令、/ooc 或 /continue。
type Choice struct {
	ID      string `yaml:"id" json:"id"`
	Label   string `yaml:"label" json:"label"`
	Detail  string `yaml:"detail" json:"detail,omitzero"`
	Command string `yaml:"command" json:"command,omitzero"`
}

// Doc 是一份设定文档（《03-作品格式规范》第 7 节）。
type Doc struct {
	Path      string     `json:"path"` // 相对作品根，如 lore/characters/lin.md
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Kind      string     `json:"kind,omitzero"`
	Aliases   []string   `json:"aliases,omitzero"`
	Summary   string     `json:"summary,omitzero"`
	Load      string     `json:"load"` // always | index | none
	Images    []string   `json:"images,omitzero"`
	PinImages bool       `json:"pin_images,omitzero"`
	Display   DocDisplay `json:"display,omitzero"`
	IsIndex   bool       `json:"is_index,omitzero"` // 目录摘要 _index.md
	Body      string     `json:"-"`
	bodyLine  int        // 正文在文件中的起始行号（校验报告定位用）
}

type DocDisplay struct {
	Color  string `yaml:"color" json:"color,omitzero"`
	Avatar string `yaml:"avatar" json:"avatar,omitzero"`
}

// Command 是作品命令（《03-作品格式规范》第 9 节）。
type Command struct {
	Name        string       `json:"name"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Args        []CommandArg `json:"args,omitzero"`
	Present     []string     `json:"present"` // slash | mode | button
	ModeLabel   string       `json:"mode_label,omitzero"`
	ModeStyle   string       `json:"mode_style,omitzero"`
	Icon        string       `json:"icon,omitzero"`
	Confirm     string       `json:"confirm,omitzero"`
	AIVisible   bool         `json:"ai_visible"`
	Template    string       `json:"-"` // 发给 AI 的 Liquid 模板
}

type CommandArg struct {
	Name     string   `yaml:"name" json:"name"`
	Hint     string   `yaml:"hint" json:"hint,omitzero"`
	Options  []string `yaml:"options" json:"options,omitzero"`
	Required bool     `yaml:"required" json:"required,omitzero"`
}

// HasPresent 判断命令是否以某种方式呈现。
func (c Command) HasPresent(p string) bool {
	for _, x := range c.Present {
		if x == p {
			return true
		}
	}
	return false
}

// TagDef 是作品样式标签（《03-作品格式规范》第 10 节）。
type TagDef struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Style       TagStyle `json:"style"`
	Icon        string   `json:"icon,omitzero"`
	Class       string   `json:"class,omitzero"`
	Tooltip     string   `json:"tooltip,omitzero"`
}

type TagStyle struct {
	Color         string   `yaml:"color" json:"color,omitzero"`
	DarkColor     string   `yaml:"dark_color" json:"dark_color,omitzero"`
	Background    string   `yaml:"background" json:"background,omitzero"`
	Weight        string   `yaml:"weight" json:"weight,omitzero"`
	Italic        bool     `yaml:"italic" json:"italic,omitzero"`
	Underline     string   `yaml:"underline" json:"underline,omitzero"`
	Size          float64  `yaml:"size" json:"size,omitzero"`
	Font          string   `yaml:"font" json:"font,omitzero"`
	LetterSpacing float64  `yaml:"letter_spacing" json:"letter_spacing,omitzero"`
	Opacity       *float64 `yaml:"opacity" json:"opacity,omitzero"`
	Effect        string   `yaml:"effect" json:"effect,omitzero"`
}

// Layout 是面板布局（《03-作品格式规范》第 11 节）。
type Layout struct {
	Panels     []PanelDef `yaml:"panels" json:"panels,omitzero"`
	CommandBar []string   `yaml:"command_bar" json:"command_bar,omitzero"`
}

type PanelDef struct {
	ID        string `yaml:"id" json:"id"`
	Title     string `yaml:"title" json:"title,omitzero"`
	Place     string `yaml:"place" json:"place"` // sidebar | topbar | drawer | float
	Template  string `yaml:"template" json:"template"`
	Format    string `yaml:"format" json:"format"` // markdown | html
	Order     int    `yaml:"order" json:"order,omitzero"`
	Collapsed bool   `yaml:"collapsed" json:"collapsed,omitzero"`
	Source    string `yaml:"-" json:"-"` // 模板源码（编译时读入）
}

// 保留名（《03-作品格式规范》第 4 节）。
var (
	BuiltinCommands = []string{"ooc", "continue", "compact", "help", "rewrite", "choices"}
	BuiltinTags     = []string{"scene", "cg", "say", "bgm", "sfx", "pause", "fx", "aside", "act", "ooc"}
)
