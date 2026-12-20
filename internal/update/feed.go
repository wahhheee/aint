package update

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

// 共享出口很容易耗尽匿名 API 配额。公开发布订阅只列近期版本，仍须用仓库发布的
// checksums.txt 确认平台和摘要，绝不从订阅正文解析可执行链接。
func fromFeed(ctx context.Context, client *http.Client, current, name string) (*Candidate, error) {
	resp, err := fetch(ctx, client, http.MethodGet, releasesURL+".atom")
	if err != nil {
		return nil, err
	}
	var feed struct {
		XMLName xml.Name `xml:"feed"`
		Entries []struct {
			Link struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
			Title string `xml:"title"`
		} `xml:"entry"`
	}
	err = xml.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&feed)
	_ = resp.Body.Close()
	if err != nil || len(feed.Entries) == 0 {
		return nil, errRateLimit
	}
	var candidates []release
	for _, entry := range feed.Entries {
		tag, ok := strings.CutPrefix(entry.Link.Href, releasesURL+"/tag/")
		if ok && version(tag) != "" {
			candidates = append(candidates, release{Tag: tag, Body: entry.Title})
		}
	}
	if len(candidates) == 0 {
		return nil, errRateLimit
	}
	slices.SortFunc(candidates, func(a, b release) int { return semver.Compare(version(b.Tag), version(a.Tag)) })
	for _, r := range candidates {
		if !eligible(r, current) {
			continue
		}
		base := releasesURL + "/download/" + r.Tag + "/"
		sum, err := checksum(ctx, client, base, name)
		if errors.Is(err, errMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if sum == "" {
			continue
		}
		head, err := fetch(ctx, client, http.MethodHead, base+name)
		if errors.Is(err, errMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		_ = head.Body.Close()
		return &Candidate{Version: r.Tag, Notes: r.Body, Size: head.ContentLength, SHA256: sum}, nil
	}
	return nil, nil
}

func checksum(ctx context.Context, client *http.Client, base, name string) (string, error) {
	resp, err := fetch(ctx, client, http.MethodGet, base+"checksums.txt")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if err != nil || len(b) == 0 || len(b) >= 128<<10 {
		return "", errInvalid
	}
	var result string
	for line := range strings.SplitSeq(string(b), "\n") {
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		if len(parts) != 2 {
			return "", errInvalid
		}
		if strings.TrimPrefix(parts[1], "*") == name {
			if result != "" {
				return "", errors.New("更新包存在多条校验记录")
			}
			result = strings.ToLower(parts[0])
		}
	}
	return result, nil
}
