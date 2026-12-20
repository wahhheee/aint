// Package update 发现本机应用的公开版本，下载并核对本平台的发布文件。安装由宿主负责。
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

const (
	repository   = "wahhheee/aint"
	releasesURL  = "https://github.com/" + repository + "/releases"
	windowsAsset = "aint-windows-x64.zip"
	androidAsset = "aint-android.apk"
	maxSize      = 512 << 20
)

var (
	errNetwork   = errors.New("无法连接 GitHub，请检查网络后重试")
	errInvalid   = errors.New("发布文件缺少有效的大小或 SHA-256 校验值，请稍后重新检查")
	errIntegrity = errors.New("更新包不完整或校验失败，请重新下载")
	errRateLimit = errors.New("GitHub 暂时限制了请求，请稍后再试")
	errMissing   = errors.New("发布文件已移除，请重新检查更新")
	// git describe 的非标签产物也可能符合预发布语法，不能当成发布版。
	development = regexp.MustCompile(`(-[0-9]+-g[0-9a-f]+|-dirty)$`)
	fullVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+`)
)

type release struct {
	Tag    string  `json:"tag_name"`
	Draft  bool    `json:"draft"`
	Body   string  `json:"body"`
	Assets []asset `json:"assets"`
}

type asset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type Candidate struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
}

func version(tag string) string {
	v := "v" + strings.TrimPrefix(tag, "v")
	if len(v) > 100 || !fullVersion.MatchString(v) || !semver.IsValid(v) {
		return ""
	}
	return v
}

// 当前只按语义版本排序，预发布和正式版本都可用。后续的频道策略只需在这里筛选。
func eligible(r release, current string) bool {
	v := version(r.Tag)
	return !r.Draft && v != "" && semver.Compare(v, current) > 0
}

func selectRelease(list []release, current, name string, best *Candidate) *Candidate {
	for _, r := range list {
		if !eligible(r, current) || best != nil && semver.Compare(version(r.Tag), version(best.Version)) <= 0 {
			continue
		}
		for _, a := range r.Assets {
			if a.Name != name || a.State != "uploaded" {
				continue
			}
			digest, ok := strings.CutPrefix(a.Digest, "sha256:")
			if !ok {
				digest = ""
			}
			notes := strings.TrimSpace(r.Body)
			if len(notes) > 12<<10 {
				notes = strings.ToValidUTF8(notes[:12<<10], "") + "…"
			}
			best = &Candidate{Version: r.Tag, Notes: notes, Size: a.Size, SHA256: strings.ToLower(digest)}
			break
		}
	}
	return best
}

func githubClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			switch req.URL.Host {
			case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
				if len(via) <= 5 && req.URL.Scheme == "https" && req.URL.User == nil {
					return nil
				}
			}
			return errNetwork
		},
	}
}

func fetch(ctx context.Context, client *http.Client, method, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, errNetwork
	}
	req.Header.Set("User-Agent", "AINT-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errNetwork
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			return nil, errRateLimit
		}
		if resp.StatusCode == http.StatusNotFound {
			return nil, errMissing
		}
		return nil, fmt.Errorf("GitHub 返回 HTTP %d，请稍后重新检查", resp.StatusCode)
	}
	return resp, nil
}

func latest(ctx context.Context, client *http.Client, current, name string) (*Candidate, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	api, stop := context.WithTimeout(ctx, 15*time.Second)
	best, err := fromAPI(api, client, current, name)
	stop()
	if errors.Is(err, errRateLimit) || errors.Is(err, errNetwork) {
		best, err = fromFeed(ctx, client, current, name)
	}
	if err == nil && best != nil {
		hash, err := hex.DecodeString(best.SHA256)
		if err != nil || len(hash) != sha256.Size || best.Size <= 0 || best.Size > maxSize {
			return nil, errInvalid
		}
	}
	return best, err
}

func fromAPI(ctx context.Context, client *http.Client, current, name string) (*Candidate, error) {
	var best *Candidate
	// GitHub 的 latest 端点会排除预发布，列表也不保证按版本号排序。
	for page := 1; page <= 20; page++ {
		url := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=100&page=%d", repository, page)
		resp, err := fetch(ctx, client, http.MethodGet, url)
		if err != nil {
			return nil, err
		}
		var list []release
		err = jsonx.UnmarshalRead(io.LimitReader(resp.Body, 16<<20), &list)
		_ = resp.Body.Close()
		if err != nil || list == nil {
			return nil, errors.New("无法读取 GitHub 发布列表，请稍后重试")
		}
		best = selectRelease(list, current, name, best)
		if !strings.Contains(resp.Header.Get("Link"), `rel="next"`) {
			return best, nil
		}
	}
	return nil, errors.New("发布列表过长，无法确认最新版本")
}

func download(ctx context.Context, client *http.Client, c *Candidate, name, path string, progress func(int64)) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	// 只用固定仓库、已校验的版本标签和平台文件名拼出地址，不跟随发布正文提供的链接。
	url := releasesURL + "/download/" + c.Version + "/" + name
	resp, err := fetch(ctx, client, http.MethodGet, url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength >= 0 && resp.ContentLength != c.Size {
		return errIntegrity
	}
	err = fsx.WriteAtomic(path, fsx.PrivateFilePerm, func(dst io.Writer) error {
		h := sha256.New()
		src := io.LimitReader(resp.Body, c.Size+1)
		buf := make([]byte, 128<<10)
		var n int64
		for {
			m, readErr := src.Read(buf)
			if m > 0 {
				n += int64(m)
				if n > c.Size {
					return errIntegrity
				}
				if _, err := dst.Write(buf[:m]); err != nil {
					return err
				}
				_, _ = h.Write(buf[:m])
				progress(n)
			}
			if errors.Is(readErr, io.EOF) {
				break
			}
			if readErr != nil {
				return errNetwork
			}
		}
		if n != c.Size || hex.EncodeToString(h.Sum(nil)) != c.SHA256 {
			return errIntegrity
		}
		return ctx.Err()
	})
	if err != nil && !errors.Is(err, errNetwork) && !errors.Is(err, errIntegrity) {
		if ctx.Err() != nil {
			return errNetwork
		}
		return errors.New("无法保存更新包，请检查存储空间和写入权限")
	}
	return err
}
