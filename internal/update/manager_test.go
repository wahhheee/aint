package update

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req), nil
}

func response(code int, body string) *http.Response {
	return &http.Response{Body: io.NopCloser(strings.NewReader(body)), StatusCode: code, Header: http.Header{}, ContentLength: int64(len(body))}
}

const (
	payload = "发行包内容"
	tag     = "v0.5.0-alpha.10"
)

func fixture(v, name string) release {
	return release{Tag: v, Assets: []asset{{Name: name, State: "uploaded", Size: int64(len(payload)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload)))}}}
}

func TestReleaseOrderAndPlatform(t *testing.T) {
	client := githubClient()
	client.Transport = roundTrip(func(req *http.Request) *http.Response {
		if req.URL.Query().Get("page") == "1" {
			draft := fixture("v0.6.0", androidAsset)
			draft.Draft = true
			res := response(200, string(jsonx.MustMarshal([]release{draft, fixture("v0.5.0-alpha.9", androidAsset), fixture("v0.8.0", windowsAsset)})))
			res.Header.Set("Link", `<https://other.invalid/next>; rel="next"`)
			return res
		}
		if req.URL.Host != "api.github.com" || req.URL.Query().Get("page") != "2" {
			t.Errorf("不应跟随发布列表给出的地址：%s", req.URL)
		}
		return response(200, string(jsonx.MustMarshal([]release{fixture(tag, androidAsset), fixture("v2.1.0/../", androidAsset)})))
	})
	got, err := latest(t.Context(), client, "v0.5.0-alpha.8", androidAsset)
	if err != nil || got == nil || got.Version != tag {
		t.Fatalf("未选到适合本机的最高版本：%+v %v", got, err)
	}
	for _, version := range []string{"v0.5.0-alpha.10+other", "v0.5.0-beta.1", "v0.5.0", "v0.6.0-alpha.1"} {
		if got, err := latest(t.Context(), client, version, androidAsset); err != nil || got != nil {
			t.Fatalf("不应提示 %s 降级或重装：%+v %v", version, got, err)
		}
	}
}

func TestRateLimitUsesPublishedChecksum(t *testing.T) {
	client := githubClient()
	client.Transport = roundTrip(func(req *http.Request) *http.Response {
		switch {
		case req.URL.Host == "api.github.com":
			return response(403, "")
		case req.URL.String() == releasesURL+".atom":
			return response(200, `<feed xmlns="http://www.w3.org/2005/Atom"><entry><link href="`+releasesURL+"/tag/"+tag+`"/><title>预览版</title></entry></feed>`)
		case req.URL.String() == releasesURL+"/download/"+tag+"/checksums.txt":
			return response(200, fmt.Sprintf("%x  %s\n%x  %s\n", sha256.Sum256(nil), windowsAsset, sha256.Sum256([]byte(payload)), androidAsset))
		case req.Method == http.MethodHead && req.URL.String() == releasesURL+"/download/"+tag+"/"+androidAsset:
			return response(200, payload)
		}
		t.Errorf("非预期请求 %s", req.URL)
		return response(404, "")
	})
	c, err := latest(t.Context(), client, "v0.5.0-alpha.9", androidAsset)
	if err != nil || c == nil || c.Size != int64(len(payload)) || c.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(payload))) {
		t.Fatalf("订阅校验失败：%+v %v", c, err)
	}
}

func TestDownloadAndRecheckOnInstall(t *testing.T) {
	dir := t.TempDir()
	m := New("0.5.0-alpha.5", dir)
	body := strings.Repeat("A", len(payload))
	manifest := fixture(tag, windowsAsset)
	m.client.Transport = roundTrip(func(r *http.Request) *http.Response {
		if r.URL.Host == "api.github.com" {
			return response(200, string(jsonx.MustMarshal([]release{manifest})))
		}
		if r.URL.String() != releasesURL+"/download/"+tag+"/"+windowsAsset {
			t.Errorf("下载地址错误：%s", r.URL)
		}
		return response(200, body)
	})
	command := func(action string) Status {
		t.Helper()
		if _, err := m.Command(t.Context(), action, tag); err != nil {
			t.Fatal(err)
		}
		m.Wait()
		status, err := m.Command(t.Context(), "updateStatus", "")
		if err != nil {
			t.Fatal(err)
		}
		return status
	}
	command("updateAuto")
	if _, err := m.Command(t.Context(), "updateDownload", "v9.9.9"); !errors.Is(err, errChanged) {
		t.Fatal("接受了未检查的版本")
	}
	if s := command("updateDownload"); s.Ready || s.Problem == "" {
		t.Fatal("损坏包不应进入安装阶段")
	}
	if _, err := os.Stat(m.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("损坏包残留")
	}
	body = payload
	if s := command("updateDownload"); !s.Ready {
		t.Fatal(s)
	}
	if _, err := m.Install("v0.5.0"); !errors.Is(err, errChanged) {
		t.Fatal("错误版本匹配成功")
	}
	if p, err := m.Install(tag); err != nil || p.Version != tag || p.Path != m.file {
		t.Fatal(p, err)
	}
	// 页面重开可以复用同一份下载，但要重新向仓库取得摘要。
	restored := New(m.status.Current, dir)
	restored.client = m.client
	m = restored
	if s := command("updateAuto"); !s.Ready {
		t.Fatal(s)
	}
	if err := os.WriteFile(m.file, bytes.Repeat([]byte{'X'}, len(payload)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(tag); !errors.Is(err, errIntegrity) {
		t.Fatal("下载后被替换的文件不应交给安装器")
	}
	manifest.Assets[0].Digest = ""
	if s := command("updateCheck"); s.Problem == "" || s.Ready {
		t.Fatal("缺少摘要不应允许安装")
	}
}

func TestDisableCheckPersistsAcrossProcessAndVersionChanges(t *testing.T) {
	dir := t.TempDir()
	if s, err := New("v0.5.0-alpha.5", dir).Command(t.Context(), "updatePreference", "off"); err != nil || s.Automatic {
		t.Fatal(s, err)
	}
	next := New(tag, dir)
	count := 0
	next.client.Transport = roundTrip(func(*http.Request) *http.Response {
		count++
		return response(200, "[]")
	})
	if _, err := next.Command(t.Context(), "updateAuto", ""); err != nil {
		t.Fatal(err)
	}
	next.Wait()
	if count != 0 {
		t.Fatal("关闭后仍发出网络请求")
	}
	if _, err := next.Command(t.Context(), "updateCheck", ""); err != nil {
		t.Fatal(err)
	}
	next.Wait()
	if count != 1 || next.status.Automatic {
		t.Fatal("手动检查改变了偏好或未发出请求")
	}
	if _, err := next.Command(t.Context(), "updatePreference", "on"); err != nil || !New(tag, dir).status.Automatic {
		t.Fatal(err)
	}
}

func TestCancelDoesNotPublishPartialDownload(t *testing.T) {
	m := New("v0.5.0-alpha.2", t.TempDir())
	started := make(chan struct{})
	m.client.Transport = roundTrip(func(req *http.Request) *http.Response {
		if req.URL.Host == "api.github.com" {
			return response(200, string(jsonx.MustMarshal([]release{fixture(tag, windowsAsset)})))
		}
		close(started)
		<-req.Context().Done()
		return response(200, payload)
	})
	if _, err := m.Command(t.Context(), "updateCheck", ""); err != nil {
		t.Fatal(err)
	}
	m.Wait()
	if _, err := m.Command(t.Context(), "updateDownload", tag); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("未开始下载")
	}
	if _, err := m.Command(t.Context(), "updateCancel", ""); err != nil {
		t.Fatal(err)
	}
	m.Wait()
	entries, _ := os.ReadDir(filepath.Dir(m.file))
	if len(entries) != 0 || m.status.Ready || m.status.Busy != "" || m.status.Problem != "" {
		t.Fatal(entries, m.status)
	}
}
