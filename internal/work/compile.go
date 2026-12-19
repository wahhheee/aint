package work

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/goccy/go-yaml"

	"github.com/wahhheee/aint/internal/markup"
	"github.com/wahhheee/aint/internal/media"
	"github.com/wahhheee/aint/internal/state"
	"github.com/wahhheee/aint/internal/store"
	"github.com/wahhheee/aint/internal/vfs"
)

var (
	reWorkID   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{2,63}$`)
	reDocID    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	reTagName  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	reCmdName  = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,24}$`)
	reSemver   = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	reYAMLLine = regexp.MustCompile(`^\[(\d+):\d+\]`)
)

// Compile 把文件集编译为 Model 并给出校验报告。
//
// 报告有 error 时仍尽量返回 Model（开发目录需要展示"哪里错了"），调用方据 Report.HasErrors 决定是否接受。
// 编译是纯函数：不读写数据库与磁盘，便于测试与 `aint work validate`。
func Compile(fs *FileSet) (*Model, *Report) {
	c := &compiler{
		fs:            fs,
		r:             &Report{Issues: []Issue{}},
		m:             &Model{Files: map[string]FileRef{}, State: &state.Schema{Fields: map[string]*state.Field{}}},
		uiUses:        map[string][]string{},
		retiredAssets: map[string]bool{},
	}
	for _, p := range fs.Paths() {
		data, _ := fs.Get(p)
		c.m.Files[p] = FileRef{Blob: store.HashBytes(data), Size: len(data)}
	}
	c.m.TreeHash = fs.TreeHash()

	c.lfsPointers() // 放在清单之前：work.yaml 本身是指针文件时，"指针文件"比"YAML 解析失败"更能说明问题
	c.encodings()
	manifestReady := c.manifest()
	c.stateReady = c.stateSchema()
	if manifestReady {
		c.m.WorkID = c.m.Manifest.ID
		c.prompts()
		c.openings()
	}
	c.lore()
	c.commands()
	c.markup()
	c.layout()
	c.assets()
	c.memoryTemplates()
	c.templates()
	c.crossRefs()
	c.pinnedImages()
	c.theme()
	c.uiAssetConflicts()
	c.tagDarkColors()
	// 前缀 token 估算需要组装提示词，由上层在编译之后补充（Analyzer，见 contextx.Analyze）。
	return c.m, c.r
}

type compiler struct {
	fs *FileSet
	m  *Model
	r  *Report

	retiredAssets  map[string]bool     // 旧音频的 ID 与路径，仅用于忽略 custom.css 中已有的引用。
	stateReady     bool                // 状态定义可用于检查开场覆盖和表单引用。
	darkBackground string              // 主题的深色背景（样式标签的深色颜色据此计算）；没有时为平台的纯黑
	uiUses         map[string][]string // 只给界面用的素材路径 → 引用处（如 work.yaml 的 cover），用于 W-UI-ASSET
}

// yamlError 把 YAML 解析错误转成报告条目，尽量带上行号。
func (c *compiler) yamlError(file string, lineOffset int, err error) {
	line := 0
	msg := err.Error()
	if sub := reYAMLLine.FindStringSubmatch(msg); sub != nil {
		n, _ := strconv.Atoi(sub[1])
		line = n + lineOffset
	}
	hint := "检查缩进、冒号与引号"
	switch file {
	case "state.yaml":
		hint += "；修好后会继续检查开场和表单的状态引用"
	case "work.yaml":
		hint += "；修好后会继续检查清单引用的文件和开场"
	}
	c.r.Errorf(CodeParse, file, line, hint, "YAML 解析失败：%s", firstLine(msg))
}

// decode 解码 YAML，并用严格模式再解一次以发现未知字段（W-UNKNOWN-FIELD：保留但不使用）。
func (c *compiler) decode(file string, lineOffset int, data []byte, v any, fresh func() any) bool {
	if err := yaml.Unmarshal(data, v); err != nil {
		c.yamlError(file, lineOffset, err)
		return false
	}
	if fresh != nil {
		if err := yaml.UnmarshalWithOptions(data, fresh(), yaml.DisallowUnknownField()); err != nil {
			c.r.Warnf(CodeUnknownField, file, 0, "可能是拼写错误，或是新版本才支持的字段", "未知字段：%s", firstLine(err.Error()))
		}
	}
	return true
}

// lfsPointer 是 Git LFS 指针文件的特征（https://github.com/git-lfs/git-lfs/blob/main/docs/spec.md）：
// 小于 1024 字节，以 version 行开头，含 sha256 oid。
var (
	lfsVersion = []byte("version https://git-lfs.github.com/spec/")
	lfsOID     = []byte("\noid sha256:")
)

func isLFSPointer(b []byte) bool {
	return len(b) < 1024 && bytes.HasPrefix(b, lfsVersion) && bytes.Contains(b, lfsOID)
}

// lfsPointers 报告 Git LFS 指针文件（E-LFS）。GitHub 的源码归档等只含指针、不含实际内容，作品无法使用。
// 检查全部文件而不只是素材：LFS 可以管理任何文件。
func (c *compiler) lfsPointers() {
	for _, p := range c.fs.Paths() {
		if data, _ := c.fs.Get(p); isLFSPointer(data) {
			c.r.Errorf(CodeLFS, p, 0, "作者需要先 git lfs pull 取回实际文件再打包；玩家可以改用作者发布的 zip 包",
				"这是 Git LFS 指针文件，不是文件的实际内容")
		}
	}
}

// textExts 是作品中的文本文件（检查编码）。
var textExts = map[string]bool{".md": true, ".yaml": true, ".yml": true, ".liquid": true, ".css": true, ".txt": true}

// encodings 检查文本文件的编码（W-ENCODING）：规范要求 UTF-8 无 BOM。带 BOM 的文件照常读取（BOM 被忽略）。
func (c *compiler) encodings() {
	for _, p := range c.fs.Paths() {
		if !textExts[strings.ToLower(path.Ext(p))] {
			continue
		}
		data, _ := c.fs.Get(p)
		switch {
		case !utf8.Valid(data):
			c.r.Warnf(CodeEncoding, p, 0, "用 UTF-8 编码保存", "文件不是 UTF-8 编码，内容可能显示为乱码")
		case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
			c.r.Warnf(CodeEncoding, p, 0, "保存为“UTF-8（无 BOM）”", "文件开头带有 BOM，已忽略")
		}
	}
}

// manifest 返回清单能否解码。字段取值错误仍可与其他文件一起检查。
func (c *compiler) manifest() bool {
	const file = "work.yaml"
	data, ok := c.fs.Get(file)
	if !ok {
		c.r.Errorf(CodeManifest, file, 0, "作品根目录需要一个 work.yaml", "缺少 work.yaml")
		return false
	}
	if isLFSPointer(data) {
		return false // 已报告 E-LFS；再报 YAML 解析失败只会让人困惑
	}
	manifest := defaultManifest()
	if !c.decode(file, 0, data, &manifest, func() any { m := defaultManifest(); return &m }) {
		return false
	}
	c.m.Manifest = manifest
	mf := &c.m.Manifest
	if mf.Format != 1 {
		c.r.Errorf(CodeManifest, file, 0, "目前只支持 format: 1", "format 应为 1，实际为 %d", mf.Format)
	}
	if !reWorkID.MatchString(mf.ID) {
		c.r.Errorf(CodeManifest, file, 0, "建议写成“作者.作品名”，如 someone.first-story",
			"作品 id 不合法：%q（小写字母、数字、点与连字符，3–64 字符）", mf.ID)
	}
	if !reSemver.MatchString(mf.Version) {
		c.r.Errorf(CodeManifest, file, 0, "如 0.1.0", "version 应为 semver 格式，实际为 %q", mf.Version)
	}
	if strings.TrimSpace(mf.Title) == "" {
		c.r.Errorf(CodeManifest, file, 0, "", "缺少 title")
	}
	if mf.Engine != "" {
		ok, err := acceptsEngine(mf.Engine)
		switch {
		case err != nil:
			c.r.Errorf(CodeEngine, file, 0, `写法如 ">=3.0 <4.0" 或 "^3.0"`, "engine 范围不合法：%v", err)
		case !ok:
			c.r.Errorf(CodeEngine, file, 0, "请升级 AINT，或调整 engine 范围",
				"作品需要的能力版本为 %s，当前程序为 %s", mf.Engine, EngineVersion)
		}
	}
	return true
}

func (c *compiler) prompts() {
	mf := &c.m.Manifest
	if b, ok := c.fs.Get(mf.Narrator.Instructions); ok {
		c.m.Narrator = strings.TrimSpace(string(b))
	} else if mf.Narrator.Instructions != "prompts/narrator.md" {
		c.r.Errorf(CodeRef, "work.yaml", 0, "", "narrator.instructions 指向的文件不存在：%s", mf.Narrator.Instructions)
	}

	if b, ok := c.fs.Get("prompts/memory.md"); ok {
		c.m.MemoryGuide = strings.TrimSpace(string(b))
	}
	if b, ok := c.fs.Get("prompts/compaction.md"); ok {
		c.m.CompactionGuide = strings.TrimSpace(string(b))
	}
	if b, ok := c.fs.Get("README.md"); ok {
		c.m.Readme = string(b)
	}
}

func (c *compiler) stateSchema() bool {
	data, ok := c.fs.Get("state.yaml")
	if !ok {
		return true
	}
	s, err := state.ParseSchema(data)
	var syntax *state.SyntaxError
	if errors.As(err, &syntax) {
		c.yamlError("state.yaml", 0, syntax.Err)
		return false
	}
	if err != nil {
		c.stateError(err)
		return false
	}
	c.m.State = s
	for _, u := range s.Unknown {
		const hint = "可能是拼写错误，或是新版本才支持的字段；字段定义可用 type、default、desc、items、values、fields"
		if u.Field == "" {
			c.r.Warnf(CodeUnknownField, "state.yaml", 0, "顶层只有 fields", "未知字段：%s", u.Key)
		} else {
			c.r.Warnf(CodeUnknownField, "state.yaml", 0, hint, "状态字段 %s 的未知字段：%s", u.Field, u.Key)
		}
	}
	for _, name := range s.Order {
		if f := s.Fields[name]; f.Desc == "" && f.Type != state.Object {
			c.r.Warnf(CodeNoDesc, "state.yaml", 0, "写清含义与范围，AI 才会稳定地维护它", "状态字段 %s 缺少 desc", name)
		}
	}
	return true
}

// stateError 将状态解析器汇总的独立字段错误逐条列入报告。
func (c *compiler) stateError(err error) {
	if group, ok := err.(interface{ Unwrap() []error }); ok {
		for _, problem := range group.Unwrap() {
			c.stateError(problem)
		}
		return
	}
	c.r.Errorf(CodeState, "state.yaml", 0, "检查字段定义与默认值；修好后会继续检查开场和表单的状态引用", "%s", err)
}

func (c *compiler) lore() {
	seen := map[string]string{}
	for _, p := range c.fs.Glob("lore", ".md") {
		data, _ := c.fs.Get(p)
		front, body, bodyLine := splitFrontmatter(data)
		var fm docFront
		if front != nil && !c.decode(p, 1, front, &fm, func() any { return &docFront{} }) {
			continue
		}
		base := strings.TrimSuffix(path.Base(p), ".md")
		d := Doc{
			Path: p, ID: fm.ID, Title: fm.Title, Kind: fm.Kind, Aliases: fm.Aliases, Summary: fm.Summary,
			Load: fm.Load, Images: fm.Images, PinImages: fm.PinImages, Display: fm.Display,
			IsIndex: base == "_index", Body: body, bodyLine: bodyLine,
		}
		if d.IsIndex {
			base = path.Base(path.Dir(p))
		}
		if d.ID == "" {
			d.ID = strings.ToLower(base)
		}
		if d.Title == "" {
			d.Title = base
		}
		if d.Load == "" {
			d.Load = c.m.Manifest.Docs.DefaultLoad
		}
		if !d.IsIndex && !reDocID.MatchString(d.ID) {
			c.r.Errorf(CodeName, p, 1, "可在 frontmatter 中用 id 指定，如 id: lin", "文档 ID 不合法：%q", d.ID)
		}
		if prev, dup := seen[d.ID]; dup && !d.IsIndex {
			c.r.Errorf(CodeName, p, 1, "用 frontmatter 的 id 区分", "文档 ID %q 与 %s 重复", d.ID, prev)
		}
		seen[d.ID] = p
		c.m.Docs = append(c.m.Docs, d)
	}
}

func (c *compiler) commands() {
	for _, p := range c.fs.Glob("commands", ".md") {
		if path.Dir(p) != "commands" {
			continue // 一个命令一个文件，不递归子目录
		}
		name := strings.TrimSuffix(path.Base(p), ".md")
		if !reCmdName.MatchString(name) {
			c.r.Errorf(CodeName, p, 0, "命令名取文件名：字母（含中文）、数字、_、-，1–24 字符", "命令名不合法：%q", name)
			continue
		}
		if slices.Contains(BuiltinCommands, name) {
			c.r.Errorf(CodeName, p, 0, "换一个文件名", "命令 /%s 与内置命令重名", name)
			continue
		}
		data, _ := c.fs.Get(p)
		front, body, _ := splitFrontmatter(data)
		var fm cmdFront
		if front != nil && !c.decode(p, 1, front, &fm, func() any { return &cmdFront{} }) {
			continue
		}
		cmd := Command{
			Name: name, Title: fm.Title, Description: fm.Description, Args: fm.Args, Present: fm.Present,
			ModeLabel: fm.ModeLabel, ModeStyle: fm.ModeStyle, Icon: fm.Icon, Confirm: fm.Confirm,
			AIVisible: fm.AIVisible == nil || *fm.AIVisible, Template: strings.TrimSpace(body),
		}
		if cmd.Title == "" {
			cmd.Title = name
		}
		if len(cmd.Present) == 0 {
			cmd.Present = []string{"slash"} // 未写 present 时默认斜杠命令（D-25）
		}
		if cmd.Description == "" {
			c.r.Warnf(CodeNoDesc, p, 1, "description 同时给玩家和 AI 看", "命令 /%s 缺少 description", name)
		}
		c.m.Commands = append(c.m.Commands, cmd)
	}
	slices.SortFunc(c.m.Commands, func(a, b Command) int { return strings.Compare(a.Name, b.Name) })
}

func (c *compiler) markup() {
	const file = "ui/markup.yaml"
	data, ok := c.fs.Get(file)
	if !ok {
		return
	}

	var doc struct {
		Tags map[string]tagRaw `yaml:"tags"`
	}
	if !c.decode(file, 0, data, &doc, nil) {
		return
	}
	for name, t := range doc.Tags {
		switch {
		case !reTagName.MatchString(name):
			c.r.Errorf(CodeName, file, 0, "小写字母开头，可含数字与连字符", "标签名不合法：%q", name)
			continue
		case markup.RetiredTag(name):
			c.r.Errorf(CodeName, file, 0, "换一个名字", "标签 <%s> 已停用，此名称保留给历史正文", name)
			continue
		case slices.Contains(BuiltinTags, name):
			c.r.Errorf(CodeName, file, 0, "换一个名字", "标签 <%s> 与内置标签重名", name)
			continue
		}
		if t.Description == "" {
			c.r.Warnf(CodeNoDesc, file, 0, "description 告诉 AI 这个标签表示什么、什么时候用", "标签 <%s> 缺少 description", name)
		}
		c.m.Tags = append(c.m.Tags, TagDef{
			Name: name, Description: t.Description, Style: t.Style, Icon: t.Icon, Class: t.Class, Tooltip: t.Tooltip,
		})
	}
	slices.SortFunc(c.m.Tags, func(a, b TagDef) int { return strings.Compare(a.Name, b.Name) })
}

// tagDarkColors 为没有写 dark_color 的样式标签计算深色模式颜色（与深色背景的对比度至少 4.5）。
func (c *compiler) tagDarkColors() {
	bg := c.darkBackground
	if bg == "" {
		bg = platformDarkBackground
	}
	for i := range c.m.Tags {
		s := &c.m.Tags[i].Style
		if s.Color != "" && s.DarkColor == "" {
			s.DarkColor = autoDarkColor(s.Color, bg)
		}
	}
}

func (c *compiler) layout() {
	const file = "ui/layout.yaml"
	data, ok := c.fs.Get(file)
	if !ok {
		return
	}
	if !c.decode(file, 0, data, &c.m.Layout, func() any { return &Layout{} }) {
		return
	}
	for i := range c.m.Layout.Panels {
		p := &c.m.Layout.Panels[i]
		if p.Format == "" {
			p.Format = "markdown"
		}
		if !slices.Contains([]string{"sidebar", "topbar", "drawer", "float"}, p.Place) {
			c.r.Errorf(CodeManifest, file, 0, "可选 sidebar、topbar、drawer、float", "面板 %s 的 place 不合法：%q", p.ID, p.Place)
		}
		if src, ok := c.fs.Get(p.Template); ok {
			p.Source = string(src)
		} else {
			c.r.Errorf(CodeRef, file, 0, "", "面板 %s 的模板不存在：%s", p.ID, p.Template)
		}
	}
	slices.SortStableFunc(c.m.Layout.Panels, func(a, b PanelDef) int { return a.Order - b.Order })
}

// assetKinds 是支持的素材格式。
var assetKinds = map[string]string{
	".png": "image", ".jpg": "image", ".jpeg": "image", ".webp": "image", ".gif": "image",
	".woff2": "font",
}

// memoryTemplates 检查记忆初始模板（memory/，复制到每个新存档的 /memory）：与 AI 写记忆的约束相同（E-NAME），
// 否则 AI 之后无法修改这些文件。
func (c *compiler) memoryTemplates() {
	total := 0
	for _, p := range c.fs.Paths() {
		rest, ok := strings.CutPrefix(p, "memory/")
		if !ok {
			continue
		}
		if err := vfs.Writable("/memory/" + rest); err != nil {
			c.r.Errorf(CodeName, p, 0, "记忆模板与 AI 写的记忆遵守同样的约束", "记忆模板不合规：%v", err)
		}
		data, _ := c.fs.Get(p)
		if len(data) > vfs.MaxMemoryFile {
			c.r.Errorf(CodeName, p, 0, "拆成几个小文件", "记忆模板超过 %d KiB", vfs.MaxMemoryFile>>10)
		}
		total += len(data)
	}
	if total > vfs.MaxMemoryTotal {
		c.r.Errorf(CodeName, "memory", 0, "精简初始记忆", "记忆模板合计超过 %d MiB", vfs.MaxMemoryTotal>>20)
	}
}

func assetID(p, declared string) string {
	if declared != "" {
		return declared
	}
	return strings.ToLower(strings.TrimSuffix(path.Base(p), path.Ext(p)))
}

func (c *compiler) assets() {
	byPath := map[string]meta{}
	if data, ok := c.fs.Get("assets.yaml"); ok {
		var list []meta
		if c.decode("assets.yaml", 0, data, &list, func() any { return &[]meta{} }) {
			for _, m := range list {
				if !c.fs.Has(m.Path) {
					c.r.Errorf(CodeRef, "assets.yaml", 0, "", "素材文件不存在：%s", m.Path)
					continue
				}
				byPath[m.Path] = m
			}
		}
	}
	seen := map[string]string{}
	for _, p := range c.fs.Paths() {
		if !strings.HasPrefix(p, "assets/") {
			continue
		}
		ext := strings.ToLower(path.Ext(p))
		m := byPath[p]
		m.ID = assetID(p, m.ID)
		switch ext {
		case ".mp3", ".ogg", ".m4a":
			c.retiredAssets[p], c.retiredAssets[m.ID] = true, true
			c.r.Warnf(CodeRetiredAsset, p, 0, "可以从作品目录和 assets.yaml 中移除此素材", "音频播放已停用，原文件只随作品保存和导出")
			continue
		}
		kind, ok := assetKinds[ext]
		if !ok {
			c.r.Warnf(CodeAsset, p, 0, "支持 png、jpg、webp、gif、woff2", "不支持的素材格式，已忽略")
			continue
		}
		if m.Role == "bgm" || m.Role == "sfx" {
			c.r.Warnf(CodeRetiredAsset, p, 0, "在 assets.yaml 中更新 role", "已停用素材角色 %s，按文件类型使用默认角色", m.Role)
			m.Role = ""
		}
		a := Asset{ID: m.ID, Path: p, Kind: kind, Role: m.Role, Description: m.Description, Pin: m.Pin, Blob: c.m.Files[p].Blob}
		data, _ := c.fs.Get(p)
		switch {
		case isLFSPointer(data): // 已报告 E-LFS
			continue
		case kind == "image":
			info, err := media.Probe(data)
			if err != nil {
				c.r.Errorf(CodeAsset, p, 0, "确认文件完整、扩展名与实际格式一致（支持 png、jpg、webp、gif）", "图片无法解码")
				continue
			}
			a.Width, a.Height = info.Width, info.Height
		case kind == "font" && !bytes.HasPrefix(data, []byte("wOF2")):
			c.r.Errorf(CodeAsset, p, 0, "确认文件完整、扩展名与实际格式一致（字体支持 woff2）", "文件内容与扩展名 %s 不符", ext)
			continue
		}
		if a.Role == "" {
			a.Role = map[string]string{"image": "reference", "font": "font"}[kind]
		}
		if prev, dup := seen[a.ID]; dup {
			c.r.Errorf(CodeName, p, 0, "在 assets.yaml 中为其中一个指定 id", "素材 ID %q 与 %s 重复", a.ID, prev)
			continue
		}
		seen[a.ID] = p
		c.m.Assets = append(c.m.Assets, a)
	}
	slices.SortFunc(c.m.Assets, func(a, b Asset) int { return strings.Compare(a.ID, b.ID) })
}

func (c *compiler) crossRefs() {
	for _, f := range c.m.Manifest.NewGame.Fields {
		if c.stateReady && !c.statePathExists(f.Key) {
			c.r.Errorf(CodeRef, "work.yaml", 0, "开局表单写入的字段需要先在 state.yaml 中定义",
				"开局表单字段 %s 在状态定义中不存在", f.Key)
		}
	}
	for _, name := range c.m.Layout.CommandBar {
		i := slices.IndexFunc(c.m.Commands, func(cmd Command) bool { return cmd.Name == name })
		if i < 0 {
			c.r.Errorf(CodeRef, "ui/layout.yaml", 0, "", "command_bar 引用了不存在的命令：%s", name)
		} else if !c.m.Commands[i].HasPresent("button") {
			c.r.Warnf(CodeRef, "ui/layout.yaml", 0, "在命令的 present 中加入 button", "命令 /%s 出现在 command_bar 中，但 present 不含 button", name)
		}
	}
	if cover := c.m.Manifest.Cover; cover != "" {
		if a, ok := c.m.Asset(cover); !ok || a.Kind != "image" {
			c.r.Errorf(CodeRef, "work.yaml", 0, "", "封面素材不存在：%s", cover)
		} else {
			c.markUIOnly(a, "work.yaml 的 cover")
		}
	}
	c.openingCommands()
	c.checkDocLinks()
	for _, d := range c.m.Docs {
		for _, ref := range d.Images {
			if a, ok := c.m.Asset(ref); !ok || a.Kind != "image" {
				c.r.Errorf(CodeRef, d.Path, 1, "写素材 ID 或 assets/ 下的路径", "images 引用的图片不存在：%s", ref)
			}
		}
		if ref := d.Display.Avatar; ref != "" {
			if a, ok := c.m.Asset(ref); !ok || a.Kind != "image" {
				c.r.Errorf(CodeRef, d.Path, 1, "写素材 ID 或 assets/ 下的路径", "display.avatar 引用的图片不存在：%s", ref)
			}
		}
	}
}

// 常驻图片的建议上限：张数与发送给模型的长边。
const (
	maxPinnedImages = 3
	pinnedImageEdge = 1568
)

// pinnedImages 检查常驻图片（W-PIN-IMAGE）：它们每回合都随常驻部分发送，张数多或尺寸大都会增加每回合的成本。
func (c *compiler) pinnedImages() {
	pins := c.m.PinnedImages()
	if len(pins) > maxPinnedImages {
		c.r.Warnf(CodePinImage, "assets.yaml", 0, "只把每回合都需要看到的图片设为常驻，其余让 AI 需要时用 read 查看",
			"常驻图片有 %d 张（建议不超过 %d 张）", len(pins), maxPinnedImages)
	}
	for _, a := range pins {
		if max(a.Width, a.Height) > pinnedImageEdge {
			c.r.Warnf(CodePinImage, a.Path, 0, fmt.Sprintf("发送前会缩放到长边 %d px；预先缩小可以减少导入体积", pinnedImageEdge),
				"常驻图片尺寸较大（%d×%d）", a.Width, a.Height)
		}
	}
}

// markUIOnly 把素材标为只给界面用（见 Model.UIOnly），use 记录引用处。
func (c *compiler) markUIOnly(a Asset, use string) {
	if c.m.uiAssets == nil {
		c.m.uiAssets = map[string]bool{}
	}
	c.m.uiAssets[a.Path] = true
	c.uiUses[a.Path] = append(c.uiUses[a.Path], use)
}

// uiAssetConflicts 检查只给界面用的素材是否同时被故事引用（W-UI-ASSET）：素材标为 role: background 或 cg，
// 或被设定文档的 images 引用。这类素材不出现在 AI 的素材索引中，<scene>、<cg> 可能因此不会启用。
func (c *compiler) uiAssetConflicts() {
	for _, a := range c.m.Assets {
		uses := c.uiUses[a.Path]
		if len(uses) == 0 {
			continue
		}
		var story []string
		if a.Role == "background" || a.Role == "cg" {
			story = append(story, "在 assets.yaml 中标为 role: "+a.Role)
		}
		for _, d := range c.m.Docs {
			if slices.ContainsFunc(d.Images, func(ref string) bool { b, ok := c.m.Asset(ref); return ok && b.Path == a.Path }) {
				story = append(story, "被 "+d.Path+" 的 images 引用")
			}
		}
		if len(story) > 0 {
			c.r.Warnf(CodeUIAsset, a.Path, 0, "需要 AI 使用这张图片（<scene>、<cg> 或查看）时，为界面另存一份文件",
				"这张图片用作 %s，只给界面用，不会进入 AI 的素材索引；它同时%s", strings.Join(uses, " 与 "), strings.Join(story, "、"))
		}
	}
}

func (c *compiler) statePathExists(p string) bool {
	parts := strings.Split(p, ".")
	fields, order := c.m.State.Fields, c.m.State.Order
	for i, part := range parts {
		if !slices.Contains(order, part) {
			return false
		}
		f := fields[part]
		if i == len(parts)-1 {
			return true
		}
		if f.Type != state.Object {
			return false
		}
		fields, order = f.Fields, f.Order
	}
	return false
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
