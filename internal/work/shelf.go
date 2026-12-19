package work

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/yuin/goldmark"

	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/store"
)

// VersionInfo 是版本摘要。
type VersionInfo struct {
	ID         string `json:"id"`
	Version    string `json:"version"`
	Changelog  string `json:"changelog,omitzero"`
	Source     Source `json:"source"`
	IsDev      bool   `json:"is_dev"`
	ImportedAt int64  `json:"imported_at"`
	Errors     int    `json:"errors"`
	Warnings   int    `json:"warnings"`
}

// Summary 是书架上的作品卡片。
type Summary struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Subtitle      string       `json:"subtitle,omitzero"`
	Description   string       `json:"description,omitzero"`
	Tags          []string     `json:"tags"`
	ContentRating string       `json:"content_rating,omitzero"`
	Authors       []Author     `json:"authors"`
	HasDraft      bool         `json:"has_draft"`
	Latest        *VersionInfo `json:"latest"`
	SaveCount     int          `json:"save_count"`
	UpdatedAt     int64        `json:"updated_at"`
	CoverURL      string       `json:"cover_url,omitzero"` // 作品提供封面图时（work.yaml 的 cover）；没有时前端用标题生成排版封面
}

// Detail 是作品详情页。
type Detail struct {
	Summary
	License    string           `json:"license,omitzero"`
	Requires   Requires         `json:"requires"`
	Narrator   NarratorConf     `json:"narrator"`
	NewGame    NewGame          `json:"new_game"`
	Openings   []OpeningSummary `json:"openings"`
	Changelog  string           `json:"changelog,omitzero"`
	ReadmeHTML string           `json:"readme_html,omitzero"`
	Versions   []VersionInfo    `json:"versions"`
	Report     *Report          `json:"report"`
}

func versionInfo(v versionRow) VersionInfo {
	e, w := v.Report.Count()
	return VersionInfo{ID: v.ID, Version: v.Version, Changelog: v.Manifest.Changelog, Source: v.Source, IsDev: v.IsDev, ImportedAt: v.ImportedAt, Errors: e, Warnings: w}
}

func summaryOf(w workRow, v versionRow) Summary {
	mf := v.Manifest
	var latest *VersionInfo
	if v.ID != "" {
		info := versionInfo(v)
		latest = &info
	}
	return Summary{
		ID: w.ID, Title: w.Title, Subtitle: mf.Subtitle, Description: mf.Description,
		Tags: nonNil(mf.Tags), ContentRating: mf.ContentRating, Authors: nonNil(mf.Authors),
		Latest: latest, HasDraft: w.DraftPath != "" || w.DevPath != "", SaveCount: w.SaveCount, UpdatedAt: w.UpdatedAt,
	}
}

// List 与详情页只读发布时的元数据，不编译作品，也不占用游玩中的模型缓存。
// 版本和素材索引需要同一个读快照，避免开发目录热重载时出现新标题配旧封面。
func (s *Service) List(ctx context.Context) ([]Summary, error) {
	tx, err := s.db.Read().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := listWorks(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, row := range rows {
		out[i] = summaryOf(row.work, row.latest)
		out[i].CoverURL = s.coverURL(ctx, tx, row.latest, row.coverHash)
	}
	return out, ctx.Err()
}

type coverKey struct{ version, tree string }

func (s *Service) coverURL(ctx context.Context, q store.Querier, v versionRow, hash string) string {
	ref := v.Manifest.Cover
	if ref == "" {
		return ""
	}
	if hash != "" && isCoverPath(ref) {
		return AssetURL(Asset{Blob: hash})
	}

	// ID 引用只需要文件名和 assets.yaml。开发版本的 ID 不变，用树哈希区分内容。
	key := coverKey{v.ID, v.TreeHash}
	if url, ok := s.covers.Get(key); ok {
		return url
	}
	files, err := assetFiles(ctx, q, v.ID)
	if err != nil {
		return ""
	}
	declared := map[string]string{}
	for _, file := range files {
		if file.Path != "assets.yaml" {
			continue
		}
		data, err := s.blobs.Get(ctx, q, file.BlobHash)
		var entries []meta
		if err != nil || yaml.Unmarshal(data, &entries) != nil {
			return ""
		}
		for _, m := range entries {
			declared[m.Path] = m.ID
		}
		break
	}
	for _, file := range files {
		if isCoverPath(file.Path) && assetID(file.Path, declared[file.Path]) == ref {
			url := AssetURL(Asset{Blob: file.BlobHash})
			s.covers.Put(key, url)
			return url
		}
	}
	return ""
}

func isCoverPath(p string) bool {
	return strings.HasPrefix(p, "assets/") && assetKinds[strings.ToLower(path.Ext(p))] == "image"
}

// Get 返回作品详情。
func (s *Service) Get(ctx context.Context, workID string) (*Detail, error) {
	tx, err := s.db.Read().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	w, err := getWork(ctx, tx, workID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.NotFound("作品不存在：%s", workID)
	}
	if err != nil {
		return nil, err
	}
	versions, err := listVersions(ctx, tx, workID)
	if err != nil {
		return nil, err
	}
	var latest versionRow
	d := &Detail{Versions: []VersionInfo{}}
	for _, v := range versions {
		d.Versions = append(d.Versions, versionInfo(v))
		if v.ID == w.LatestVersionID {
			latest = v
		}
	}
	d.Summary = summaryOf(w, latest)
	if cover := latest.Manifest.Cover; cover != "" {
		hash, err := workFileHash(ctx, tx, latest.ID, cover)
		if err != nil {
			return nil, err
		}
		d.CoverURL = s.coverURL(ctx, tx, latest, hash)
	}
	mf := latest.Manifest
	d.License, d.Requires, d.Narrator, d.NewGame, d.Changelog = mf.License, mf.Requires, mf.Narrator, mf.NewGame, mf.Changelog
	d.Openings = mf.OpeningSummaries()
	d.Report = &latest.Report

	if latest.ID == "" {
		d.Report = &Report{Issues: []Issue{}}
		return d, nil
	}
	hash, err := workFileHash(ctx, tx, latest.ID, "README.md")
	if err != nil {
		return nil, err
	}
	if hash != "" {
		readme, err := s.blobs.Get(ctx, tx, hash)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		// goldmark 默认不输出原始 HTML（安全）；前端展示前仍会经 DOMPurify 净化。
		if err := goldmark.Convert(readme, &buf); err == nil {
			d.ReadmeHTML = buf.String()
		}
	}
	return d, nil
}
