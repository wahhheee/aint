// Package transfer 定义桌面、手机与离线工具共用的可移植数据包。
// 格式独立于 SQLite 文件版本。输入不包含 DDL、文件系统目标路径或外部密钥引用。
package transfer

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/pkg/zipx"
	"github.com/wahhheee/aint/internal/work"
)

const (
	Version     = 1
	MaxArchive  = 8 << 30
	MaxFileSize = MaxArchive + 64<<20
	maxEntries  = 200_000
	maxManifest = 16 << 20
	maxRow      = 32 << 20
	maxBlob     = 128 << 20
)

type Summary struct {
	Keys          Credentials `json:"-"`
	InvalidKeys   bool        `json:"invalid_keys,omitzero"`
	CreatedAt     int64       `json:"created_at"`
	ExpandedBytes uint64      `json:"expanded_bytes"`
	Works         int         `json:"works"`
	Saves         int         `json:"saves"`
	Nodes         int         `json:"nodes"`
	Drafts        int         `json:"drafts"`
	Providers     int         `json:"providers"`
}

type manifest struct {
	Format    string            `json:"format"`
	Version   int               `json:"version"`
	CreatedAt int64             `json:"created_at"`
	Tables    map[string]digest `json:"tables"`
	Drafts    []draft           `json:"drafts"`
}

type digest struct {
	Rows   int    `json:"rows"`
	SHA256 string `json:"sha256"`
}

type draft struct {
	WorkID  string            `json:"work_id"`
	Entries []work.DraftEntry `json:"entries"`
	SHA256  string            `json:"sha256,omitzero"`
}

// 先写作品 ID 和按清单顺序排列的路径（目录加 /），各以 NUL 结束。
// 再按同一顺序追加各文件的原始 32 字节摘要，避免把整个稿件读入内存。
func (d draft) hasher() hash.Hash {
	h := sha256.New()
	h.Write([]byte(d.WorkID + "\x00"))
	for _, e := range d.Entries {
		h.Write([]byte(e.Path))
		if e.Directory {
			h.Write([]byte{'/'})
		}
		h.Write([]byte{0})
	}
	return h
}

func hashDraftFile(h hash.Hash, data []byte) {
	sum := sha256.Sum256(data)
	h.Write(sum[:])
}

// 文件中的一行对应一组列。只在这里声明列名与顺序，导入不执行来自压缩包的 SQL。
// v1 的表按外键依赖排序。后续结构变化时保留 v1 解码器，缺失的新字段由本机迁移规则补齐。
type table struct {
	name    string
	columns string
}

var tables = []table{
	{"blobs", "hash,size,mime,created_at"},
	{"works", "id,title,latest_version_id,created_at,updated_at"},
	{"work_versions", "id,work_id,version,tree_hash,is_dev,source,manifest,report,imported_at"},
	{"work_files", "version_id,path,blob_hash,size"},
	{"saves", "id,work_id,work_version_id,title,title_source,title_node,forked_from,head_node_id,opening_id,opening_locked,initial_form,settings,created_at,updated_at,last_played_at"},
	{"nodes", "id,save_id,parent_id,depth,kind,status,turn_no,input,messages,display,epoch_block,keep_from,state_hash,memory_hash,work_version_id,notes,usage,meta,created_at"},
	{"transcript_fts", "text,node_id,save_id"},
	{"uploads", "hash,mime,width,height,size,created_at"},
	{"providers", "id,name,protocol,base_url,headers,options,price_multiplier,created_at"},
	{"models", "id,provider_id,model,display_name,context_window,max_output,caps,price,defaults"},
	{"usage_log", "id,save_id,node_id,call_kind,model_id,input_uncached,cache_read,cache_write,output,reasoning,cost_micros,currency,latency_ms,stop,created_at"},
	{"settings", "key,value"},
	{"trial_saves", "save_id,tree_hash"},
}

func (t table) entry() string { return "tables/" + t.name + ".jsonl" }

func (t table) selectRows() string {
	cols := t.columns
	switch t.name {
	case "work_versions":
		cols = strings.Replace(cols, ",source,", ",json_remove(source,'$.path'),", 1)
	case "settings":
		cols = "key,CASE key WHEN 'app' THEN json_remove(value,'$.listen') ELSE value END"
	}
	return "SELECT " + cols + " FROM " + t.name
}

func (t table) insert() string {
	cols := t.columns
	if t.name == "providers" {
		cols += ",secret_ref"
	}
	return "INSERT INTO " + t.name + " (" + cols + ") VALUES (" + strings.Repeat("?,", strings.Count(cols, ",")) + "?)"
}

func blobName(hash string) string             { return "blobs/" + strings.TrimPrefix(hash, "sha256:") }
func draftName(index int, path string) string { return fmt.Sprintf("drafts/%d/%s", index, path) }

type archive struct {
	*zip.Reader
	io.Closer
	manifest
	files    map[string]*zip.File
	expanded uint64
}

func (a *archive) read(name string, limit int64) ([]byte, error) {
	f := a.files[name]
	if f == nil || limit < 0 || f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("数据包缺少文件或文件过大：%s", name)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(io.LimitReader(r, limit+1))
}

func openZIP(path string) (*archive, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > MaxFileSize {
		_ = file.Close()
		return nil, errors.New("数据包过大或不是普通文件")
	}
	if n, ok := zipx.EntryCount(file, stat.Size()); ok && n > maxEntries {
		_ = file.Close()
		return nil, errors.New("数据包条目过多")
	}
	r, err := zip.NewReader(file, stat.Size())
	if err != nil {
		_ = file.Close()
		return nil, errors.New("无法打开 ZIP，请选择完整的 .aint.zip 数据包或旧版 aint-data 压缩包")
	}
	if len(r.File) > maxEntries {
		_ = file.Close()
		return nil, errors.New("数据包条目过多")
	}
	return &archive{Reader: r, Closer: file, files: make(map[string]*zip.File)}, nil
}

func openArchive(path string) (*archive, error) {
	a, err := openZIP(path)
	if err != nil {
		return nil, err
	}
	if err := a.inspect(); err != nil {
		_ = a.Close()
		return nil, err
	}
	return a, nil
}

func (a *archive) inspect() error {
	for _, f := range a.File {
		if !fs.ValidPath(f.Name) || strings.ContainsAny(f.Name, "\\:\x00") || !f.Mode().IsRegular() || a.files[f.Name] != nil {
			return errors.New("数据包包含重复或无效的文件名")
		}
		if f.UncompressedSize64 > MaxArchive-a.expanded {
			return errors.New("数据包解压后超过 8 GiB")
		}
		a.expanded += f.UncompressedSize64
		a.files[f.Name] = f
	}
	b, err := a.read("manifest.json", maxManifest)
	if err != nil {
		return err
	}
	if jsonx.Unmarshal(b, &a.manifest) != nil || a.Format != "aint" {
		return errors.New("无法识别 AINT 数据包")
	}
	if a.Version != Version {
		return fmt.Errorf("不支持数据包格式 v%d，请检查两端的应用版本", a.Version)
	}
	if len(a.Tables) != len(tables) {
		return errors.New("数据包的表清单不完整")
	}
	for _, t := range tables {
		d, ok := a.Tables[t.name]
		if !ok || d.Rows < 0 || len(d.SHA256) != 64 || a.files[t.entry()] == nil ||
			uint64(d.Rows) > a.files[t.entry()].UncompressedSize64 {
			return fmt.Errorf("数据表清单无效：%s", t.name)
		}
	}
	expected := 1 + len(tables) + a.Tables["blobs"].Rows
	seen := make(map[string]bool)
	for i, d := range a.Drafts {
		if d.WorkID == "" || seen[d.WorkID] || len(d.Entries) > work.DefaultLimits.MaxEntries() {
			return errors.New("稿件清单无效")
		}
		seen[d.WorkID] = true
		for _, e := range d.Entries {
			if _, err := work.LocalDraftPath(e.Path); err != nil {
				return err
			}
			if !e.Directory {
				f := a.files[draftName(i, e.Path)]
				limit := work.DefaultLimits.MaxFileSize
				if f == nil || limit < 0 || f.UncompressedSize64 > uint64(limit) {
					return fmt.Errorf("稿件缺少文件：%s", e.Path)
				}
				expected++
			}
		}
	}
	if expected != len(a.File) {
		return errors.New("文件数量与数据包清单不符")
	}
	return nil
}

func (a *archive) summary() Summary {
	return Summary{
		CreatedAt: a.CreatedAt, ExpandedBytes: a.expanded,
		Works: a.Tables["works"].Rows, Saves: a.Tables["saves"].Rows,
		Nodes: a.Tables["nodes"].Rows, Drafts: len(a.Drafts), Providers: a.Tables["providers"].Rows,
	}
}

// Inspect 仅读取目录和清单以供用户确认。实际写入时重新核对内容、哈希和数据关系。
func Inspect(path string) (Summary, error) {
	a, err := openArchive(path)
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = a.Close() }()
	return a.summary(), nil
}
