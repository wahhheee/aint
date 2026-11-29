package work

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/store"
)

// DraftEdit 的 base 是编辑器打开文件时读取的磁盘哈希。
type DraftEdit struct {
	Path string `json:"path"`
	Base string `json:"base"`
	Text string `json:"text"`
}

type DraftChanges struct {
	Files []DraftEdit `json:"files,omitzero"`
	Hash  string      `json:"hash,omitzero"`
}

func checkDraftEdit(r *os.Root, e DraftEdit) (string, []byte, error) {
	name, err := localDraftPath(e.Path)
	if err != nil {
		return "", nil, err
	}

	b, err := readDraftFile(r, name)
	if err != nil {
		return "", nil, errs.Conflict("无法读取 %s，请核对磁盘文件", e.Path).WithDetails(e.Path)
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", nil, errs.Invalid("%s 不是 UTF-8 文本", e.Path)
	}
	if store.HashBytes(b) != e.Base {
		return "", nil, errs.Conflict("%s 已在外部更改，编辑区中的输入已保留", e.Path).WithDetails(e.Path)
	}

	if strings.ContainsRune(e.Text, 0) {
		return "", nil, errs.Invalid("%s 不能包含空字符", e.Path)
	}
	if int64(len(e.Text)) > DefaultLimits.MaxFileSize {
		return "", nil, errs.Invalid("文件过大：%s", e.Path)
	}
	return name, b, nil
}

func (s *Service) projectDraft(ctx context.Context, id string, files []DraftEdit) (*FileSet, error) {
	r, err := s.openDraftRoot(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()

	overlay := make(map[string][]byte, len(files))
	for _, e := range files {
		if _, dup := overlay[e.Path]; dup {
			return nil, errs.Invalid("文件重复：%s", e.Path)
		}
		if _, _, err := checkDraftEdit(r, e); err != nil {
			return nil, err
		}
		overlay[e.Path] = []byte(e.Text)
	}

	return directoryOverlay(r.FS(), DefaultLimits, ".", overlay)
}

// SaveDraftFiles 允许保存未通过作品校验的文字。
func (s *Service) SaveDraftFiles(ctx context.Context, id string, files []DraftEdit) error {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	return s.saveDraftChanges(ctx, id, files)
}

func (s *Service) saveDraftChanges(ctx context.Context, id string, files []DraftEdit) error {
	if len(files) == 0 {
		return nil
	}
	r, err := s.openDraftRoot(ctx, id)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	before := map[string][]byte{}
	after := map[string][]byte{}
	for _, e := range files {
		name, data, err := checkDraftEdit(r, e)
		if err != nil {
			return err
		}
		if _, dup := before[name]; dup {
			return errs.Invalid("文件重复：%s", e.Path)
		}
		before[name] = data
		after[name] = []byte(e.Text)
	}

	names := slices.Sorted(maps.Keys(before))
	for i, name := range names {
		current, err := readDraftFile(r, name)
		if err == nil && !bytes.Equal(current, before[name]) {
			err = errs.Conflict("%s 已在外部更改", name)
		}
		if err == nil {
			err = writeDraftFile(r, name, after[name], true)
		}

		if err != nil {
			for _, prev := range names[:i] {
				data, readErr := readDraftFile(r, prev)
				if readErr == nil && bytes.Equal(data, after[prev]) {
					err = errors.Join(err, writeDraftFile(r, prev, before[prev], true))
				}
			}
			return errs.Conflict("保存失败：%s", err.Error())
		}
	}
	return nil
}
