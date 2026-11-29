package server

import (
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/store"
	"github.com/wahhheee/aint/internal/work"
)

func (s *Server) createDraft(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Title string `json:"title"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	id, err := s.d.Works.CreateDraft(r.Context(), req.Title)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
	return nil
}

func (s *Server) openDraft(w http.ResponseWriter, r *http.Request) error {
	d, err := s.d.Works.OpenDraft(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, d)
	return nil
}

func (s *Server) readDraft(w http.ResponseWriter, r *http.Request) error {
	data, err := s.d.Works.DraftFile(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"))
	if err != nil {
		return err
	}
	kind := http.DetectContentType(data)
	if r.URL.Query().Has("image") {
		if !strings.HasPrefix(kind, "image/") {
			return errs.Invalid("此文件无法预览为图片")
		}
		w.Header().Set("Cache-Control", "no-store")
		return s.serveMedia(w, r, store.HashBytes(data), data)
	}
	result := map[string]any{"hash": store.HashBytes(data), "mime": kind}
	if utf8.Valid(data) && !strings.ContainsRune(string(data), 0) {
		result["text"] = string(data)
	}
	writeJSON(w, http.StatusOK, result)
	return nil
}

func (s *Server) changeDraft(w http.ResponseWriter, r *http.Request) error {
	var c work.FileChange
	var data []byte
	if r.Header.Get("Content-Type") == "application/octet-stream" {
		c.Action = "upload"
		c.Path = r.URL.Query().Get("path")
		var err error
		data, err = io.ReadAll(http.MaxBytesReader(w, r.Body, work.DefaultLimits.MaxFileSize))
		if err != nil {
			return errs.Invalid("上传失败：%v", err)
		}
	} else if err := jsonx.UnmarshalStrict(http.MaxBytesReader(w, r.Body, work.DefaultLimits.MaxFileSize*6+4096), &c); err != nil {
		return errs.Invalid("文件请求格式错误：%v", err)
	}
	hash, err := s.d.Works.ChangeDraftFile(r.Context(), r.PathValue("id"), c, data)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"hash": hash})
	return nil
}

func (s *Server) draftReport(w http.ResponseWriter, r *http.Request) error {
	changes, err := readDraftChanges(w, r)
	if err != nil {
		return err
	}

	rep, err := s.d.Works.InspectDraft(r.Context(), r.PathValue("id"), changes.Files)
	if err != nil {
		return err
	}

	writeJSON(w, http.StatusOK, rep)
	return nil
}

func (s *Server) draftVersion(w http.ResponseWriter, r *http.Request) error {
	changes, err := readDraftChanges(w, r)
	if err != nil {
		return err
	}

	_, res, err := s.d.Works.CommitDraft(r.Context(), r.PathValue("id"), false, changes)
	if err != nil {
		return err
	}

	writeJSON(w, http.StatusOK, map[string]any{"result": res, "saved": savedHashes(changes)})
	return nil
}

func (s *Server) prepareTrial(w http.ResponseWriter, r *http.Request) error {
	changes, err := readDraftChanges(w, r)
	if err != nil {
		return err
	}

	m, _, err := s.d.Works.CommitDraft(r.Context(), r.PathValue("id"), true, changes)
	if err != nil {
		return err
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"saved":    savedHashes(changes),
		"hash":     m.TreeHash,
		"id":       m.WorkID,
		"title":    m.Manifest.Title,
		"openings": m.Manifest.OpeningSummaries(),
		"requires": m.Manifest.Requires,
		"narrator": m.Manifest.Narrator,
		"new_game": m.Manifest.NewGame,
	})
	return nil
}

func (s *Server) listTrials(w http.ResponseWriter, r *http.Request) error {
	list, err := s.d.Saves.Trials(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}

	writeJSON(w, http.StatusOK, list)
	return nil
}

func (s *Server) draftReferences(w http.ResponseWriter, r *http.Request) error {
	refs, err := s.d.Works.DraftReferences(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"))
	if err != nil {
		return err
	}

	writeJSON(w, http.StatusOK, refs)
	return nil
}

func readDraftChanges(w http.ResponseWriter, r *http.Request) (work.DraftChanges, error) {
	var changes work.DraftChanges
	err := jsonx.UnmarshalStrict(http.MaxBytesReader(w, r.Body, work.DefaultLimits.MaxTotal), &changes)
	if err != nil {
		return changes, errs.Invalid("无法读取稿件内容：%v", err)
	}
	return changes, nil
}

func savedHashes(changes work.DraftChanges) map[string]string {
	saved := map[string]string{}
	for _, f := range changes.Files {
		saved[f.Path] = store.HashBytes([]byte(f.Text))
	}

	return saved
}

func (s *Server) saveDraft(w http.ResponseWriter, r *http.Request) error {
	changes, err := readDraftChanges(w, r)
	if err != nil {
		return err
	}

	if err = s.d.Works.SaveDraftFiles(r.Context(), r.PathValue("id"), changes.Files); err != nil {
		return err
	}

	writeJSON(w, http.StatusOK, savedHashes(changes))
	return nil
}

func (s *Server) copyDraft(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}

	if err := s.d.Works.CopyBuiltinDraft(r.Context(), r.PathValue("id"), req.ID); err != nil {
		return err
	}

	writeJSON(w, http.StatusCreated, map[string]string{"id": req.ID})
	return nil
}
